package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/api/handler"
	"github.com/suoten/jt-simulate/internal/api/websocket"
	"github.com/suoten/jt-simulate/internal/config"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/metrics"
	"github.com/suoten/jt-simulate/internal/workshop"
)

// Server API服务器
type Server struct {
	engine   *engine.Engine
	workshop *workshop.Workshop
	hub      *websocket.Hub
	handler  *handler.Handler      // StartWithTLS 中创建，优雅关停时用于停止后台任务
	targets  []config.TargetConfig // ARCH-02：Start 前暂存，创建 Handler 时注入
	simCfg   config.SimulatorConfig
	apiToken string // API 认证 token（桌面模式为空，跳过认证）
	desktop  bool   // 显式桌面模式标志（不再依赖监听 host 推断，SEC-03）
	host     string
	port     int
}

// SetDesktopMode 设置桌面模式标志（main/desktop 启动路径调用）
func (s *Server) SetDesktopMode(on bool) {
	s.desktop = on
}

// SetTargets 注入 config.yaml 常用目标平台地址（ARCH-02 / EASE-03）
// 在 Start 之前调用：暂存于 Server，Start 创建 Handler 时统一应用
func (s *Server) SetTargets(targets []config.TargetConfig) { s.targets = targets }

// SetSimulatorDefaults 注入 config.yaml simulator.* 默认参数（ARCH-02）
func (s *Server) SetSimulatorDefaults(sc config.SimulatorConfig) { s.simCfg = sc }

// isAllowedOrigin CORS Origin 白名单（SEC-01）
func isAllowedOrigin(origin, reqHost string, isDesktop bool) bool {
	stripScheme := func(o string) string {
		o = strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://")
		return strings.ToLower(o)
	}
	o := stripScheme(origin)
	h := strings.ToLower(reqHost)
	if h != "" && o == h {
		return true // 同源
	}
	if !isDesktop {
		// 服务模式：默认仅允许同源与本机回环源
		return strings.HasPrefix(o, "localhost:") || strings.HasPrefix(o, "127.0.0.1:") || strings.HasPrefix(o, "[::1]:")
	}
	// 桌面模式：本机回环源与 Wails WebView 源
	if strings.HasPrefix(o, "localhost:") || strings.HasPrefix(o, "127.0.0.1:") || strings.HasPrefix(o, "[::1]:") {
		return true
	}
	return strings.HasPrefix(o, "wails.localhost") || strings.HasPrefix(origin, "wails://")
}

// NewServer 创建服务器
func NewServer(e *engine.Engine, w *workshop.Workshop) *Server {
	hub := websocket.NewHub()
	e.SetBroadcast(func(direction, phone, protocol, msgName, msgID string, raw []byte) {
		// T2：按方向累计消息指标
		switch direction {
		case "up":
			metrics.MessagesUp.Add(1)
		case "down":
			metrics.MessagesDown.Add(1)
		}
		hub.BroadcastMessage(direction, phone, protocol, msgName, msgID, raw)
	})
	// T2：注册瞬时 gauges（hub 与 engine 引用仅在 server 层同时可用）
	metrics.SetGauges(
		hub.ClientsCount,
		hub.DroppedTotal,
		func() int64 { return e.GetStats().TotalDevices },
		func() int64 { return e.GetStats().OnlineDevices },
		func() int64 { return e.GetStats().TotalMessages },
	)
	return &Server{
		engine:   e,
		workshop: w,
		hub:      hub,
	}
}

// Start 启动服务器（支持优雅关闭）
// desktop: 桌面模式显式标志（SEC-03：不再通过监听 host 推断，
// 反向代理后 RemoteAddr 全为 127.0.0.1 的场景必须走服务模式认证）
func (s *Server) Start(host string, port int, mode string, frontendFS fs.FS) error {
	return s.StartWithTLS(host, port, mode, frontendFS, "", "")
}

// StartWithTLS 启动服务器（支持优雅关闭 + HTTPS）
// certFile 和 keyFile 为空时使用 HTTP
func (s *Server) StartWithTLS(host string, port int, mode string, frontendFS fs.FS, certFile, keyFile string) error {
	gin.SetMode(mode)
	r := gin.Default()

	isDesktop := s.desktop
	srvHost := strings.ToLower(host)
	if isDesktop {
		// 桌面模式强制回环监听
		srvHost = "127.0.0.1"
	}
	s.host = srvHost
	s.port = port

	// CORS — 严格 Origin 白名单（SEC-01：不再反射任意 Origin）
	r.Use(func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		if origin != "" {
			if isAllowedOrigin(origin, c.Request.Host, isDesktop) {
				c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
				c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
				c.Writer.Header().Set("Vary", "Origin")
			}
			// 非白名单 Origin：不返回任何 CORS 许可头，浏览器将拦截跨站读写
		}
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
		// T2：请求计数与错误计数
		metrics.HTTPRequests.Add(1)
		if c.Writer.Status() >= 400 {
			metrics.HTTPErrors.Add(1)
		}
	})

	// API 认证中间件（桌面模式跳过；服务模式必须认证）
	if !isDesktop {
		apiToken := os.Getenv("JT_SIMULATE_TOKEN")
		if apiToken == "" {
			// 未配置时生成 32 字节一次性随机令牌（SEC-04：
			// 不再使用硬编码弱令牌，且日志中不打印实际值）
			buf := make([]byte, 32)
			if _, err := rand.Read(buf); err != nil {
				return fmt.Errorf("生成随机 API 令牌失败: %w", err)
			}
			apiToken = hex.EncodeToString(buf)
			logger.Warn("未设置 JT_SIMULATE_TOKEN 环境变量，已生成一次性随机令牌；" +
				"客户端可通过首次启动日志中的启动横幅获取（本日志不输出令牌值）。" +
				"建议显式设置 JT_SIMULATE_TOKEN 以便客户端固定使用")
		}
		s.apiToken = apiToken
		r.Use(authMiddleware(apiToken))
	}

	// 限流中间件（每秒最多 20 个请求，突发 50）
	rl := newRateLimiter(20, 50)
	rlStop := make(chan struct{})
	go rl.cleanupLoop(rlStop) // 后台清理过期 bucket（服务关闭时停止）
	r.Use(rl.middleware())

	// API路由
	h := handler.New(s.engine, s.workshop)
	// ARCH-02：应用 Start 前暂存的 config.yaml 注入项
	h.SetTargets(s.targets)
	h.SetSimulatorDefaults(s.simCfg)
	s.handler = h
	h.RegisterRoutes(r)

	// F4：OpenAPI 文档与 Swagger UI（免认证只读）
	r.GET("/api/v1/openapi.yaml", handleOpenapiYAML)
	r.GET("/api/docs", handleSwaggerUI)

	// WebSocket（支持 token 查询参数认证）
	r.GET("/api/v1/ws/monitor", func(c *gin.Context) {
		s.handleWSAuth(c)
	})
	r.GET("/ws", func(c *gin.Context) {
		s.handleWSAuth(c)
	})

	// 前端静态文件
	if frontendFS != nil {
		r.NoRoute(func(c *gin.Context) {
			reqPath := c.Request.URL.Path
			if reqPath == "/" {
				reqPath = "/index.html"
			}
			data, err := fs.ReadFile(frontendFS, strings.TrimPrefix(reqPath, "/"))
			if err != nil {
				// 带扩展名的资源缺失返回真实 404（ENG-05：
				// 此前伪装成 200 index.html 导致脚本 404 报 SyntaxError 难排查）
				if ext := filepath.Ext(reqPath); ext != "" && ext != ".html" {
					c.String(http.StatusNotFound, "Not Found: %s", reqPath)
					return
				}
				data, err = fs.ReadFile(frontendFS, "index.html")
				if err != nil {
					c.String(http.StatusNotFound, "Not Found")
					return
				}
				c.Data(http.StatusOK, "text/html; charset=utf-8", data)
				return
			}
			contentType := "application/octet-stream"
			switch {
			case strings.HasSuffix(reqPath, ".html"):
				contentType = "text/html; charset=utf-8"
			case strings.HasSuffix(reqPath, ".js"):
				contentType = "application/javascript"
			case strings.HasSuffix(reqPath, ".css"):
				contentType = "text/css"
			case strings.HasSuffix(reqPath, ".json"):
				contentType = "application/json"
			case strings.HasSuffix(reqPath, ".svg"):
				contentType = "image/svg+xml"
			case strings.HasSuffix(reqPath, ".png"):
				contentType = "image/png"
			case strings.HasSuffix(reqPath, ".ico"):
				contentType = "image/x-icon"
			}
			c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
			c.Data(http.StatusOK, contentType, data)
		})
	}

	addr := fmt.Sprintf("%s:%d", srvHost, port)
	// 防止慢速请求体攻击与连接耗尽（SEC-07）
	r.MaxMultipartMemory = 24 << 20
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	useTLS := certFile != "" && keyFile != ""
	if useTLS {
		srv.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12, // 最低 TLS 1.2
		}
	}

	// 启动 HTTP/HTTPS 服务（异步）
	go func() {
		if useTLS {
			logger.Info("HTTPS 服务启动", "addr", addr, "cert", certFile)
			if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil && err != http.ErrServerClosed {
				logger.Error("HTTPS 服务异常", "error", err)
			}
		} else {
			logger.Info("HTTP 服务启动", "addr", addr)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("HTTP 服务异常", "error", err)
			}
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	signal.Stop(quit)
	logger.Info("正在关闭服务...")

	// 先关闭所有 WebSocket 连接：hijack 的连接不受 http.Server.Shutdown 影响，
	// 且关闭后 Broadcast 变为 no-op，避免设备停止流程阻塞在慢客户端上
	s.hub.Close()

	// 停止轨迹回放会话，再停止所有设备
	if s.handler != nil {
		s.handler.Shutdown()
	}
	s.engine.StopAll()
	close(rlStop)

	// 优雅关闭 HTTP 服务（5秒超时）
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("HTTP 服务关闭异常", "error", err)
		return err
	}

	logger.Info("服务已关闭")
	return nil
}

// Hub 获取WebSocket Hub
func (s *Server) Hub() *websocket.Hub {
	return s.hub
}

// handleWSAuth 处理 WebSocket 连接的 token 认证
// 桌面模式（apiToken 为空）直接放行
// 服务模式通过查询参数 ?token=xxx 认证（WebSocket 无法设置自定义 Header）；
// 本机访问免认证，与 authMiddleware 的本机豁免保持一致（前端在 127.0.0.1 下
// 判定为桌面模式不发 token，否则服务模式经 localhost 打开时监控始终 401）
func (s *Server) handleWSAuth(c *gin.Context) {
	if s.apiToken != "" {
		remoteAddr := c.Request.RemoteAddr
		isLocal := strings.HasPrefix(remoteAddr, "127.0.0.1:") ||
			strings.HasPrefix(remoteAddr, "[::1]:") ||
			strings.HasPrefix(remoteAddr, "localhost:")
		if !isLocal {
			token := c.Query("token")
			if subtle.ConstantTimeCompare([]byte(token), []byte(s.apiToken)) != 1 {
				c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "WebSocket 认证失败"})
				return
			}
		}
	}
	s.hub.HandleWS(c.Writer, c.Request)
}

// authMiddleware API token 认证中间件（使用 constant-time comparison 防时序攻击）
func authMiddleware(token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// 健康检查与 API 文档不需要认证（F4：openapi.yaml / Swagger UI 为只读文档）
		if path == "/api/v1/health" || path == "/api/v1/openapi.yaml" || path == "/api/docs" {
			c.Next()
			return
		}

		// WebSocket 路由通过 handleWSAuth 单独认证
		if strings.HasPrefix(path, "/ws") || strings.HasPrefix(path, "/api/v1/ws") {
			c.Next()
			return
		}

		// 前端静态文件（HTML/CSS/JS/图片等）不需要认证
		if !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}

		// SEC-03：服务模式不再基于 RemoteAddr 免认证——反向代理场景下
		// 所有请求的 RemoteAddr 均为本机回环地址，免认证将形同虚设

		// SEC-06：常规 API 不再接受 ?token= 查询参数（令牌会泄漏到访问日志/
		// 浏览器历史/Referer），仅接受 Authorization 头；WebSocket 握手
		// 因无法自定义 Header，在 handleWSAuth 中单独支持 ?token=
		_ = token

		auth := c.GetHeader("Authorization")
		if auth == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "缺少认证信息"})
			c.Abort()
			return
		}

		// 支持 "Bearer <token>" 和直接 token 两种格式
		tokenVal := auth
		if strings.HasPrefix(auth, "Bearer ") {
			tokenVal = strings.TrimPrefix(auth, "Bearer ")
		}

		// constant-time comparison 防止时序攻击
		if subtle.ConstantTimeCompare([]byte(tokenVal), []byte(token)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "认证失败"})
			c.Abort()
			return
		}

		c.Next()
	}
}

// rateLimiter 令牌桶限流器（带过期清理）
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64
	burst   float64
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(rate, burst int) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*bucket),
		rate:    float64(rate),
		burst:   float64(burst),
	}
}

func (rl *rateLimiter) middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		rl.mu.Lock()
		b, ok := rl.buckets[ip]
		if !ok {
			b = &bucket{tokens: rl.burst, last: time.Now()}
			rl.buckets[ip] = b
		}
		elapsed := time.Since(b.last).Seconds()
		b.tokens += elapsed * rl.rate
		if b.tokens > rl.burst {
			b.tokens = rl.burst
		}
		b.last = time.Now()
		if b.tokens < 1 {
			rl.mu.Unlock()
			c.JSON(http.StatusTooManyRequests, gin.H{"success": false, "error": "请求过于频繁"})
			c.Abort()
			return
		}
		b.tokens--
		rl.mu.Unlock()
		c.Next()
	}
}

// cleanupLoop 定期清理过期的 bucket（每 5 分钟，超过 10 分钟未访问的 IP 清除）
func (rl *rateLimiter) cleanupLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		rl.mu.Lock()
		cutoff := time.Now().Add(-10 * time.Minute)
		for ip, b := range rl.buckets {
			if b.last.Before(cutoff) {
				delete(rl.buckets, ip)
			}
		}
		rl.mu.Unlock()
	}
}

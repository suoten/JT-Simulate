package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	_ "net/http/pprof" // T2：pprof（maybeStartPprof 控制，仅本机回环）
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/suoten/jt-simulate/internal/api"
	"github.com/suoten/jt-simulate/internal/config"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/storage"
	"github.com/suoten/jt-simulate/internal/workshop"
)

//go:embed all:cmd/jt-simulate/frontend/dist
var frontendDist embed.FS

var (
	configPath string
	version    = "1.0.0"

	analyzeProtocol string
	analyzeJSON     bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "jt-simulate",
		Short: "JT-Simulate — 部标协议通用仿真平台",
		Long:  "JT-Simulate 是做部标协议开发、车联网开发的人都该用的仿真工具。",
	}

	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "配置文件路径")

	// serve 子命令 — Web/服务模式
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "以 Web 服务模式运行（监听端口，浏览器访问）",
		Run:   runServer,
	}
	rootCmd.AddCommand(serveCmd)

	// analyze 子命令 — 分析报文（支持 --protocol 与 --json 输出，ARCH-05）
	analyzeCmd := &cobra.Command{
		Use:   "analyze [hex]",
		Short: "分析报文",
		Args:  cobra.ExactArgs(1),
		Run:   runAnalyze,
	}
	analyzeCmd.Flags().StringVarP(&analyzeProtocol, "protocol", "p", "jt808", "协议: jt808/jt809/jt1078/gbt32960/jt905/jt1045/jt1253")
	analyzeCmd.Flags().BoolVar(&analyzeJSON, "json", false, "以 JSON 格式输出（便于 jq 等工具联动）")
	rootCmd.AddCommand(analyzeCmd)

	// version 子命令
	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "显示版本信息",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("JT-Simulate v%s\n", version)
		},
	}
	rootCmd.AddCommand(versionCmd)

	// 默认行为：如果没有子命令，启动桌面模式（Wails 原生窗口）
	rootCmd.Run = runDesktop

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// getFrontendFS 获取前端文件系统
func getFrontendFS() fs.FS {
	distFS, err := fs.Sub(frontendDist, "cmd/jt-simulate/frontend/dist")
	if err != nil {
		return nil
	}
	return distFS
}

// setupLogger 根据配置初始化日志（ARCH-02：支持 output=file 输出到文件）
func setupLogger(cfg *config.LogConfig) {
	level := slog.LevelInfo
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	var out io.Writer = os.Stdout
	if cfg.Output == "file" {
		dir := cfg.Dir
		if dir == "" {
			dir = "logs"
		}
		if err := os.MkdirAll(dir, 0o755); err == nil {
			path := filepath.Join(dir, "jt-simulate.log")
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				out = f
				fmt.Fprintf(os.Stderr, "日志输出到文件: %s\n", path)
			}
		}
	}

	var handler slog.Handler
	opts := &slog.HandlerOptions{Level: level}
	if cfg.Format == "json" {
		handler = slog.NewJSONHandler(out, opts)
	} else {
		handler = slog.NewTextHandler(out, opts)
	}
	logger.SetLogger(slog.New(handler))
}

// runDesktop 启动 Wails 桌面应用（双击 exe 默认行为）
func runDesktop(cmd *cobra.Command, args []string) {
	// 先检测 WebView2 运行时：缺失时 wails 底层会静默退出（双击场景无任何提示），
	// 这里主动弹窗引导安装
	ensureWebView2Runtime()

	// 桌面模式：使用默认配置，支持 -c 配置文件（存在即读取，EASE-09）
	cfg := config.DefaultConfig()
	if configPath != "" {
		if loaded, err := config.Load(configPath); err == nil {
			cfg = loaded
		} else {
			logger.Warn("读取配置文件失败，使用默认配置", "path", configPath, "error", err)
		}
	}
	setupLogger(&cfg.Log)

	// F2：按 config.yaml storage.type 选择 JSON/SQLite 后端（桌面模式）
	st, closeStore, err := storage.Open(cfg.Storage.Type, cfg.Storage.Path)
	if err != nil {
		logger.Error("初始化存储失败，回退 JSON 文件存储", "type", cfg.Storage.Type, "error", err)
		st = storage.New(cfg.Storage.Path)
		closeStore = func() error { return nil }
	}
	eng := engine.NewWithStore(st)
	defer func() { _ = closeStore() }()
	// T4：老版本 data/devices.json 自动迁移到配置路径（幂等，不删除旧文件）
	if cfg.Storage.Type == "" || cfg.Storage.Type == "json" || cfg.Storage.Type == "memory" {
		if _, err := storage.MigrateLegacyDevices(cfg.Storage.Path); err != nil {
			logger.Error("旧版设备数据迁移失败", "error", err)
		}
	}
	if err := eng.LoadDevices(); err != nil {
		logger.Error("加载持久化设备失败", "error", err)
	}
	ws := workshop.New()
	server := api.NewServer(eng, ws)
	server.SetDesktopMode(true) // 显式桌面模式（SEC-03）
	server.SetTargets(cfg.Targets)
	server.SetSimulatorDefaults(cfg.Simulator)
	frontendFS := getFrontendFS()

	// 找一个空闲端口启动后台 HTTP 服务
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法分配端口: %v\n", err)
		os.Exit(1)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	// 后台启动 HTTP 服务（不提供前端文件，由 Wails 提供）
	go func() {
		if err := server.Start("127.0.0.1", port, "release", nil); err != nil {
			logger.Error("桌面服务启动失败", "error", err)
			os.Exit(1)
		}
	}()

	serverURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// 启动 Wails 桌面窗口
	if err := runWailsDesktop(serverURL, frontendFS); err != nil {
		// 双击运行时 stderr 不可见，用消息框给出可见错误与替代启动方式
		showErrorBox("JT-Simulate 桌面应用启动失败",
			fmt.Sprintf("%v\n\n可尝试改用服务模式：\n在命令行运行 jt-simulate.exe serve -c configs/config.yaml，然后用浏览器访问提示的地址。", err))
		eng.StopAll() // 窗口已关，停止设备并落盘持久化
		os.Exit(1)
	}

	// 窗口关闭后优雅清理：停止所有设备、把防抖窗口内的变更落盘
	// （HTTP 服务 goroutine 依赖信号退出，桌面模式收不到，随进程一起结束）
	eng.StopAll()
}

// maybeStartPprof T2：JT_SIMULATE_PPROF=1 时在 127.0.0.1:6060 启动 pprof。
// 默认关闭；仅绑定本机回环，不对局域网暴露（避免运行时信息泄露）。
func maybeStartPprof() {
	if os.Getenv("JT_SIMULATE_PPROF") != "1" {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:6060")
	if err != nil {
		logger.Warn("pprof 监听失败（可能端口被占用）", "addr", "127.0.0.1:6060", "error", err)
		return
	}
	logger.Info("pprof 已开启（仅本机）", "addr", "http://127.0.0.1:6060/debug/pprof/")
	go func() {
		if err := http.Serve(ln, nil); err != nil {
			logger.Warn("pprof 服务退出", "error", err)
		}
	}()
}

// runServer 运行 Web 服务
func runServer(cmd *cobra.Command, args []string) {
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	// 根据配置初始化日志
	setupLogger(&cfg.Log)

	logger.Info("JT-Simulate 启动", "version", version)
	logger.Info("服务模式", "host", cfg.Server.Host, "port", cfg.Server.Port)

	// F2：按 config.yaml storage.type 选择 JSON/SQLite 后端
	st, closeStore, err := storage.Open(cfg.Storage.Type, cfg.Storage.Path)
	if err != nil {
		logger.Error("初始化存储失败，回退 JSON 文件存储", "type", cfg.Storage.Type, "error", err)
		st = storage.New(cfg.Storage.Path)
		closeStore = func() error { return nil }
	}
	if cfg.Storage.Type == "sqlite" || cfg.Storage.Type == "sqlite3" || cfg.Storage.Type == "db" {
		logger.Info("存储后端", "type", "sqlite", "path", cfg.Storage.Path)
	}
	eng := engine.NewWithStore(st)
	defer func() { _ = closeStore() }()
	// T4：老版本 data/devices.json 自动迁移（仅 JSON 后端有意义，幂等不删旧文件）
	if cfg.Storage.Type == "" || cfg.Storage.Type == "json" || cfg.Storage.Type == "memory" {
		if _, err := storage.MigrateLegacyDevices(cfg.Storage.Path); err != nil {
			logger.Error("旧版设备数据迁移失败", "error", err)
		}
	}
	if err := eng.LoadDevices(); err != nil {
		logger.Error("加载持久化设备失败", "error", err)
	}
	ws := workshop.New()

	maybeStartPprof() // T2：JT_SIMULATE_PPROF=1 时在本机 127.0.0.1:6060 开启 pprof

	server := api.NewServer(eng, ws)
	server.SetTargets(cfg.Targets)             // ARCH-02/EASE-03：常用目标地址接入
	server.SetSimulatorDefaults(cfg.Simulator) // ARCH-02：simulator.* 默认参数生效

	frontendFS := getFrontendFS()
	if frontendFS == nil {
		logger.Warn("前端文件未找到，仅提供API服务")
	}

	logger.Info("按 Ctrl+C 优雅退出")

	// 服务模式认证提示（SEC-03/04）：未设置 JT_SIMULATE_TOKEN 时后端会生成
	// 一次性随机令牌，远程客户端需设置同名环境变量
	if os.Getenv("JT_SIMULATE_TOKEN") == "" {
		logger.Warn("未设置 JT_SIMULATE_TOKEN：本次启动将生成一次性随机令牌，" +
			"远程客户端无法通过固定令牌访问。建议显式设置该环境变量")
	}

	if cfg.Server.CertFile != "" && cfg.Server.KeyFile != "" {
		logger.Info("启用 HTTPS", "cert", cfg.Server.CertFile)
		if err := server.StartWithTLS(cfg.Server.Host, cfg.Server.Port, cfg.Server.Mode, frontendFS, cfg.Server.CertFile, cfg.Server.KeyFile); err != nil {
			logger.Error("服务启动失败", "error", err)
			os.Exit(1)
		}
	} else {
		if err := server.Start(cfg.Server.Host, cfg.Server.Port, cfg.Server.Mode, frontendFS); err != nil {
			logger.Error("服务启动失败", "error", err)
			os.Exit(1)
		}
	}
}

// runAnalyze 运行分析
func runAnalyze(cmd *cobra.Command, args []string) {
	ws := workshop.New()
	resp := ws.Analyze(&workshop.AnalyzeRequest{
		Protocol: analyzeProtocol,
		Hex:      args[0],
	})

	if analyzeJSON {
		out, _ := json.MarshalIndent(resp, "", "  ")
		fmt.Println(string(out))
		return
	}

	if !resp.Success {
		fmt.Printf("分析失败: %s\n", resp.Error)
		os.Exit(1)
	}

	fmt.Printf("消息ID: %s (%s)\n", resp.MsgID, resp.MsgName)
	fmt.Printf("终端手机号: %s\n", resp.Phone)
	fmt.Printf("流水号: %d\n", resp.SeqNum)
	fmt.Printf("解析结果: %+v\n", resp.Parsed)
}

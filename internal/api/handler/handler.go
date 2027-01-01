package handler

import (
	"fmt"
	"net"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/checker"
	"github.com/suoten/jt-simulate/internal/config"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/mockserver"
	"github.com/suoten/jt-simulate/internal/trajectory"
	"github.com/suoten/jt-simulate/internal/workshop"
)

// Handler API处理器
//
// T3 拆分说明：本文件仅保留结构定义、装配与路由注册；
// 各业务域的 handler 实现拆分至同包下按域命名的文件：
// handler_devices.go / handler_scenario.go / handler_stress.go /
// handler_checker.go / handler_targets.go / handler_knowledge.go /
// handler_mock.go / handler_workshop.go（trajectory.go 原有）。
type Handler struct {
	engine         *engine.Engine
	workshop       *workshop.Workshop
	checker        *checker.Checker
	fuzzer         *checker.Fuzzer
	scenarioEngine *engine.ScenarioEngine
	stressEngine   *engine.StressEngine
	trajEngine     *engine.TrajectoryEngine
	trajStore      *trajectory.Store
	knowledge      *engine.KnowledgeBase // ARCH-03：协议知识库接入 API，不再是死代码
	mock           *mockserver.Server    // EASE-01：内置本地演示平台

	// ARCH-02：config.yaml 中的常用目标地址与仿真器默认参数接入主流程
	targets []config.TargetConfig
	simCfg  config.SimulatorConfig
}

// New 创建处理器
func New(e *engine.Engine, w *workshop.Workshop) *Handler {
	se := engine.NewScenarioEngine()
	for _, s := range engine.DefaultScenarios() {
		se.Register(s)
	}
	return &Handler{
		engine:         e,
		workshop:       w,
		checker:        checker.New(),
		fuzzer:         checker.NewFuzzer(),
		scenarioEngine: se,
		stressEngine:   engine.NewStressEngine(),
		trajEngine:     engine.NewTrajectoryEngine(e.GetDevice),
		trajStore:      trajectory.NewStore("data/routes"),
		knowledge:      engine.NewKnowledgeBase(),
		mock:           mockserver.New(),
	}
}

// Shutdown 停止处理器管理的后台任务（服务关闭时调用）
func (h *Handler) Shutdown() {
	h.trajEngine.StopAll()
	h.stressEngine.Stop()   // 停止压测，避免残留连接与 goroutine（BUG-07）
	h.scenarioEngine.Stop() // 停止场景
	h.mock.Stop()           // 停止内置演示平台（EASE-01）
}

// SetTargets 注入 config.yaml 中的常用目标平台地址列表（ARCH-02 / EASE-03）
func (h *Handler) SetTargets(targets []config.TargetConfig) { h.targets = targets }

// SetSimulatorDefaults 注入 config.yaml 中 simulator.* 默认参数（ARCH-02）
func (h *Handler) SetSimulatorDefaults(sc config.SimulatorConfig) { h.simCfg = sc }

// activeTargetAddr 返回首个 Active 的目标地址（未配置则返回空串）
func (h *Handler) activeTargetAddr() string {
	for _, t := range h.targets {
		if t.Active {
			return t.Address
		}
	}
	if len(h.targets) > 0 {
		return h.targets[0].Address
	}
	return ""
}

// validateTargetAddr 校验目标地址 host:port 格式与端口范围（SEC-08）
func validateTargetAddr(addr string) error {
	if addr == "" {
		return fmt.Errorf("目标地址不能为空")
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("目标地址格式错误，应为 host:port（如 127.0.0.1:7611）: %v", err)
	}
	if host == "" {
		return fmt.Errorf("目标地址缺少主机部分")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("目标端口无效: %s", portStr)
	}
	return nil
}

// RegisterRoutes 注册路由
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api/v1")
	{
		// 报文工坊
		api.POST("/workshop/encode", h.EncodeMessage)
		api.POST("/workshop/analyze", h.AnalyzeMessage)

		// 设备管理
		api.GET("/devices", h.ListDevices)
		api.POST("/devices", h.CreateDevice)
		api.GET("/devices/:id", h.GetDevice)
		api.PUT("/devices/:id", h.UpdateDevice)
		api.POST("/devices/:id/start", h.StartDevice)
		api.POST("/devices/:id/stop", h.StopDevice)
		api.DELETE("/devices/:id", h.DeleteDevice)
		api.POST("/devices/batch/start", h.BatchStartDevices)
		api.POST("/devices/batch/stop", h.BatchStopDevices)
		api.POST("/devices/batch/delete", h.BatchDeleteDevices)

		// 合规检查
		api.POST("/check/compliance", h.CheckCompliance)
		api.POST("/check/fuzz", h.RunFuzz)

		// 场景管理
		api.GET("/scenarios", h.ListScenarios)
		api.GET("/scenarios/:name", h.GetScenario)
		api.POST("/scenarios/run", h.RunScenario)
		api.POST("/scenarios/stop", h.StopScenario)
		api.GET("/scenarios/status", h.ScenarioStatus)

		// 轨迹回放
		api.POST("/trajectory/upload", h.TrajectoryUpload)
		api.GET("/trajectory/routes", h.ListTrajectoryRoutes)
		api.GET("/trajectory/routes/:name", h.GetTrajectoryRoute)
		api.DELETE("/trajectory/routes/:name", h.DeleteTrajectoryRoute)
		api.GET("/trajectory/samples/:name", h.TrajectorySample)
		api.POST("/trajectory/start", h.StartTrajectory)
		api.POST("/trajectory/stop", h.StopTrajectory)
		api.GET("/trajectory/status", h.TrajectoryStatus)

		// 压测
		api.POST("/stress/run", h.RunStress)
		api.POST("/stress/stop", h.StopStress)
		api.GET("/stress/status", h.StressStatus)

		// 常用目标平台地址（config.yaml targets，EASE-03）
		api.GET("/targets", h.ListTargets)
		api.POST("/targets/test", h.TestTarget)

		// 协议知识库（ARCH-03：原死代码模块接入 API）
		api.GET("/knowledge/protocols", h.ListProtocols)
		api.GET("/knowledge/protocols/:name", h.GetProtocol)

		// 内置本地演示平台（EASE-01）
		api.POST("/mock/start", h.MockStart)
		api.POST("/mock/stop", h.MockStop)
		api.GET("/mock/status", h.MockStatus)
		api.POST("/mock/rotate-key", h.MockRotateKey)

		// 引擎统计
		api.GET("/stats", h.GetStats)

		// 可观测性：Prometheus 文本格式指标（T2，受 API 认证保护）
		api.GET("/metrics", h.Metrics)

		// 健康检查
		api.GET("/health", h.Health)
	}
}

// GetStats 引擎统计
func (h *Handler) GetStats(c *gin.Context) {
	stats := h.engine.GetStats()
	c.JSON(http.StatusOK, gin.H{
		"total_devices":  stats.TotalDevices,
		"online_devices": stats.OnlineDevices,
		"total_messages": stats.TotalMessages,
	})
}

// Health 健康检查
func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

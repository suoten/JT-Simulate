package handler

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/checker"
	"github.com/suoten/jt-simulate/internal/config"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/mockserver"
	"github.com/suoten/jt-simulate/internal/simulator/base"
	gbt32960sim "github.com/suoten/jt-simulate/internal/simulator/gbt32960"
	jt808sim "github.com/suoten/jt-simulate/internal/simulator/jt808"
	"github.com/suoten/jt-simulate/internal/trajectory"
	"github.com/suoten/jt-simulate/internal/workshop"
	jt808codec "github.com/suoten/jt-simulate/pkg/codec/jt808"
)

// Handler API处理器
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

		// 引擎统计
		api.GET("/stats", h.GetStats)

		// 健康检查
		api.GET("/health", h.Health)
	}
}

// ListTargets 返回 config.yaml 中配置的常用目标平台地址（EASE-03 前端下拉框数据源）
func (h *Handler) ListTargets(c *gin.Context) {
	list := make([]gin.H, 0, len(h.targets))
	for _, t := range h.targets {
		list = append(list, gin.H{
			"name":     t.Name,
			"protocol": t.Protocol,
			"address":  t.Address,
			"active":   t.Active,
		})
	}
	c.JSON(http.StatusOK, gin.H{"targets": list})
}

// TestTarget TCP 握手连通性测试（EASE-03「一键测通」按钮）
func (h *Handler) TestTarget(c *gin.Context) {
	var req struct {
		Address string `json:"address"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Address == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "address 不能为空"})
		return
	}
	if err := validateTargetAddr(req.Address); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", req.Address, 3*time.Second)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"address": req.Address,
			"error":   "TCP 连接失败: " + err.Error(),
			"hint":    "请确认目标平台已启动、端口正确且防火墙未拦截",
		})
		return
	}
	conn.Close()
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"address":     req.Address,
		"latency_ms":  elapsed,
		"message":     fmt.Sprintf("可达，TCP 握手耗时 %.1fms", elapsed),
	})
}

// ListProtocols 协议知识库列表（ARCH-03）
func (h *Handler) ListProtocols(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"protocols": h.knowledge.ListProtocols()})
}

// GetProtocol 协议知识库详情（ARCH-03）
func (h *Handler) GetProtocol(c *gin.Context) {
	info, err := h.knowledge.GetProtocol(c.Param("name"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"protocol": info})
}

// MockStart 启动内置本地演示平台（EASE-01）
func (h *Handler) MockStart(c *gin.Context) {
	var req struct {
		Port int `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if err := h.mock.Start(req.Port); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	port := h.mock.Port()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"port":    port,
		"message": fmt.Sprintf("演示平台已启动，创建设备时目标地址填 127.0.0.1:%d 即可体验完整闭环", port),
	})
}

// MockStop 停止内置本地演示平台
func (h *Handler) MockStop(c *gin.Context) {
	h.mock.Stop()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "演示平台已停止"})
}

// MockStatus 查询内置演示平台状态
func (h *Handler) MockStatus(c *gin.Context) {
	running, port, conns := h.mock.Status()
	c.JSON(http.StatusOK, gin.H{
		"running":     running,
		"port":        port,
		"connections": conns,
		"target_addr": fmt.Sprintf("127.0.0.1:%d", port),
	})
}

// ============================== 报文工坊 ==============================

func (h *Handler) EncodeMessage(c *gin.Context) {
	var req workshop.EncodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	resp := h.workshop.Encode(&req)
	c.JSON(http.StatusOK, resp)
}

func (h *Handler) AnalyzeMessage(c *gin.Context) {
	var req workshop.AnalyzeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	resp := h.workshop.Analyze(&req)
	c.JSON(http.StatusOK, resp)
}

// ============================== 设备管理 ==============================

func (h *Handler) ListDevices(c *gin.Context) {
	devices := h.engine.ListDevices()
	list := make([]gin.H, 0, len(devices))
	for _, d := range devices {
		list = append(list, gin.H{
			"id":          d.Config.ID,
			"protocol":    d.Config.Protocol,
			"phone":       d.Config.Phone,
			"plate":       d.Config.Plate,
			"plate_color": d.Config.PlateColor,
			"auth_code":   d.Config.AuthCode,
			"imei":        d.Config.IMEI,
			"vin":         d.Config.VIN,
			"iccid":       d.Config.ICCID,
			"start_lat":   d.Config.StartLat,
			"start_lon":   d.Config.StartLon,
			"state":       d.State().String(),
			"target":      d.Config.TargetAddr,
			"interval":    d.Config.LocationInterval,
			"heartbeat":   d.Config.HeartbeatInterval,
		})
	}
	c.JSON(http.StatusOK, gin.H{"devices": list})
}

func (h *Handler) CreateDevice(c *gin.Context) {
	var cfg base.DeviceConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if cfg.ID == "" {
		cfg.ID = cfg.Phone
	}
	if cfg.Phone == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "终端手机号（phone）不能为空"})
		return
	}
	// ARCH-02：config.yaml simulator.* 作为新建设备的默认值兜底
	if cfg.Protocol == "" {
		if h.simCfg.DefaultProtocol != "" {
			cfg.Protocol = h.simCfg.DefaultProtocol
		} else {
			cfg.Protocol = "jt808"
		}
	}
	if cfg.HeartbeatInterval <= 0 && h.simCfg.HeartbeatInterval > 0 {
		cfg.HeartbeatInterval = h.simCfg.HeartbeatInterval
	}
	if cfg.LocationInterval <= 0 && h.simCfg.LocationInterval > 0 {
		cfg.LocationInterval = h.simCfg.LocationInterval
	}
	if cfg.ReconnectInterval <= 0 && h.simCfg.ReconnectInterval > 0 {
		cfg.ReconnectInterval = h.simCfg.ReconnectInterval
	}
	if cfg.TargetAddr == "" {
		cfg.TargetAddr = h.activeTargetAddr()
	}
	if err := validateTargetAddr(cfg.TargetAddr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if err := h.engine.CreateDevice(&cfg); err != nil {
		c.JSON(http.StatusConflict, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "id": cfg.ID})
}

func (h *Handler) GetDevice(c *gin.Context) {
	id := c.Param("id")
	info, err := h.engine.GetDevice(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":       info.Config.ID,
		"protocol": info.Config.Protocol,
		"phone":    info.Config.Phone,
		"plate":    info.Config.Plate,
		"state":    info.State().String(),
		"target":   info.Config.TargetAddr,
		"config":   info.Config,
	})
}

func (h *Handler) StartDevice(c *gin.Context) {
	id := c.Param("id")
	if err := h.engine.StartDevice(c.Request.Context(), id); err != nil {
		errMsg := err.Error()
		if strings.Contains(errMsg, "connectex: No connection") || strings.Contains(errMsg, "connection refused") {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": "无法连接到目标平台，请确认目标地址是否正确且平台已启动", "error_type": "connection_failed"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": errMsg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "设备已启动"})
}

func (h *Handler) StopDevice(c *gin.Context) {
	id := c.Param("id")
	if err := h.engine.StopDevice(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "设备已停止"})
}

func (h *Handler) DeleteDevice(c *gin.Context) {
	id := c.Param("id")
	if err := h.engine.DeleteDevice(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// UpdateDevice 更新设备配置（PUT /devices/:id，ARCH-04）
func (h *Handler) UpdateDevice(c *gin.Context) {
	id := c.Param("id")
	var cfg base.DeviceConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if err := h.engine.UpdateDevice(id, &cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "设备已更新（重启设备后生效）"})
}

// BatchStartDevices 批量启动设备
func (h *Handler) BatchStartDevices(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	started, failed := 0, 0
	for _, id := range req.IDs {
		if err := h.engine.StartDevice(c.Request.Context(), id); err != nil {
			failed++
		} else {
			started++
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": failed == 0, "started": started, "failed": failed})
}

// BatchStopDevices 批量停止设备
func (h *Handler) BatchStopDevices(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	stopped, failed := 0, 0
	for _, id := range req.IDs {
		if err := h.engine.StopDevice(id); err != nil {
			failed++
		} else {
			stopped++
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": failed == 0, "stopped": stopped, "failed": failed})
}

// BatchDeleteDevices 批量删除设备
func (h *Handler) BatchDeleteDevices(c *gin.Context) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	deleted, failed := 0, 0
	for _, id := range req.IDs {
		if err := h.engine.DeleteDevice(id); err != nil {
			failed++
		} else {
			deleted++
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": failed == 0, "deleted": deleted, "failed": failed})
}

// ============================== 合规检查 ==============================

func (h *Handler) CheckCompliance(c *gin.Context) {
	var req struct {
		Protocol string `json:"protocol"`
		Hex      string `json:"hex"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	if req.Protocol == "" {
		req.Protocol = "jt808"
	}

	result, err := h.checker.CheckRaw(req.Protocol, req.Hex)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"result":  result,
	})
}

func (h *Handler) RunFuzz(c *gin.Context) {
	result := h.fuzzer.Run()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"result":  result,
	})
}

// ============================== 场景管理 ==============================

func (h *Handler) ListScenarios(c *gin.Context) {
	scenarios := h.scenarioEngine.List()
	c.JSON(http.StatusOK, gin.H{"scenarios": scenarios})
}

func (h *Handler) GetScenario(c *gin.Context) {
	name := c.Param("name")
	s, err := h.scenarioEngine.Get(name)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *Handler) RunScenario(c *gin.Context) {
	var req struct {
		Name   string `json:"name"`
		Target string `json:"target"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	if h.scenarioEngine.IsRunning() {
		c.JSON(http.StatusConflict, gin.H{"success": false, "error": "已有场景正在运行，请先停止"})
		return
	}

	scenario, err := h.scenarioEngine.Get(req.Name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	targetAddr := req.Target
	if targetAddr == "" {
		targetAddr = "127.0.0.1:7611"
	}
	if err := validateTargetAddr(targetAddr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	phone := "013800009999"
	devCfg := &base.DeviceConfig{
		ID:                "scenario_" + phone,
		Protocol:          scenario.Protocol,
		Phone:             phone,
		Plate:             "场景测试",
		PlateColor:        1,
		TargetAddr:        targetAddr,
		AuthCode:          "scenario_test",
		ProvinceID:        11,
		CityID:            100,
		Manufacturer:      "SUOTEN",
		TerminalModel:     "JT-100",
		TerminalID:        "9999999",
		HeartbeatInterval: 60,
		LocationInterval:  5,
		ReconnectInterval: 15,
		StartLat:          39.9093,
		StartLon:          116.3974,
	}

	// 创建仿真器（统一工厂，jt809/32960 有独立协议栈，其余协议明确报错）
	sim, err := engine.NewSimulator(devCfg)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	sim.SetOnSend(func(data []byte) {
		// 场景设备发送的消息不计入引擎统计
	})

	// wait 动作依赖平台应答监听：链式追加一个原始接收通知（BUG-02）
	platRespCh := make(chan struct{}, 16)
	if r, ok := sim.(interface {
		WrapOnRawRecv(extra base.RawDataHandler)
	}); ok {
		r.WrapOnRawRecv(func([]byte) {
			select {
			case platRespCh <- struct{}{}:
			default:
			}
		})
	}

	ctx, cancelCtx := context.WithTimeout(context.Background(), 10*time.Minute)
	if err := sim.Online(ctx); err != nil {
		cancelCtx()
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": fmt.Sprintf("设备连接失败: %v", err), "error_type": "connection_failed"})
		return
	}

	// 异步执行场景步骤
	go func() {
		defer sim.Offline()
		defer cancelCtx()

		err := h.scenarioEngine.Run(ctx, req.Name, func(step *engine.ScenarioStep) error {
			logger.Info("场景步骤", "name", step.Name, "action", step.Action)

			switch step.Action {
			case "send":
				return runScenarioSend(sim, step)

			case "location":
				return runScenarioLocation(sim, step, scenario.Protocol)

			case "alarm":
				// JT/T 808 表18 标准报警位（PROTO-04）：
				// Bit0=紧急、Bit1=超速、Bit2=疲劳（此前映射完全颠倒）
				alarmType, _ := step.Params["type"].(string)
				var alarmFlag uint32
				switch alarmType {
				case "emergency":
					alarmFlag = jt808sim.AlarmEmergency
				case "overspeed":
					alarmFlag = jt808sim.AlarmOverspeed
				case "fatigue":
					alarmFlag = jt808sim.AlarmFatigue
				default:
					alarmFlag = jt808sim.AlarmEmergency
				}
				switch s := sim.(type) {
				case *jt808sim.Simulator:
					if err := s.SendAlarm(alarmFlag); err != nil {
						return fmt.Errorf("发送报警失败: %w", err)
					}
				case *gbt32960sim.Simulator:
					if err := s.SendAlarm(uint16(alarmFlag)); err != nil {
						return fmt.Errorf("发送报警失败: %w", err)
					}
				}

			case "wait":
				// 等待平台任意应答，超时按步骤配置（默认 5 秒）报错（BUG-02）
				timeout := 5 * time.Second
				if d, ok := step.Params["timeout"].(float64); ok && d > 0 {
					timeout = time.Duration(d) * time.Second
				}
				select {
				case <-platRespCh:
					logger.Debug("场景等待到平台应答", "name", step.Name)
				case <-time.After(timeout):
					return fmt.Errorf("步骤 %q 等待平台应答超时（%s）", step.Name, timeout)
				case <-ctx.Done():
					return ctx.Err()
				}

			case "disconnect":
				sim.Offline()

			default:
				logger.Warn("场景未知action", "action", step.Action)
			}
			return nil
		})
		if err != nil {
			logger.Error("场景运行出错", "scenario", req.Name, "error", err)
		} else {
			logger.Info("场景运行完成", "scenario", req.Name)
		}
	}()

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "场景已启动: " + req.Name})
}

// runScenarioSend 真实发送场景步骤指定的协议消息（BUG-02 修复：此前仅打日志不发包）
func runScenarioSend(sim engine.Simulator, step *engine.ScenarioStep) error {
	msgIDStr, _ := step.Params["msg_id"].(string)
	switch s := sim.(type) {
	case *jt808sim.Simulator:
		switch msgIDStr {
		case "0x0100", "register":
			// 复用仿真器注册逻辑不可行（私有），按配置构造注册报文
			cfg := s.Config()
			body := &jt808codec.RegisterMessage{
				ProvinceID:    uint16(cfg.ProvinceID),
				CityID:        uint16(cfg.CityID),
				Manufacturer:  cfg.Manufacturer,
				TerminalModel: cfg.TerminalModel,
				TerminalID:    cfg.TerminalID,
				PlateColor:    cfg.PlateColor,
				PlateNumber:   cfg.Plate,
				VIN:           cfg.VIN,
			}
			data, err := s.EncodeMessage(jt808codec.MsgIDRegister, body)
			if err != nil {
				return fmt.Errorf("编码注册报文失败: %w", err)
			}
			return s.Send(data)
		case "0x0102", "auth":
			cfg := s.Config()
			data, err := s.EncodeMessage(jt808codec.MsgIDAuth, &jt808codec.AuthMessage{AuthCode: cfg.AuthCode, IMEI: cfg.IMEI})
			if err != nil {
				return fmt.Errorf("编码鉴权报文失败: %w", err)
			}
			return s.Send(data)
		case "0x0002", "heartbeat":
			data, err := s.EncodeMessage(jt808codec.MsgIDHeartbeat, &jt808codec.HeartbeatMessage{})
			if err != nil {
				return fmt.Errorf("编码心跳报文失败: %w", err)
			}
			return s.Send(data)
		case "0x0704", "location_batch":
			loc := &jt808codec.LocationMessage{
				StatusFlag: jt808sim.DefaultStatusFlag,
				Latitude:   s.CurLat(),
				Longitude:  s.CurLon(),
				Altitude:   jt808sim.DefaultAltitude,
				Speed:      uint16(s.CurSpeed() * 10),
				Direction:  s.CurDir(),
				Time:       time.Now().Format("060102150405"),
			}
			batch := &jt808codec.LocationBatchMessage{Type: 0, Items: []*jt808codec.LocationMessage{loc}}
			data, err := s.EncodeMessage(jt808codec.MsgIDLocationBatch, batch)
			if err != nil {
				return fmt.Errorf("编码批量位置失败: %w", err)
			}
			return s.Send(data)
		default:
			// 支持直接发送自定义 hex 报文
			if hexStr, ok := step.Params["hex"].(string); ok && hexStr != "" {
				raw, err := hex.DecodeString(strings.TrimSpace(hexStr))
				if err != nil {
					return fmt.Errorf("场景 hex 报文解码失败: %w", err)
				}
				return s.Send(raw)
			}
			return fmt.Errorf("场景 send 步骤不支持的 msg_id: %s", msgIDStr)
		}
	default:
		return fmt.Errorf("协议不支持 send 步骤: %s", msgIDStr)
	}
}

// runScenarioLocation 场景位置动作：使用步骤提供的坐标并回传发送错误
func runScenarioLocation(sim engine.Simulator, step *engine.ScenarioStep, protocol string) error {
	speedF, _ := step.Params["speed"].(float64)
	if speedF == 0 {
		if speedI, ok := step.Params["speed"].(int); ok {
			speedF = float64(speedI)
		}
	}
	lat, _ := step.Params["lat"].(float64)
	lon, _ := step.Params["lon"].(float64)

	s, ok := sim.(*jt808sim.Simulator)
	if !ok {
		return fmt.Errorf("协议 %s 不支持位置动作", protocol)
	}
	if lat != 0 && lon != 0 {
		// 使用步骤配置的坐标（此前被忽略，见 BUG-02）
		s.SetPosition(lat, lon)
	}
	s.SetSpeed(speedF)
	if err := s.SendLocation(s.CurLat(), s.CurLon(), uint16(speedF*10), s.CurDir()); err != nil {
		return fmt.Errorf("发送位置失败: %w", err)
	}
	return nil
}

func (h *Handler) StopScenario(c *gin.Context) {
	if !h.scenarioEngine.IsRunning() {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": "没有正在运行的场景"})
		return
	}
	h.scenarioEngine.Stop()
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "场景已停止"})
}

func (h *Handler) ScenarioStatus(c *gin.Context) {
	running := h.scenarioEngine.IsRunning()
	name := h.scenarioEngine.RunningName()
	current, total := h.scenarioEngine.Progress()

	resp := gin.H{
		"running":       running,
		"scenario_name": name,
		"current_step":  current,
		"total_steps":   total,
	}
	if total > 0 {
		resp["progress"] = fmt.Sprintf("%d/%d", current+1, total)
		resp["progress_percent"] = int(float64(current+1) / float64(total) * 100)
	} else {
		resp["progress"] = "-"
		resp["progress_percent"] = 0
	}
	c.JSON(http.StatusOK, resp)
}

// ============================== 压测 ==============================

func (h *Handler) RunStress(c *gin.Context) {
	var cfg engine.StressConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	if h.stressEngine.IsRunning() {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "压测正在运行中"})
		return
	}

	if cfg.DeviceCount <= 0 || cfg.DeviceCount > 10000 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "设备数量必须在 1-10000 之间"})
		return
	}
	if cfg.Duration <= 0 || cfg.Duration > 3600 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "持续时间必须在 1-3600 秒之间"})
		return
	}
	if err := validateTargetAddr(cfg.TargetAddr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if cfg.PhoneStart == "" {
		cfg.PhoneStart = "013800000000"
	}
	if cfg.Interval <= 0 {
		cfg.Interval = 30
	}

	go func() {
		result, err := h.stressEngine.Run(context.Background(), &cfg)
		if err != nil {
			logger.Error("压测运行错误", "error", err)
			return
		}
		logger.Info("压测完成", "online", result.OnlineDevices, "messages", result.TotalMessages, "errors", result.ErrorCount)
	}()

	c.JSON(http.StatusOK, gin.H{"success": true, "message": fmt.Sprintf("压测已启动: %d台设备, %d秒", cfg.DeviceCount, cfg.Duration)})
}

func (h *Handler) StopStress(c *gin.Context) {
	h.stressEngine.Stop()
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) StressStatus(c *gin.Context) {
	result := h.stressEngine.GetResult()
	resp := gin.H{
		"running": h.stressEngine.IsRunning(),
	}
	if result != nil {
		resp["result"] = result
	}
	c.JSON(http.StatusOK, resp)
}

// ============================== 统计 ==============================

func (h *Handler) GetStats(c *gin.Context) {
	stats := h.engine.GetStats()
	c.JSON(http.StatusOK, gin.H{
		"total_devices":  stats.TotalDevices,
		"online_devices": stats.OnlineDevices,
		"total_messages": stats.TotalMessages,
	})
}

// ============================== 健康检查 ==============================

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

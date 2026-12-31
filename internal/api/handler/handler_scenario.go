package handler

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"
	gbt32960sim "github.com/suoten/jt-simulate/internal/simulator/gbt32960"
	jt808sim "github.com/suoten/jt-simulate/internal/simulator/jt808"
	jt808codec "github.com/suoten/jt-simulate/pkg/codec/jt808"
)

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

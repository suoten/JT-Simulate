package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/logger"
)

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

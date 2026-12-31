package handler

import (
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/simulator/base"
)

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
	// F3：可选 SM4 密钥校验（hex 32 字符 = 16 字节）
	if cfg.EncryptKey != "" {
		if len(cfg.EncryptKey) != 32 {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "encrypt_key 须为 32 个 hex 字符（16 字节 SM4 密钥），留空则不加密"})
			return
		}
		if _, err := hex.DecodeString(cfg.EncryptKey); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "encrypt_key 不是合法的 hex 字符串: " + err.Error()})
			return
		}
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

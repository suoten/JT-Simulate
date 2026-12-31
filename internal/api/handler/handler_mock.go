package handler

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ============================== 内置演示平台（EASE-01） ==============================

// MockStart 启动内置本地演示平台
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

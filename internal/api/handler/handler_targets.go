package handler

import (
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ============================== 目标地址（config.yaml targets） ==============================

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
		"success":    true,
		"address":    req.Address,
		"latency_ms": elapsed,
		"message":    fmt.Sprintf("可达，TCP 握手耗时 %.1fms", elapsed),
	})
}

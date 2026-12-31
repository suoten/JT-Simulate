package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/metrics"
)

// ============================== 可观测性（T2） ==============================

// Metrics Prometheus 文本格式指标端点（GET /api/v1/metrics）。
// 位于 /api/ 路径下，服务模式自动受 token 认证保护。
// 瞬时 gauges（设备/在线数/WS 客户端）在 server.go 装配时通过
// metrics.SetGauges 注册一次（hub 与 engine 引用只在 server 层可用）。
func (h *Handler) Metrics(c *gin.Context) {
	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	metrics.Render(c.Writer)
}

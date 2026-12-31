package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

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

package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ============================== 协议知识库（ARCH-03） ==============================

// ListProtocols 协议知识库列表
func (h *Handler) ListProtocols(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"protocols": h.knowledge.ListProtocols()})
}

// GetProtocol 协议知识库详情
func (h *Handler) GetProtocol(c *gin.Context) {
	info, err := h.knowledge.GetProtocol(c.Param("name"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"protocol": info})
}

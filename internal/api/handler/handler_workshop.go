package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/workshop"
)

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

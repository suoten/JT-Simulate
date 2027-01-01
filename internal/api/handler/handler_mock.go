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
		Port   int    `json:"port"`
		SM4Key string `json:"sm4_key"` // F3：可选，hex 32 字符 = 16 字节 SM4 预共享密钥
	}
	if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if req.SM4Key != "" && len(req.SM4Key) != 32 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "sm4_key 须为 32 个 hex 字符（16 字节）"})
		return
	}
	h.mock.SetSM4KeyHex(req.SM4Key)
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
	keyOK, keyFail := h.mock.KeyDistResults()
	c.JSON(http.StatusOK, gin.H{
		"running":          running,
		"port":             port,
		"connections":      conns,
		"target_addr":      fmt.Sprintf("127.0.0.1:%d", port),
		"key_dist_ok":      keyOK,  // F3 二期：SM4 密钥分发成功应答数
		"key_dist_fail":    keyFail, // F3 二期：SM4 密钥分发失败应答数
	})
}

// MockRotateKey SM4 密钥分发/轮换（F3 二期）：向所有已连接的 JT/T 808 终端
// 下发 0x8900 透传（新密钥），平台随即切换自身密钥；终端应用后回
// 0x0001 + 0x0900 应答（新密钥加密），结果计入 key_dist_ok / key_dist_fail。
func (h *Handler) MockRotateKey(c *gin.Context) {
	var req struct {
		SM4Key string `json:"sm4_key"` // 新密钥，hex 32 字符 = 16 字节
	}
	if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	if len(req.SM4Key) != 32 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "sm4_key 须为 32 个 hex 字符（16 字节）"})
		return
	}
	sent, err := h.mock.DistributeSM4Key(req.SM4Key)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"sent":    sent,
		"message": fmt.Sprintf("已向 %d 个在线终端下发新 SM4 密钥（0x8900）", sent),
	})
}

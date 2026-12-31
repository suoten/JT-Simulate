package websocket

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/suoten/jt-simulate/internal/logger"
)

// upgrader 带 Origin 校验：仅允许同源与本机源，阻断跨站 WebSocket 劫持（SEC-02）
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true // 非浏览器客户端（无 Origin）放行
		}
		return isSameOriginOrLocal(origin, r.Host)
	},
}

// isSameOriginOrLocal 判断 Origin 是否与请求 Host 同源，或为本机回环源
func isSameOriginOrLocal(origin, host string) bool {
	normalize := func(s string) string {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "http://"), "https://")
		s = strings.TrimPrefix(s, "ws://")
		s = strings.TrimPrefix(s, "wss://")
		return strings.ToLower(s)
	}
	o := normalize(origin)
	h := normalize(host)
	if o == h || h == "" {
		return true
	}
	// 本机回环源（同端口）
	for _, prefix := range []string{"localhost:", "127.0.0.1:", "[::1]:"} {
		if strings.HasPrefix(o, prefix) && strings.HasSuffix(o, strings.TrimPrefix(h, "127.0.0.1")) {
			return true
		}
	}
	// 桌面模式经 Wails 加载的本地资源
	if strings.HasPrefix(o, "wails.localhost") || strings.HasPrefix(o, "wails://") {
		return true
	}
	return false
}

const (
	// clientSendQueue 单个客户端的发送队列长度；积压时丢弃最旧帧并计数提醒，
	// 不再直接踢除连接（ARCH-06/PERF-02：64 条小队列曾导致监控页被静默断开）
	clientSendQueue = 256
	// wsWriteTimeout 单条消息写超时：超过即判定客户端失活
	wsWriteTimeout = 10 * time.Second
	// wsPingInterval 服务端 ping 周期（配合读空闲超时检测半开连接）
	wsPingInterval = 30 * time.Second
	// wsReadIdleTimeout 读空闲超时：超过未收到任何数据/pong 即断开
	wsReadIdleTimeout = 90 * time.Second
	// wsMaxClientFrame 客户端上行帧大小上限（SEC-02：防止超大 JSON 帧撑爆内存）
	wsMaxClientFrame = 4096
)

// clientEntry 单个 WebSocket 客户端。
// 写操作全部由独立的写 goroutine 串行执行（经 send 队列），
// 因此无需写锁；done 保证退出信号只广播一次。
type clientEntry struct {
	conn *websocket.Conn
	send chan *preparedMsg
	done chan struct{}
	once sync.Once
	// filterDevice 非空时仅向该客户端推送指定设备（phone）的报文（ARCH-06）
	filterDevice string
	dropped      uint64 // 因队列积压被丢弃的帧数
}

// preparedMsg 预序列化消息（PERF-02：N 个客户端共享一次 json.Marshal）
type preparedMsg struct {
	data []byte
}

func (c *clientEntry) shutdown() {
	c.once.Do(func() {
		close(c.done)
		c.conn.Close()
	})
}

// Hub WebSocket Hub，管理所有WebSocket连接并广播消息
type Hub struct {
	mu      sync.RWMutex
	clients map[*clientEntry]bool
	closed  bool
	// clientCount 原子客户端计数：0 客户端时广播走零分配快路径（PERF-01）
	clientCount atomic.Int64
	// droppedTotal 全局丢弃帧总数（T2 metrics：所有客户端累计）
	droppedTotal atomic.Uint64
}

// ClientsCount 当前 WebSocket 监控客户端数（T2 metrics）
func (h *Hub) ClientsCount() int64 { return h.clientCount.Load() }

// DroppedTotal 因慢客户端队列积压丢弃的帧总数（T2 metrics）
func (h *Hub) DroppedTotal() uint64 { return h.droppedTotal.Load() }

// New 创建Hub
func NewHub() *Hub {
	return &Hub{
		clients: make(map[*clientEntry]bool),
	}
}

// HandleWS 处理WebSocket连接
func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Error("WebSocket upgrade error", "error", err)
		return
	}
	// 限制客户端上行帧体积，防止恶意超大 JSON 帧导致内存暴涨（SEC-02）
	conn.SetReadLimit(wsMaxClientFrame)

	entry := &clientEntry{
		conn:         conn,
		send:         make(chan *preparedMsg, clientSendQueue),
		done:         make(chan struct{}),
		filterDevice: r.URL.Query().Get("device"),
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		conn.Close()
		return
	}
	h.clients[entry] = true
	h.mu.Unlock()
	h.clientCount.Add(1)

	// 写 goroutine：串行消费发送队列，带写超时和 ping 保活
	go h.writePump(entry)

	// 读循环：驱动 pong/保活检测；读到错误（客户端关闭/超时）时清理
	defer h.removeClient(entry)
	conn.SetReadDeadline(time.Now().Add(wsReadIdleTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(wsReadIdleTimeout))
		return nil
	})
	for {
		var msg map[string]interface{}
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
	}
}

// HasClients 是否存在已连接的监控客户端（PERF-01：0 客户端时调用方可跳过解码与编码）
func (h *Hub) HasClients() bool {
	return h.clientCount.Load() > 0
}

// writePump 单客户端写循环
func (h *Hub) writePump(c *clientEntry) {
	ticker := time.NewTicker(wsPingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case msg, ok := <-c.send:
			if !ok {
				return
			}
			// 队列积压过半时补发丢弃计数提醒（ARCH-06）
			if len(c.send) == clientSendQueue/2 && c.dropped > 0 {
				h.notifyDropped(c)
			}
			c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg.data); err != nil {
				h.removeClient(c)
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				h.removeClient(c)
				return
			}
		}
	}
}

// notifyDropped 通知客户端当前累计丢弃的帧数
func (h *Hub) notifyDropped(c *clientEntry) {
	payload, _ := json.Marshal(map[string]interface{}{
		"type":          "dropped_count",
		"dropped_count": atomic.LoadUint64(&c.dropped),
	})
	select {
	case c.send <- &preparedMsg{data: payload}:
	default:
	}
}

// removeClient 移除并关闭客户端（幂等）
func (h *Hub) removeClient(c *clientEntry) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
	} else {
		h.mu.Unlock()
		c.shutdown()
		return
	}
	h.mu.Unlock()
	h.clientCount.Add(-1)
	c.shutdown()
}

// Broadcast 广播预序列化消息给所有匹配过滤条件的客户端。
// 非阻塞投递：队列积满的慢客户端丢弃最旧帧并累计 dropped 计数，
// 绝不阻塞调用方（调用方是设备心跳/位置上报 goroutine，阻塞会停摆设备）。
func (h *Hub) BroadcastPrepared(msg *preparedMsg, phone string) {
	if h.clientCount.Load() == 0 {
		return // 零客户端零分配快路径（PERF-01）
	}
	h.mu.RLock()
	if h.closed {
		h.mu.RUnlock()
		return
	}
	for c := range h.clients {
		if c.filterDevice != "" && c.filterDevice != phone {
			continue
		}
		select {
		case c.send <- msg:
		default:
			// 发送队列已满：丢弃最旧帧并计数，不再直接踢除（ARCH-06）
			select {
			case <-c.send:
				atomic.AddUint64(&c.dropped, 1)
				h.droppedTotal.Add(1)
			default:
			}
			select {
			case c.send <- msg:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

// Broadcast 广播原始对象（兼容旧调用方；内部做一次性序列化）
func (h *Hub) Broadcast(msg interface{}) {
	payload, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.BroadcastPrepared(&preparedMsg{data: payload}, "")
}

// Close 关闭 Hub（进程关闭时调用）：踢除全部客户端，
// 否则被 hijack 的 WebSocket 连接不受 http.Server.Shutdown 影响
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	clients := make([]*clientEntry, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.clients = make(map[*clientEntry]bool)
	h.mu.Unlock()

	for _, c := range clients {
		c.shutdown()
	}
	h.clientCount.Store(0)
}

// BroadcastMessage 广播一条消息记录（用于实时监控）。
// protocol 为设备实际协议（ARCH-01：不再硬编码 jt808）；
// 仅在有客户端时执行 hex 编码与序列化（PERF-01），
// 去除重复的 raw_hex 字段（PERF-01）
func (h *Hub) BroadcastMessage(direction, phone, protocol, msgName, msgID string, raw []byte) {
	if h.clientCount.Load() == 0 {
		return // 0 客户端零解码/零编码快路径
	}
	now := time.Now()
	summary := msgName
	if msgID != "" {
		summary = msgName + " (" + msgID + ")"
	}
	payload, err := json.Marshal(map[string]interface{}{
		"direction": direction,
		"phone":     phone,
		"msg_name":  msgName,
		"msg_id":    msgID,
		"summary":   summary,
		"protocol":  protocol,
		"hex":       hex.EncodeToString(raw),
		"time":      now.Format("15:04:05.000"),
	})
	if err != nil {
		return
	}
	h.BroadcastPrepared(&preparedMsg{data: payload}, phone)
}

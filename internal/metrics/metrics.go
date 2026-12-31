// Package metrics 轻量可观测性计数器（T2）。
//
// 刻意不引入 prometheus/client_golang 依赖（与 PERF-10 不引入 gzip 依赖同一原则）：
// 仅用标准库 atomic 计数器 + Prometheus 文本格式（version 0.0.4）渲染，
// 可直接被 Prometheus / VictoriaMetrics 抓取。
package metrics

import (
	"fmt"
	"io"
	"sync/atomic"
)

var (
	// MessagesUp 设备上行（终端 → 平台）消息总数
	MessagesUp atomic.Int64
	// MessagesDown 平台下行（平台 → 终端）消息总数
	MessagesDown atomic.Int64
	// MockConns 演示平台当前连接数（由 mockserver 维护）
	MockConns atomic.Int64
	// HTTPRequests API 请求总数
	HTTPRequests atomic.Int64
	// HTTPErrors 4xx/5xx 响应总数
	HTTPErrors atomic.Int64
)

// GaugeFunc 运行时读取的瞬时值（由 server/hub 注入，避免包间循环依赖）
var (
	wsClients    func() int64
	wsDropped    func() uint64
	devicesTotal func() int64
	devicesUp    func() int64
	messagesEng  func() int64
)

// SetGauges 注册瞬时值读取函数（server.go 装配时调用一次）
func SetGauges(
	clients func() int64,
	dropped func() uint64,
	total func() int64,
	online func() int64,
	messages func() int64,
) {
	wsClients, wsDropped = clients, dropped
	devicesTotal, devicesUp, messagesEng = total, online, messages
}

// gauge 描述符：name, help, 读取函数
type gaugeDesc struct {
	name string
	help string
	val  func() int64
}

// Render 输出 Prometheus 文本格式
func Render(w io.Writer) {
	gauges := []gaugeDesc{
		{"jt_simulate_devices_total", "Total devices registered", func() int64 { return call(devicesTotal) }},
		{"jt_simulate_devices_online", "Currently online devices", func() int64 { return call(devicesUp) }},
		{"jt_simulate_messages_total", "Total messages seen by engine", func() int64 { return call(messagesEng) }},
		{"jt_simulate_messages_up_total", "Terminal-to-platform messages", func() int64 { return MessagesUp.Load() }},
		{"jt_simulate_messages_down_total", "Platform-to-terminal messages", func() int64 { return MessagesDown.Load() }},
		{"jt_simulate_ws_clients", "Connected WebSocket monitor clients", func() int64 { return callI(wsClients) }},
		{"jt_simulate_ws_dropped_total", "WS frames dropped due to slow clients", func() int64 { return int64(callU(wsDropped)) }},
		{"jt_simulate_mock_connections", "Built-in mock platform connections", func() int64 { return MockConns.Load() }},
		{"jt_simulate_http_requests_total", "API requests served", func() int64 { return HTTPRequests.Load() }},
		{"jt_simulate_http_errors_total", "API 4xx/5xx responses", func() int64 { return HTTPErrors.Load() }},
	}
	for _, g := range gauges {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", g.name, g.help, g.name, g.name, g.val())
	}
}

func call(f func() int64) int64 {
	if f == nil {
		return 0
	}
	return f()
}

func callI(f func() int64) int64 { return call(f) }

func callU(f func() uint64) uint64 {
	if f == nil {
		return 0
	}
	return f()
}

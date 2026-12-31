package engine

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/suoten/jt-simulate/internal/simulator/base"
)

// StressConfig 压测配置
type StressConfig struct {
	DeviceCount int    `json:"device_count"`
	Duration    int    `json:"duration"` // 秒
	TargetAddr  string `json:"target_addr"`
	Protocol    string `json:"protocol"`
	PhoneStart  string `json:"phone_start"`
	Interval    int    `json:"interval"` // 位置上报间隔（秒）
}

// StressResult 压测结果
type StressResult struct {
	TotalDevices  int64     `json:"total_devices"`
	OnlineDevices int64     `json:"online_devices"`
	TotalMessages int64     `json:"total_messages"`
	ErrorCount    int64     `json:"error_count"`
	Duration      int       `json:"duration"`
	AvgMsgRate    float64   `json:"avg_msg_rate"` // 消息/秒
	AvgLatency    float64   `json:"avg_latency"`  // 毫秒
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
	Errors        []string  `json:"errors,omitempty"`
}

// maxErrorSamples 记录到结果中的错误样本上限（避免结果对象无限膨胀）
const maxErrorSamples = 100

// maxLatencySamples 延迟采样上限
const maxLatencySamples = 1000

// StressEngine 压测引擎
type StressEngine struct {
	mu       sync.RWMutex
	running  bool
	cancel   context.CancelFunc
	done     chan struct{} // Run 退出时关闭：Stop/再次 Run 可等待后台清理完成（BUG-06）
	result   *StressResult
	msgCount int64
	errCount int64

	latMu      sync.Mutex
	latencySum float64
	latencyN   int64
}

// NewStressEngine 创建压测引擎
func NewStressEngine() *StressEngine {
	return &StressEngine{}
}

// Run 运行压测
func (e *StressEngine) Run(ctx context.Context, cfg *StressConfig) (*StressResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	// 原子占用运行标记：防止并发 Run 双跑、cancel 被覆盖导致第一次压测无法停止
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("stress test already running")
	}
	e.running = true
	e.cancel = cancel
	e.done = make(chan struct{})
	e.msgCount = 0
	e.errCount = 0
	e.latencySum = 0
	e.latencyN = 0
	e.mu.Unlock()

	// BUG-06：running 只由 Run 的 defer 复位；Stop 不再提前复位，
	// 且通过 done channel 等待后台清理（Offline）真正完成
	defer func() {
		e.mu.Lock()
		e.running = false
		done := e.done
		e.mu.Unlock()
		if done != nil {
			close(done)
		}
	}()

	result := &StressResult{
		StartTime:    time.Now(),
		TotalDevices: int64(cfg.DeviceCount),
	}
	e.mu.Lock()
	e.result = result
	e.mu.Unlock()

	protocol := cfg.Protocol
	if protocol == "" {
		protocol = "jt808"
	}

	// 按批次创建设备
	batchSize := 50
	if cfg.DeviceCount < batchSize {
		batchSize = cfg.DeviceCount
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var devices []Simulator // 使用 Simulator 接口，而非 interface{}
	var errMu sync.Mutex
	errSamples := make([]string, 0, 16)

	recordErr := func(format string, args ...interface{}) {
		atomic.AddInt64(&e.errCount, 1)
		errMu.Lock()
		if len(errSamples) < maxErrorSamples {
			errSamples = append(errSamples, fmt.Sprintf(format, args...))
		}
		errMu.Unlock()
	}

	// PERF-04：可取消的启动间隔定时器（替代 time.After 分配 + 阻塞 Sleep）
	stagger := time.NewTimer(0)
	stagger.Stop()

	for i := 0; i < cfg.DeviceCount; i++ {
		stagger.Reset(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			stagger.Stop()
			goto waitForDevices
		case <-stagger.C:
		}

		phone := incrementPhone(cfg.PhoneStart, i)
		devCfg := &base.DeviceConfig{
			ID:                phone,
			Protocol:          protocol,
			Phone:             phone,
			Plate:             fmt.Sprintf("测%05d", i),
			PlateColor:        2,
			TargetAddr:        cfg.TargetAddr,
			AuthCode:          "stress_test",
			ProvinceID:        11,
			CityID:            100,
			Manufacturer:      "STRESS",
			TerminalModel:     "S-100",
			TerminalID:        fmt.Sprintf("%07d", i),
			HeartbeatInterval: 60,
			LocationInterval:  cfg.Interval,
			ReconnectInterval: 15,
			StartLat:          39.9093 + float64(i)*0.0001,
			StartLon:          116.3974 + float64(i)*0.0001,
		}

		sim, err := createSimulator(devCfg)
		if err != nil {
			recordErr("创建设备 #%d 失败: %v", i, err)
			continue
		}

		mu.Lock()
		devices = append(devices, sim)
		mu.Unlock()

		wg.Add(1)
		go func(s Simulator, idx int) {
			defer wg.Done()
			// 设置发送回调——所有消息（注册/鉴权/心跳/位置）都计入总数
			s.SetOnSend(func(data []byte) {
				atomic.AddInt64(&e.msgCount, 1)
			})
			// 采样建连耗时（ AvgLatency 指标，此前从未被填充）
			start := time.Now()
			err := s.Online(ctx)
			elapsedMs := float64(time.Since(start).Milliseconds())
			if err != nil {
				recordErr("设备 #%d 上线失败: %v", idx, err)
				return
			}
			e.latMu.Lock()
			if e.latencyN < maxLatencySamples {
				e.latencySum += elapsedMs
				e.latencyN++
			}
			e.latMu.Unlock()
			atomic.AddInt64(&result.OnlineDevices, 1)
		}(sim, i)

		// 批量等待（可取消，PERF-04：不再无视 ctx 阻塞 100ms）
		if (i+1)%batchSize == 0 {
			batchTimer := time.NewTimer(100 * time.Millisecond)
			select {
			case <-ctx.Done():
				batchTimer.Stop()
				goto waitForDevices
			case <-batchTimer.C:
			}
		}
	}

	// 等待所有设备尝试连接
waitForDevices:
	wg.Wait()

	// 等待压测持续时间
	timer := time.NewTimer(time.Duration(cfg.Duration) * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-timer.C:
	}

	// PERF-04：并发池停止所有设备（替代串行逐个 Offline）
	offlineWg := sync.WaitGroup{}
	offlineSem := make(chan struct{}, 64)
	for _, s := range devices {
		offlineWg.Add(1)
		offlineSem <- struct{}{}
		go func(sim Simulator) {
			defer offlineWg.Done()
			sim.Offline()
			<-offlineSem
		}(s)
	}
	offlineWg.Wait()

	result.EndTime = time.Now()
	result.Duration = int(result.EndTime.Sub(result.StartTime).Seconds())
	result.TotalMessages = atomic.LoadInt64(&e.msgCount)
	result.ErrorCount = atomic.LoadInt64(&e.errCount)
	result.OnlineDevices = atomic.LoadInt64(&result.OnlineDevices)
	if result.Duration > 0 {
		result.AvgMsgRate = float64(result.TotalMessages) / float64(result.Duration)
	}
	e.latMu.Lock()
	if e.latencyN > 0 {
		result.AvgLatency = e.latencySum / float64(e.latencyN)
	}
	e.latMu.Unlock()
	errMu.Lock()
	if len(errSamples) > 0 {
		result.Errors = errSamples
	}
	errMu.Unlock()

	return result, nil
}

// Stop 停止压测（等待后台设备清理完成或超时后返回，BUG-06）
func (e *StressEngine) Stop() {
	e.mu.RLock()
	cancel := e.cancel
	done := e.done
	e.mu.RUnlock()
	// 注意：不复位 running —— 由 Run 的 defer 统一复位，
	// 防止"停止→立即重启"时后台清理尚未完成就允许新一轮压测启动
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	}
}

// Shutdown 停止压测并等待退出（服务优雅关闭时使用）
func (e *StressEngine) Shutdown() {
	e.Stop()
}

// IsRunning 是否正在运行
func (e *StressEngine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.running
}

// GetResult 获取压测结果（运行中返回实时进度，结束后返回最终结果）
func (e *StressEngine) GetResult() *StressResult {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.result == nil {
		return nil
	}
	// 返回实时或最终结果
	r := &StressResult{
		TotalDevices:  e.result.TotalDevices,
		OnlineDevices: atomic.LoadInt64(&e.result.OnlineDevices),
		TotalMessages: atomic.LoadInt64(&e.msgCount),
		ErrorCount:    atomic.LoadInt64(&e.errCount),
		StartTime:     e.result.StartTime,
	}
	if e.running {
		r.Duration = int(time.Since(e.result.StartTime).Seconds())
	} else {
		r.Duration = e.result.Duration
		r.EndTime = e.result.EndTime
		r.AvgLatency = e.result.AvgLatency
		r.Errors = e.result.Errors
	}
	if r.Duration > 0 {
		r.AvgMsgRate = float64(r.TotalMessages) / float64(r.Duration)
	}
	e.latMu.Lock()
	if e.latencyN > 0 && e.running {
		r.AvgLatency = e.latencySum / float64(e.latencyN)
	}
	e.latMu.Unlock()
	return r
}

// incrementPhone 手机号递增（BUG-10：支持 11–20 位任意长度，big.Int 递增并检测溢出）
func incrementPhone(baseStr string, inc int) string {
	if baseStr == "" {
		baseStr = "013800000000"
	}
	// 校验：必须是全数字且长度在合理范围（11–20 位）
	if len(baseStr) < 11 || len(baseStr) > 20 {
		return fmt.Sprintf("0138000%05d", inc)
	}
	for _, ch := range baseStr {
		if ch < '0' || ch > '9' {
			return fmt.Sprintf("0138000%05d", inc)
		}
	}

	n := new(big.Int)
	if _, ok := n.SetString(baseStr, 10); !ok {
		return fmt.Sprintf("0138000%05d", inc)
	}
	n.Add(n, big.NewInt(int64(inc)))

	out := n.String()
	// 溢出导致位数超过原始长度：说明手机号进位溢出，会产生重复号码，回退为固定段
	if len(out) > len(baseStr) {
		return baseStr[:len(baseStr)-5] + fmt.Sprintf("%05d", inc%100000)
	}
	// 保持前导零（手机号可能以 0 开头）
	for len(out) < len(baseStr) {
		out = "0" + out
	}
	return out
}

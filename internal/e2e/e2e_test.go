// Package e2e 端到端闭环测试（F5 / ROADMAP）。
//
// 进程内拉起：内置演示平台（真实 TCP 监听）+ 引擎 + gin 路由（httptest），
// 通过 HTTP API 完成「启动演示平台 → 创建设备 → 启动 → 断言上线与报文交互 →
// 停止清理」的完整用户路径，覆盖 jt808 与 gbt32960 两条协议栈。
// CI 中作为必过门槛（.github/workflows/ci.yml）。
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/suoten/jt-simulate/internal/api/handler"
	"github.com/suoten/jt-simulate/internal/engine"
	"github.com/suoten/jt-simulate/internal/workshop"
)

// e2eEnv 端到端测试环境
type e2eEnv struct {
	api *httptest.Server
}

func newEnv(t *testing.T) *e2eEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)

	eng := engine.NewWithStorage(filepath.Join(t.TempDir(), "devices.json"))
	h := handler.New(eng, workshop.New())
	r := gin.New()
	h.RegisterRoutes(r)
	ts := httptest.NewServer(r)
	t.Cleanup(func() {
		h.Shutdown()
		// 停设备并同步 flush 挂起的防抖保存：否则 DELETE 设备触发的防抖
		// 写盘定时器可能在 t.TempDir 清理后触发，导致 Windows 下清理竞态
		eng.StopAll()
		ts.Close()
	})
	return &e2eEnv{api: ts}
}

// call 执行一次 API 调用，返回响应体 JSON
func (e *e2eEnv) call(t *testing.T, method, path string, body interface{}) map[string]interface{} {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, e.api.URL+path, rd)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s decode: %v", method, path, err)
	}
	return out
}

// waitFor 轮询直到 cond 成立或超时
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("等待超时（%s）: %s", timeout, what)
}

// deviceState 查询指定设备状态（空串表示不存在）
func (e *e2eEnv) deviceState(t *testing.T, id string) string {
	t.Helper()
	out := e.call(t, "GET", "/api/v1/devices", nil)
	devices, _ := out["devices"].([]interface{})
	for _, d := range devices {
		m, _ := d.(map[string]interface{})
		if m["id"] == id {
			s, _ := m["state"].(string)
			return s
		}
	}
	return ""
}

// runProtocolFlow 通用闭环：启动演示平台 → 建设备 → 启动 → 上线 → 报文交互 → 清理
func (e *e2eEnv) runProtocolFlow(t *testing.T, protocol, phone string, extra map[string]interface{}) {
	// 1. 通过 API 启动内置演示平台（默认端口占用时自动退化随机端口）
	// F3：设备配置了 SM4 密钥时，演示平台用同一预共享密钥启动（双向加密闭环）
	mockCfg := map[string]interface{}{}
	if k, ok := extra["encrypt_key"].(string); ok && k != "" {
		mockCfg["sm4_key"] = k
	}
	out := e.call(t, "POST", "/api/v1/mock/start", mockCfg)
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("启动演示平台失败: %v", out)
	}
	st := e.call(t, "GET", "/api/v1/mock/status", nil)
	port, _ := st["port"].(float64)
	if port <= 0 {
		t.Fatalf("演示平台端口无效: %v", st)
	}
	target := fmt.Sprintf("127.0.0.1:%d", int(port))

	// 2. 创建设备
	cfg := map[string]interface{}{
		"id":                 "e2e-" + protocol,
		"protocol":           protocol,
		"phone":              phone,
		"plate":              "京E12345",
		"target_addr":        target,
		"auth_code":          "e2e-auth-1234",
		"location_interval":  1,
		"heartbeat_interval": 1,
	}
	for k, v := range extra {
		cfg[k] = v
	}
	out = e.call(t, "POST", "/api/v1/devices", cfg)
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("创建设备失败: %v", out)
	}

	// 3. 启动设备（真实 TCP 连接到演示平台）
	out = e.call(t, "POST", "/api/v1/devices/e2e-"+protocol+"/start", nil)
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("启动设备失败: %v", out)
	}

	// 4. 断言上线
	waitFor(t, 15*time.Second, protocol+" 设备上线", func() bool {
		return e.deviceState(t, "e2e-"+protocol) == "online"
	})

	// 5. 断言报文交互（注册/登入 + 位置上报会持续产生）
	waitFor(t, 10*time.Second, protocol+" 报文交互", func() bool {
		stats := e.call(t, "GET", "/api/v1/stats", nil)
		msgs, _ := stats["total_messages"].(float64)
		return msgs > 0
	})

	// 6. 指标端点可用（T2）
	req, _ := http.NewRequest("GET", e.api.URL+"/api/v1/metrics", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("metrics 请求失败: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("读取 metrics 响应失败: %v", err)
	}
	if !bytes.Contains(body, []byte("jt_simulate_devices_online")) {
		t.Errorf("metrics 输出缺少 jt_simulate_devices_online: %s", body)
	}

	// 7. 清理：停止 + 删除 + 停演示平台
	e.call(t, "POST", "/api/v1/devices/e2e-"+protocol+"/stop", nil)
	waitFor(t, 10*time.Second, protocol+" 设备停止", func() bool {
		return e.deviceState(t, "e2e-"+protocol) == "offline"
	})
	e.call(t, "DELETE", "/api/v1/devices/e2e-"+protocol, nil)
	e.call(t, "POST", "/api/v1/mock/stop", nil)
}

// TestJT808ClosedLoop JT/T 808 全链路：注册→鉴权→心跳→位置上报→平台应答
func TestJT808ClosedLoop(t *testing.T) {
	newEnv(t).runProtocolFlow(t, "jt808", "013800002012", nil)
}

// TestJT808SM4ClosedLoop F3 国密扩展闭环：预共享 SM4 密钥，
// 注册/鉴权/心跳/位置上行加密，平台应答加密，终端解密——双向全链路
func TestJT808SM4ClosedLoop(t *testing.T) {
	newEnv(t).runProtocolFlow(t, "jt808", "013800002013", map[string]interface{}{
		"encrypt_key": "0123456789abcdeffedcba9876543210",
	})
}

// TestJT808SM4KeyRotation F3 扩展二期——密钥分发闭环：
// 旧密钥上线 → 平台下发 0x8900 新密钥 → 终端应用并以新密钥回
// 0x0001 + 0x0900 应答 → 平台以新密钥解密应答（key_dist_ok ≥ 1），
// 且后续心跳/位置持续以新密钥加密上报、平台正常解密。
func TestJT808SM4KeyRotation(t *testing.T) {
	env := newEnv(t)
	oldKey := "0123456789abcdeffedcba9876543210"
	newKey := "aabbccddeeff001122334455667788ff"
	phone := "013800002014"

	// 1. 启动演示平台（预共享旧密钥）
	out := env.call(t, "POST", "/api/v1/mock/start", map[string]interface{}{"sm4_key": oldKey})
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("启动演示平台失败: %v", out)
	}
	st := env.call(t, "GET", "/api/v1/mock/status", nil)
	port, _ := st["port"].(float64)

	// 2. 创建并启动设备（旧密钥加密）
	cfg := map[string]interface{}{
		"id":                 "e2e-keyrot",
		"protocol":           "jt808",
		"phone":              phone,
		"plate":              "京E12345",
		"target_addr":        fmt.Sprintf("127.0.0.1:%d", int(port)),
		"auth_code":          "e2e-auth-1234",
		"location_interval":  1,
		"heartbeat_interval": 1,
		"encrypt_key":        oldKey,
	}
	out = env.call(t, "POST", "/api/v1/devices", cfg)
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("创建设备失败: %v", out)
	}
	out = env.call(t, "POST", "/api/v1/devices/e2e-keyrot/start", nil)
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("启动设备失败: %v", out)
	}
	waitFor(t, 15*time.Second, "设备上线", func() bool {
		return env.deviceState(t, "e2e-keyrot") == "online"
	})

	// 3. 下发新密钥（0x8900 透传）
	out = env.call(t, "POST", "/api/v1/mock/rotate-key", map[string]interface{}{"sm4_key": newKey})
	if ok, _ := out["success"].(bool); !ok {
		t.Fatalf("密钥分发失败: %v", out)
	}
	if sent, _ := out["sent"].(float64); sent < 1 {
		t.Fatalf("密钥分发应覆盖在线终端: %v", out)
	}

	// 4. 终端应用新密钥后回 0x0900 应答（新密钥加密），平台以新密钥解密计数
	waitFor(t, 10*time.Second, "密钥分发成功应答", func() bool {
		st := env.call(t, "GET", "/api/v1/mock/status", nil)
		ok, _ := st["key_dist_ok"].(float64)
		return ok >= 1
	})
	st = env.call(t, "GET", "/api/v1/mock/status", nil)
	if fail, _ := st["key_dist_fail"].(float64); fail != 0 {
		t.Errorf("不应存在密钥分发失败应答: %v", st)
	}

	// 5. 轮换后报文持续交互（新密钥加密的位置上报被平台正常解密并应答）
	msgsBefore := env.call(t, "GET", "/api/v1/stats", nil)["total_messages"]
	if m, _ := msgsBefore.(float64); m <= 0 {
		t.Fatalf("轮换前应已有报文交互: %v", msgsBefore)
	}
	time.Sleep(2 * time.Second)
	msgsAfter := env.call(t, "GET", "/api/v1/stats", nil)["total_messages"]
	if a, b := msgsAfter.(float64), msgsBefore.(float64); a <= b {
		t.Errorf("轮换后报文应持续增长（新密钥链路畅通）: before=%v after=%v", b, a)
	}

	// 6. 清理
	env.call(t, "POST", "/api/v1/devices/e2e-keyrot/stop", nil)
	waitFor(t, 10*time.Second, "设备停止", func() bool {
		return env.deviceState(t, "e2e-keyrot") == "offline"
	})
	env.call(t, "DELETE", "/api/v1/devices/e2e-keyrot", nil)
	env.call(t, "POST", "/api/v1/mock/stop", nil)
}

// TestGBT32960ClosedLoop GB/T 32960 全链路：车辆登入→实时上报→登出
func TestGBT32960ClosedLoop(t *testing.T) {
	newEnv(t).runProtocolFlow(t, "gbt32960", "01380000e202", map[string]interface{}{
		"vin":   "LFV2A21J8E4E2E001",
		"iccid": "89860117e2010001",
	})
}

// TestMetricsEndpoint metrics 端点在无设备时也应可用（文本格式，非 JSON）
func TestMetricsEndpoint(t *testing.T) {
	env := newEnv(t)
	req, _ := http.NewRequest("GET", env.api.URL+"/api/v1/metrics", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("metrics 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取 metrics 响应失败: %v", err)
	}
	if !bytes.Contains(body, []byte("jt_simulate_devices_total")) {
		t.Errorf("metrics 缺少 jt_simulate_devices_total: %s", body)
	}
}

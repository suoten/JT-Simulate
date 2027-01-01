package jt808

import (
	"bytes"
	"testing"
)

// TestSM4KeyDistRoundTrip 0x8900 密钥分发体构造/解析往返
func TestSM4KeyDistRoundTrip(t *testing.T) {
	key := []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef,
		0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	body, err := BuildSM4KeyDistBody(key)
	if err != nil {
		t.Fatalf("构造密钥分发体失败: %v", err)
	}
	if len(body) != 18 {
		t.Fatalf("密钥分发体长度应为 18（1+1+16），实际 %d", len(body))
	}
	if body[0] != TransTypeSM4KeyDist {
		t.Fatalf("透传类型应为 0x01，实际 0x%02X", body[0])
	}
	if body[1] != 16 {
		t.Fatalf("密钥长度字段应为 16，实际 %d", body[1])
	}
	if !bytes.Equal(body[2:], key) {
		t.Fatalf("密钥体不匹配: got %x want %x", body[2:], key)
	}

	got, err := ParseSM4KeyDistBody(body)
	if err != nil {
		t.Fatalf("解析密钥分发体失败: %v", err)
	}
	if !bytes.Equal(got, key) {
		t.Fatalf("解析出的密钥不匹配: got %x want %x", got, key)
	}
}

// TestSM4KeyDistParseErrors 异常输入应报错
func TestSM4KeyDistParseErrors(t *testing.T) {
	if _, err := BuildSM4KeyDistBody(make([]byte, 15)); err == nil {
		t.Error("15 字节密钥应被拒绝")
	}
	if _, err := ParseSM4KeyDistBody([]byte{0x01}); err == nil {
		t.Error("过短消息体应报错")
	}
	if _, err := ParseSM4KeyDistBody([]byte{0x02, 16}); err == nil {
		t.Error("非 0x01 透传类型应报错")
	}
	if _, err := ParseSM4KeyDistBody([]byte{0x01, 32}); err == nil {
		t.Error("密钥长度非 16 应报错")
	}
	if _, err := ParseSM4KeyDistBody([]byte{0x01, 16, 0x00}); err == nil {
		t.Error("消息体不完整应报错")
	}
}

// TestSM4KeyResultRoundTrip 0x0900 密钥分发应答体构造/解析往返
func TestSM4KeyResultRoundTrip(t *testing.T) {
	okBody := BuildSM4KeyResultBody(true)
	if len(okBody) != 2 || okBody[0] != TransTypeSM4KeyDist || okBody[1] != KeyDistResultSuccess {
		t.Fatalf("成功应答体格式错误: %x", okBody)
	}
	success, err := ParseSM4KeyResultBody(okBody)
	if err != nil || !success {
		t.Fatalf("成功应答解析失败: success=%v err=%v", success, err)
	}

	failBody := BuildSM4KeyResultBody(false)
	if failBody[1] != KeyDistResultFail {
		t.Fatalf("失败应答体格式错误: %x", failBody)
	}
	success, err = ParseSM4KeyResultBody(failBody)
	if err != nil || success {
		t.Fatalf("失败应答解析失败: success=%v err=%v", success, err)
	}

	if _, err := ParseSM4KeyResultBody([]byte{0x01}); err == nil {
		t.Error("过短应答体应报错")
	}
	if _, err := ParseSM4KeyResultBody([]byte{0x01, 0xFF}); err == nil {
		t.Error("未知结果码应报错")
	}
}

// TestIsSM4KeyDistTrans 类型判断辅助
func TestIsSM4KeyDistTrans(t *testing.T) {
	if IsSM4KeyDistTrans(nil) {
		t.Error("空体应返回 false")
	}
	if IsSM4KeyDistTrans([]byte{0x02}) {
		t.Error("非 0x01 应返回 false")
	}
	if !IsSM4KeyDistTrans([]byte{0x01, 16}) {
		t.Error("0x01 应返回 true")
	}
}

package jt808

import (
	"fmt"
)

// SM4 密钥分发透传流程（F3 扩展二期，业界私有扩展约定）：
//
// 平台 → 终端 0x8900（数据下行透传）消息体：
//
//	偏移 0：透传消息类型（1B，0x01 = SM4 密钥下发）
//	偏移 1：密钥长度（1B，固定 16）
//	偏移 2：SM4 密钥（16B，明文传输——分发帧本身不加密，
//	        终端需先用旧密钥解出帧头才能接收，密钥体无法再加密）
//
// 终端 → 平台 0x0900（数据上行透传）消息体：
//
//	偏移 0：透传消息类型（1B，0x01 = SM4 密钥下发应答）
//	偏移 1：结果（1B，0x00 成功 / 0x01 失败）
//
// 终端成功应用新密钥后：先回 0x0001 终端通用应答（用新密钥加密），
// 再上行 0x0900 应答（用新密钥加密）。平台侧应先切换自身密钥
// 再下发 0x8900，保证能解密终端的新密钥应答。
const (
	// TransTypeSM4KeyDist 透传消息类型：SM4 密钥分发/应答
	TransTypeSM4KeyDist byte = 0x01

	// KeyDistResultSuccess 密钥分发结果：成功
	KeyDistResultSuccess byte = 0x00
	// KeyDistResultFail 密钥分发结果：失败
	KeyDistResultFail byte = 0x01
)

// BuildSM4KeyDistBody 构造 0x8900 密钥分发消息体
// （透传类型 0x01 + 密钥长度 1B + 密钥 16B）。
func BuildSM4KeyDistBody(key []byte) ([]byte, error) {
	if len(key) != sm4BlockSize {
		return nil, fmt.Errorf("SM4 密钥长度必须为 %d 字节，实际 %d", sm4BlockSize, len(key))
	}
	body := make([]byte, 0, 2+len(key))
	body = append(body, TransTypeSM4KeyDist, byte(len(key)))
	body = append(body, key...)
	return body, nil
}

// ParseSM4KeyDistBody 解析 0x8900 密钥分发消息体，返回 16 字节 SM4 密钥。
func ParseSM4KeyDistBody(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return nil, fmt.Errorf("密钥分发消息体过短: %d 字节", len(data))
	}
	if data[0] != TransTypeSM4KeyDist {
		return nil, fmt.Errorf("非 SM4 密钥分发透传类型: 0x%02X", data[0])
	}
	keyLen := int(data[1])
	if keyLen != sm4BlockSize {
		return nil, fmt.Errorf("密钥长度异常: %d 字节", keyLen)
	}
	if len(data) < 2+keyLen {
		return nil, fmt.Errorf("密钥分发消息体不完整: 需 %d 字节，实际 %d", 2+keyLen, len(data))
	}
	key := make([]byte, keyLen)
	copy(key, data[2:2+keyLen])
	return key, nil
}

// BuildSM4KeyResultBody 构造 0x0900 密钥分发应答消息体
// （透传类型 0x01 + 结果 1B）。
func BuildSM4KeyResultBody(success bool) []byte {
	result := KeyDistResultSuccess
	if !success {
		result = KeyDistResultFail
	}
	return []byte{TransTypeSM4KeyDist, result}
}

// ParseSM4KeyResultBody 解析 0x0900 密钥分发应答消息体，返回结果是否成功。
func ParseSM4KeyResultBody(data []byte) (bool, error) {
	if len(data) < 2 {
		return false, fmt.Errorf("密钥分发应答消息体过短: %d 字节", len(data))
	}
	if data[0] != TransTypeSM4KeyDist {
		return false, fmt.Errorf("非 SM4 密钥分发应答透传类型: 0x%02X", data[0])
	}
	switch data[1] {
	case KeyDistResultSuccess:
		return true, nil
	case KeyDistResultFail:
		return false, nil
	default:
		return false, fmt.Errorf("未知密钥分发结果: 0x%02X", data[1])
	}
}

// ParseSM4KeyDistHeader 快速判断透传消息体是否为 SM4 密钥分发类型
// （仅读第一个字节，供平台/终端路由分发处理）。
func IsSM4KeyDistTrans(data []byte) bool {
	return len(data) > 0 && data[0] == TransTypeSM4KeyDist
}

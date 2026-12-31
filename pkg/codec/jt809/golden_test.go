package jt809

// GOLDEN-06 · JT/T 809 CRC-16/CCITT-FALSE 官方校验值（ENG-06）
// 标准 CRC-16/CCITT-FALSE（init 0xFFFF, poly 0x1021, 无反射, 异或出 0）
// 对 ASCII "123456789" 的权威校验值为 0x29B1。
import "testing"

func TestGoldenCRC16CCITTFALSE(t *testing.T) {
	got := calcCRC16([]byte("123456789"))
	if got != 0x29B1 {
		t.Errorf("CRC-16/CCITT-FALSE(\"123456789\") = 0x%04X，期望 0x29B1（国标权威校验值）", got)
	}
	// 空串应为初值 0xFFFF
	if got := calcCRC16(nil); got != 0xFFFF {
		t.Errorf("CRC-16/CCITT-FALSE(\"\") = 0x%04X，期望初值 0xFFFF", got)
	}
}

// Package charset 提供各扩展协议（JT/T 905/1045/1253 等）共用的 GBK
// 字符编码与带符号坐标编解码工具（见深度审计报告 PROTO-12）
package charset

import (
	"encoding/binary"
	"fmt"
	"math"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// GBKEncode 将 UTF-8 字符串编码为 GBK 字节；无法映射的字符回退原字节
func GBKEncode(s string) []byte {
	b, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return []byte(s)
	}
	return b
}

// GBKDecode 将 GBK 字节解码为 UTF-8 字符串；失败时回退原字节
func GBKDecode(b []byte) string {
	s, err := simplifiedchinese.GBK.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

// PutCoordBE 按 int32（度*10^6，二进制补码）写入经纬度，
// 保留南纬/西经符号（此前 math.Abs 丢失正负号导致半球坐标反转）
func PutCoordBE(buf []byte, deg float64) {
	binary.BigEndian.PutUint32(buf, CoordToUint32(deg))
}

// CoordToUint32 经纬度（度）转 uint32 编码（度*10^6，补码保留符号）
func CoordToUint32(deg float64) uint32 {
	return uint32(int32(math.Round(deg * 1000000)))
}

// CoordFromBytes 从 4 字节解码经纬度（度*10^6，补码保留符号）
func CoordFromBytes(b []byte) float64 {
	return float64(int32(binary.BigEndian.Uint32(b))) / 1000000.0
}

// CheckedByteLen 校验变长字段长度不超过 1 字节上限（255），
// 防止静默回绕破坏后续解析偏移
func CheckedByteLen(name string, n int) (byte, error) {
	if n > 255 {
		return 0, &LengthOverflowError{Name: name, Length: n}
	}
	return byte(n), nil
}

// LengthOverflowError 变长字段超过 1 字节长度上限
type LengthOverflowError struct {
	Name   string
	Length int
}

func (e *LengthOverflowError) Error() string {
	return fmt.Sprintf("%s length %d exceeds 1-byte length field max 255", e.Name, e.Length)
}

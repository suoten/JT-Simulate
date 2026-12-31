package gbt32960

import (
	"encoding/binary"
	"fmt"
)

// GB/T 32960.3-2016 新能源汽车协议消息类型（命令标识）
const (
	MsgTypeVehicleLogin    byte = 0x01 // 车辆登入
	MsgTypeRealtimeInfo    byte = 0x02 // 实时信息上报
	MsgTypeVehicleLogout   byte = 0x03 // 车辆登出
	MsgTypePlatformLogin   byte = 0x04 // 平台登入
	MsgTypePlatformLogout  byte = 0x05 // 平台登出
	MsgTypeCheckResp       byte = 0x06 // 校验应答（平台对终端的应答）
	MsgTypeHeartbeat       byte = 0x07 // 心跳
)

// 应答标志
const (
	RespSuccess byte = 0x01
	RespError   byte = 0x02
)

const (
	// StartChar GB/T 32960.3-2016 起始符 "##"（2 字节 0x23 0x23）
	StartChar byte = 0x23
	// HeaderLen 报文头长度：起始符2 + 命令标识1 + 应答标志1 + VIN17 + 加密方式1 + 数据长度2
	HeaderLen int = 24
)

// Header 32960 报文头
type Header struct {
	StartChar  byte   // 起始符（0x23，实际报文中为两字节 0x23 0x23）
	CmdFlag    byte   // 命令标识
	RespFlag   byte   // 应答标志
	VIN        string // 车辆识别码 (17字节)
	EncryptType byte  // 加密方式
	BodyLen    uint16 // 数据长度
}

// Packet 32960 完整报文
type Packet struct {
	Header Header
	Body   []byte
	BCC    byte // 校验码
}

// appendTime32960 将 "YYMMDDHHmmss" 编码为 6 字节原始二进制
// （GB/T 32960 数据时间为非 BCD 的十进制字节，如 2026 年写作 0x1A=26，
// 此前误用 BCD 会把 2026 编成 0x26=2038 年，见 PROTO-08）
func appendTime32960(body []byte, t string) ([]byte, error) {
	if len(t) != 12 {
		return nil, fmt.Errorf("32960 time %q must be 12 digits YYMMDDHHmmss", t)
	}
	for i := 0; i < 6; i++ {
		high := t[i*2] - '0'
		low := t[i*2+1] - '0'
		if high > 9 || low > 9 {
			return nil, fmt.Errorf("32960 time %q contains non-digit characters", t)
		}
		body = append(body, high*10+low)
	}
	return body, nil
}

// Encode 编码报文（GB/T 32960.3-2016：起始符 0x23 0x23 两字节；
// BCC 为"命令标识"到"数据单元"末尾全部字节的异或，不含起始符和 BCC 自身）
// 长度超限时显式报错而不是 uint16 静默回绕（PROTO-14）
func Encode(h *Header, body []byte) ([]byte, error) {
	if len(body) > 0xFFFF {
		return nil, fmt.Errorf("32960 body length %d exceeds uint16 max 65535", len(body))
	}
	h.BodyLen = uint16(len(body))

	buf := make([]byte, 0, HeaderLen+len(body)+1)
	buf = append(buf, StartChar, StartChar)
	buf = append(buf, h.CmdFlag)
	buf = append(buf, h.RespFlag)
	vin := []byte(h.VIN)
	for len(vin) < 17 {
		vin = append(vin, 0)
	}
	buf = append(buf, vin[:17]...)
	buf = append(buf, h.EncryptType)

	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, h.BodyLen)
	buf = append(buf, lenBytes...)

	buf = append(buf, body...)

	// BCC校验：从命令标识到数据单元末尾（不含起始符与 BCC）
	var bcc byte
	for _, b := range buf[2:] {
		bcc ^= b
	}
	buf = append(buf, bcc)

	return buf, nil
}

// Decode 解码报文
func Decode(data []byte) (*Packet, error) {
	if len(data) < HeaderLen {
		return nil, fmt.Errorf("32960 packet too short: %d", len(data))
	}
	if data[0] != StartChar || data[1] != StartChar {
		return nil, fmt.Errorf("invalid start chars: 0x%02X 0x%02X (expected 23 23)", data[0], data[1])
	}

	pkt := &Packet{}
	pkt.Header.StartChar = data[0]
	pkt.Header.CmdFlag = data[2]
	pkt.Header.RespFlag = data[3]
	pkt.Header.VIN = trimNulls32960(string(data[4:21]))
	pkt.Header.EncryptType = data[21]
	pkt.Header.BodyLen = binary.BigEndian.Uint16(data[22:24])

	bodyEnd := HeaderLen + int(pkt.Header.BodyLen)
	if len(data) < bodyEnd+1 {
		return nil, fmt.Errorf("32960 packet body too short")
	}

	pkt.Body = make([]byte, pkt.Header.BodyLen)
	copy(pkt.Body, data[HeaderLen:bodyEnd])
	pkt.BCC = data[bodyEnd]

	// BCC校验：从命令标识到数据单元末尾（不含起始符与 BCC）
	var bcc byte
	for _, b := range data[2:bodyEnd] {
		bcc ^= b
	}
	if bcc != pkt.BCC {
		// 错误信息携带期望值与实际值，便于快速排障（PROTO-14）
		return nil, fmt.Errorf("32960 BCC checksum error: expected 0x%02X, got 0x%02X", bcc, pkt.BCC)
	}

	return pkt, nil
}

// trimNulls32960 去除 VIN 尾部填充的空字节与空格
func trimNulls32960(s string) string {
	end := len(s)
	for end > 0 && (s[end-1] == 0 || s[end-1] == ' ') {
		end--
	}
	return s[:end]
}

// VehicleLoginBody 车辆登入报文体
// GB/T 32960.3-2016 车辆登入数据单元：数据采集时间(6B) + 登入流水号(2B)
// + ICCID(20B) + 充电子系统数量(1B) + 各子系统[编码长度(1B)+编码]
// （国标登入帧不含软件版本字段，此前多塞入的 "V1.0.0" 已移除，见 PROTO-08）
type VehicleLoginBody struct {
	LoginTime string // YYMMDDHHmmss
	SeqNum    uint16
	ICCID     string // SIM卡ICCID (20字节)
	Subsystem byte   // 充电子系统数
	SystemLen byte
}

// EncodeVehicleLogin 编码车辆登入
func EncodeVehicleLogin(vin string, loginTime string, iccid string, seqNum uint16) ([]byte, error) {
	body := make([]byte, 0, 30)
	var err error
	if body, err = appendTime32960(body, loginTime); err != nil {
		return nil, err
	}
	seq := make([]byte, 2)
	binary.BigEndian.PutUint16(seq, seqNum)
	body = append(body, seq...)

	ic := []byte(iccid)
	for len(ic) < 20 {
		ic = append(ic, 0)
	}
	body = append(body, ic[:20]...)
	body = append(body, 1)    // 充电子系统数=1
	body = append(body, 1)    // 系统编码长度=1
	body = append(body, 0x01) // 系统编码

	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypeVehicleLogin,
		RespFlag:    0xFE, // 无应答
		VIN:         vin,
		EncryptType: 0x01, // 不加密
	}
	return Encode(h, body)
}

// RealtimeInfoBody 实时信息
// GB/T 32960.3-2016 实时信息上报数据单元：数据采集时间(6B) + 登入流水号(2B)
// + 各数据项按固定顺序直接拼接（国标无 itemCount/TLV 长度头，此前为自定义
// 扩展导致标准平台 100% 无法解析，见 PROTO-08）
type RealtimeInfoBody struct {
	CollectTime string
	SeqNum      uint16
	Items       []DataItem
}

type DataItem struct {
	Type   byte
	Value  []byte
}

// MsgTypeString 消息类型名称
func MsgTypeString(cmdFlag byte) string {
	return MsgTypeStringAll(cmdFlag)
}

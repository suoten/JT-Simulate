package codec_test

// Golden Vectors 国标对照测试（ENG-06）
//
// 背景：roundtrip 自编码自解码测试无法发现「Encode 与 Decode 同时犯同样的国标错误」，
// PROTO-01/02/08/10 等曾全部逃逸测试网。本文件收录来自标准原文/权威校验值的
// 字节级 Golden Vector，确保与国标 100% 对齐。

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/suoten/jt-simulate/pkg/codec/charset"
	"github.com/suoten/jt-simulate/pkg/codec/gbt32960"
	"github.com/suoten/jt-simulate/pkg/codec/jt808"
	"github.com/suoten/jt-simulate/pkg/types"
)

// GOLDEN-01 · JT/T 808-2019 消息体属性版本标识必须落在 Bit 14 (0x4000)，Bit 15 (0x8000) 保留为 0
func TestGolden808_2019_VersionBit(t *testing.T) {
	c := jt808.NewCodec()
	header := &types.MessageHeader{
		MsgID:       0x0002, // 心跳
		Phone:       "013800001234",
		SeqNum:      1,
		Version2019: true,
	}
	frame, err := c.Encode(header, &jt808.HeartbeatMessage{})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(frame) < 3 || frame[0] != 0x7E {
		t.Fatalf("frame must start with 0x7E, got % X", frame[:2])
	}
	// 帧布局：0x7E + MsgID(2) + 属性(2) + ...
	attr := uint16(frame[3])<<8 | uint16(frame[4])
	if attr&0x4000 == 0 {
		t.Errorf("2019 版消息体属性 Bit14(0x4000) 未置位: attr=0x%04X", attr)
	}
	if attr&0x8000 != 0 {
		t.Errorf("2019 版消息体属性 Bit15(0x8000) 保留位不得置位: attr=0x%04X", attr)
	}
}

// GOLDEN-02 · JT/T 808-2019 终端手机号必须为 10 字节 BCD（2013 版为 6 字节）
func TestGolden808_PhoneBCDLength(t *testing.T) {
	phone := "013800001234"
	bcd2019, err := jt808.StringToBCDStrict(phone, 10)
	if err != nil {
		t.Fatalf("StringToBCDStrict 10: %v", err)
	}
	if len(bcd2019) != 10 {
		t.Fatalf("2019 手机号 BCD 长度应为 10 字节，实际 %d", len(bcd2019))
	}
	// 期望字节：右对齐补零 00 00 01 38 00 00 12 34 → 实际 padding 策略见实现
	want, _ := hex.DecodeString("0000013800001234")
	got := bcd2019[len(bcd2019)-len(want):]
	if !bytes.Equal(got, want) {
		t.Errorf("手机号 BCD 尾 8 字节 = % X，期望 % X", got, want)
	}
	// 非法输入必须报错（PROTO-13：不得静默伪造）
	if _, err := jt808.StringToBCDStrict("abc123", 6); err == nil {
		t.Errorf("非数字手机号应报错，实际静默通过")
	}
}

// GOLDEN-03 · GB/T 32960 数据采集时间为 6 字节原始二进制（2026 年编码 0x1A 而非 BCD 0x26）
func TestGolden32960_BinaryTime(t *testing.T) {
	// 2026-01-02 15:04:05 → YYMMDDhhmmss = "260102150405"
	pkt, err := gbt32960.EncodeVehicleLogin("LSJA1234567890123", "260102150405", "12345678901234567890", 1)
	if err != nil {
		t.Fatalf("EncodeVehicleLogin: %v", err)
	}
	// 登入体起始 = 起始符(2)+命令(1)+应答(1)+VIN(17)+加密(1)+长度(2) = 24，登入时间紧跟其后
	const timeOff = 24
	want, _ := hex.DecodeString("1A01020F0405")
	got := pkt[timeOff : timeOff+6]
	if !bytes.Equal(got, want) {
		t.Errorf("32960 登入时间 6 字节 = % X，期望二进制 1A 01 02 0F 04 05（BCD 会错编为 26）", got)
	}
}

// GOLDEN-04 · GBK 编码：「京」= 0xBE 0xA9（JT/T 905/1045/1253 车牌要求 GBK）
func TestGoldenGBK(t *testing.T) {
	got := charset.GBKEncode("京")
	if want := []byte{0xBE, 0xA9}; !bytes.Equal(got, want) {
		t.Errorf("GBK(\"京\") = % X，期望 BE A9", got)
	}
	if s := charset.GBKDecode([]byte{0xBE, 0xA9}); s != "京" {
		t.Errorf("GBKDecode(BE A9) = %q，期望 京", s)
	}
}

// GOLDEN-05 · JT/T 808-2019 0x0100 注册：制造商 11B / 型号 30B / 终端ID 30B（前段 76 字节）
func TestGolden808_2019_RegisterLens(t *testing.T) {
	c := jt808.NewCodec()
	reg := &jt808.RegisterMessage{
		ProvinceID:    11,
		CityID:        100,
		Manufacturer:  "SUOTE",
		TerminalModel: "JT-100",
		TerminalID:    "1234567",
		Version:       jt808.Version808_2019, // 注册报文按 2019 版编码
	}
	body, err := c.EncodeBody(reg)
	if err != nil {
		t.Fatalf("EncodeBody: %v", err)
	}
	// 2019 前段：省域2 + 市域2 + 制造商11 + 型号30 + 终端ID30 = 75 字节
	if len(body) < 75 {
		t.Fatalf("2019 注册体长度应 ≥75，实际 %d", len(body))
	}
	if want := append([]byte("SUOTE"), bytes.Repeat([]byte{0}, 6)...); !bytes.Equal(body[4:15], want) {
		t.Errorf("制造商应为 11 字节右补零，实际 % X", body[4:15])
	}
	if want := append([]byte("JT-100"), bytes.Repeat([]byte{0}, 24)...); !bytes.Equal(body[15:45], want) {
		t.Errorf("终端型号应为 30 字节右补零，实际 % X", body[15:45])
	}
}

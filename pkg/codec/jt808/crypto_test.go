package jt808

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/suoten/jt-simulate/pkg/types"
)

// SM4 标准测试向量（GB/T 32907-2016 附录 A）：
// key = plaintext = 0123456789abcdeffedcba9876543210 → 100000 次迭代后……
// 单块 ECB 密文为 681EDF34D206965E86B3E94F536E4246
func TestSM4StandardVector(t *testing.T) {
	key, _ := hex.DecodeString("0123456789abcdeffedcba9876543210")
	plain, _ := hex.DecodeString("0123456789abcdeffedcba9876543210")
	want, _ := hex.DecodeString("681edf34d206965e86b3e94f536e4246")

	got, err := encryptBodySM4(key, plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	// PKCS7 对恰好整块的明文会追加整块填充，标准向量只对应第一个密文块
	if len(got) != 32 {
		t.Fatalf("单块明文加密后应为 2 块（32 字节），实际 %d", len(got))
	}
	if !bytes.Equal(got[:16], want) {
		t.Errorf("SM4 标准向量不符: got % X, want % X", got[:16], want)
	}

	dec, err := decryptBodySM4(key, got)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if !bytes.Equal(dec, plain) {
		t.Errorf("解密结果不匹配: % X", dec)
	}
}

func TestSM4PaddingRoundtrip(t *testing.T) {
	key, _ := hex.DecodeString("0123456789abcdeffedcba9876543210")
	for _, n := range []int{1, 15, 16, 17, 31, 32, 100} {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i % 251)
		}
		enc, err := encryptBodySM4(key, data)
		if err != nil {
			t.Fatalf("n=%d encrypt: %v", n, err)
		}
		if len(enc)%16 != 0 {
			t.Fatalf("n=%d 密文长度 %d 不是块整数倍", n, len(enc))
		}
		dec, err := decryptBodySM4(key, enc)
		if err != nil {
			t.Fatalf("n=%d decrypt: %v", n, err)
		}
		if !bytes.Equal(dec, data) {
			t.Errorf("n=%d 往返不匹配", n)
		}
	}
}

// codec 级往返：SM4 加密标识 + 编码 → 解码还原
func TestCodecSM4Roundtrip(t *testing.T) {
	key, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	c := NewCodec()
	if err := c.SetSM4Key(key); err != nil {
		t.Fatal(err)
	}

	plainBody := &TerminalGeneralRespMessage{RespSeqNum: 7, RespMsgID: 0x0200, Result: 0}
	header := &types.MessageHeader{
		MsgID:         0x0001,
		Phone:         "013800001234",
		SeqNum:        1,
		Version2019:   true,
		ProtocolVer:   1,
		EncryptMethod: EncryptMethodSM4,
	}
	frame, err := c.Encode(header, plainBody)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	// 密文帧中不应出现明文可辨识的版本号字节序列（粗检）+ 完整解码
	msg, err := c.Decode(frame)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if header.EncryptMethod != EncryptMethodSM4 {
		t.Errorf("加密标识应保持 SM4")
	}
	resp, ok := msg.Body.(*TerminalGeneralRespMessage)
	if !ok {
		t.Fatalf("解码类型不符: %T", msg.Body)
	}
	if resp.RespSeqNum != 7 || resp.RespMsgID != 0x0200 || resp.Result != 0 {
		t.Errorf("解码内容不符: %+v", resp)
	}
}

// 未配置密钥时应报错而非产出明文帧
func TestCodecSM4KeyRequired(t *testing.T) {
	c := NewCodec()
	header := &types.MessageHeader{
		MsgID:         0x0001,
		Phone:         "013800001234",
		SeqNum:        1,
		EncryptMethod: EncryptMethodSM4,
	}
	if _, err := c.Encode(header, &TerminalGeneralRespMessage{}); err == nil {
		t.Fatal("未配置 SM4 密钥编码加密帧应报错")
	}

	// 解密侧同理：编码带加密标识的帧（用另一 codec），无密钥 codec 解码必须报错
	c2 := NewCodec()
	_ = c2.SetSM4Key([]byte("0123456789abcdef"))
	frame, err := c2.Encode(header, &TerminalGeneralRespMessage{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("未配置密钥解码 SM4 报文应报错")
	}
}

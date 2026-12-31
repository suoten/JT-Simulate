package jt808

import (
	"crypto/cipher"
	"encoding/hex"
	"fmt"

	"github.com/tjfoc/gmsm/sm4"

	"github.com/suoten/jt-simulate/pkg/types"
)

// JT/T 808 国密扩展（F3，ROADMAP P1）
//
// 背景：现行 JT/T 808-2019 对消息体属性 bit12~bit10（加密标识）只定义了
// bit10=1 即 RSA，其余取值为保留位；并不存在「JT/T 808.2-2019」标准，
// 官方也未定义 SM4 加密方式与工作模式。业内国密网关（部分地方/企业扩展规范）
// 的通行做法是沿用 808-2011 时代的三位加密约定：
//
//	000 不加密 / 001 RSA / 010 AES / 011 SM4
//
// 本实现按该业界约定提供 SM4-ECB（PKCS7 填充）的消息体加密扩展：
//   - 终端侧：DeviceConfig.EncryptKey（hex，16 字节）配置后，
//     所有上行消息体以 SM4 加密，消息体属性加密标识置 0b011；
//   - 平台侧（mockserver）：配置 SM4 密钥后自动识别加密标识并解密；
//   - 密钥分发机制（透传 0x8900/0x0900 下发加密密钥等）不在本最小闭环范围，
//     目前使用预共享密钥。
const (
	// EncryptMethodNone 消息体不加密（bits12~10 = 000）
	EncryptMethodNone uint8 = 0x00
	// EncryptMethodRSA RSA 加密（标准定义，bit10=1）
	EncryptMethodRSA uint8 = 0x01
	// EncryptMethodAES AES 加密（808-2011 时代约定，2019 版保留位）
	EncryptMethodAES uint8 = 0x02
	// EncryptMethodSM4 SM4 加密（业界通行约定：bits12~10 = 0b011）
	EncryptMethodSM4 uint8 = 0x03
)

const sm4BlockSize = 16

// getSM4Key 读取当前配置的 SM4 密钥（nil = 未配置）
func (c *JT808Codec) getSM4Key() []byte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.sm4Key == nil {
		return nil
	}
	k := make([]byte, len(c.sm4Key))
	copy(k, c.sm4Key)
	return k
}

// DecryptIfNeeded 按消息头加密标识解密消息体（Decode 与外部解析工具共用）：
// 加密标识为 SM4(0b011) 时必须已配置密钥；未加密时原样返回。
func (c *JT808Codec) DecryptIfNeeded(header *types.MessageHeader, body []byte) ([]byte, error) {
	if header.EncryptMethod != EncryptMethodSM4 {
		return body, nil
	}
	key := c.getSM4Key()
	if key == nil {
		return nil, fmt.Errorf("收到 SM4 加密报文(0x%04X)但未配置 SM4 密钥（SetSM4Key）", header.MsgID)
	}
	plain, err := decryptBodySM4(key, body)
	if err != nil {
		return nil, fmt.Errorf("sm4 decrypt: %w", err)
	}
	return plain, nil
}

// SetSM4Key 设置 SM4 加密密钥（16 字节）。设置后 Encode/Decode 自动处理
// 加密标识为 0b011 的消息体；key 为 nil 时清除密钥（收到加密报文将报错）。
func (c *JT808Codec) SetSM4Key(key []byte) error {
	if key == nil {
		c.mu.Lock()
		c.sm4Key = nil
		c.mu.Unlock()
		return nil
	}
	if len(key) != sm4BlockSize {
		return fmt.Errorf("SM4 密钥长度必须为 %d 字节，实际 %d", sm4BlockSize, len(key))
	}
	k := make([]byte, sm4BlockSize)
	copy(k, key)
	c.mu.Lock()
	c.sm4Key = k
	c.mu.Unlock()
	return nil
}

// SetSM4KeyHex 以 hex 字符串设置 SM4 密钥（32 个 hex 字符 = 16 字节）
func (c *JT808Codec) SetSM4KeyHex(keyHex string) error {
	if keyHex == "" {
		return c.SetSM4Key(nil)
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return fmt.Errorf("SM4 密钥 hex 解码失败: %w", err)
	}
	return c.SetSM4Key(key)
}

// encryptBodySM4 SM4-ECB 加密消息体（PKCS7 填充；空消息体原样返回）
func encryptBodySM4(key, body []byte) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}
	block, err := sm4.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sm4 cipher: %w", err)
	}
	padded := pkcs7Pad(body, sm4BlockSize)
	out := make([]byte, len(padded))
	ecb := &ecbEncrypter{block: block}
	ecb.CryptBlocks(out, padded)
	return out, nil
}

// decryptBodySM4 SM4-ECB 解密消息体（去 PKCS7 填充）
func decryptBodySM4(key, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	if len(data)%sm4BlockSize != 0 {
		return nil, fmt.Errorf("SM4 密文长度 %d 不是 %d 的整数倍", len(data), sm4BlockSize)
	}
	block, err := sm4.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sm4 cipher: %w", err)
	}
	out := make([]byte, len(data))
	ecb := &ecbDecrypter{block: block}
	ecb.CryptBlocks(out, data)
	unpadded, err := pkcs7Unpad(out, sm4BlockSize)
	if err != nil {
		return nil, fmt.Errorf("sm4 unpad: %w", err)
	}
	return unpadded, nil
}

// pkcs7Pad PKCS7 填充（恰好整块时追加整块填充，与协议惯例一致）
func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - len(data)%blockSize
	pad := make([]byte, padLen)
	for i := range pad {
		pad[i] = byte(padLen)
	}
	return append(data, pad...)
}

// pkcs7Unpad 去 PKCS7 填充（校验填充合法性）
func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, fmt.Errorf("数据长度非法: %d", len(data))
	}
	padLen := int(data[len(data)-1])
	if padLen <= 0 || padLen > blockSize {
		return nil, fmt.Errorf("填充值非法: %d", padLen)
	}
	for _, b := range data[len(data)-padLen:] {
		if int(b) != padLen {
			return nil, fmt.Errorf("填充内容非法")
		}
	}
	return data[:len(data)-padLen], nil
}

// ecbEncrypter / ecbDecrypter：Go 标准库不提供 ECB 模式，这里自行封装。
// 仅用于本扩展的消息体加密（整块独立加解密）。

type ecbEncrypter struct{ block cipher.Block }

func (e *ecbEncrypter) BlockSize() int { return e.block.BlockSize() }
func (e *ecbEncrypter) CryptBlocks(dst, src []byte) {
	if len(src)%e.block.BlockSize() != 0 {
		return // 调用方保证整块
	}
	for i := 0; i < len(src); i += e.block.BlockSize() {
		e.block.Encrypt(dst[i:i+e.block.BlockSize()], src[i:i+e.block.BlockSize()])
	}
}

type ecbDecrypter struct{ block cipher.Block }

func (e *ecbDecrypter) BlockSize() int { return e.block.BlockSize() }
func (e *ecbDecrypter) CryptBlocks(dst, src []byte) {
	if len(src)%e.block.BlockSize() != 0 {
		return
	}
	for i := 0; i < len(src); i += e.block.BlockSize() {
		e.block.Decrypt(dst[i:i+e.block.BlockSize()], src[i:i+e.block.BlockSize()])
	}
}

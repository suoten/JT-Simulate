// Package mockserver 内置轻量「本地演示接收端」（EASE-01）：
// 一个 TCP 端口同时服务 JT/T 808（0x7E 帧）与 GB/T 32960（0x23 0x23 帧），
// 自动应答注册/鉴权/心跳/位置与登入/登出/实时上报，
// 让新用户无需外部平台即可 30 秒跑通「模拟车 → 发位置 → 看报文」闭环。
package mockserver

import (
	"encoding/hex"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/metrics"
	gbt32960codec "github.com/suoten/jt-simulate/pkg/codec/gbt32960"
	"github.com/suoten/jt-simulate/pkg/codec/jt808"
	"github.com/suoten/jt-simulate/pkg/types"
)

const (
	defaultPort     = 7611
	maxFrameLen     = 4096
	connReadTimeout = 5 * time.Minute
)

// Server 内置演示平台
type Server struct {
	mu       sync.Mutex
	listener net.Listener
	port     int
	running  bool

	wg    sync.WaitGroup
	conns map[net.Conn]struct{}

	// phones 连接 → 终端手机号（首次收到可解析的 808 帧时记录），
	// 供平台主动下发（如 0x8900 密钥分发）构造正确的消息头
	phones map[net.Conn]string

	snMu sync.Mutex
	sn   uint16 // 平台下行流水号
	statConn atomic.Int64

	// sm4KeyHex F3 国密扩展：配置后自动解密 SM4 加密的上行消息体，
	// 并以 SM4 加密下行应答（预共享密钥）
	sm4KeyHex string

	// keyDistOK / keyDistFail 密钥分发（0x8900→0x0900）应答计数
	keyDistOK   atomic.Int64
	keyDistFail atomic.Int64
}

// SetSM4KeyHex 配置 SM4 密钥（hex 32 字符 = 16 字节；空串清除）。
// 须在 Start 前调用；运行中调用对后续帧生效。
func (s *Server) SetSM4KeyHex(keyHex string) {
	s.mu.Lock()
	s.sm4KeyHex = keyHex
	s.mu.Unlock()
}

// getSM4KeyHex 读取当前密钥配置
func (s *Server) getSM4KeyHex() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sm4KeyHex
}

// New 创建演示平台
func New() *Server {
	return &Server{conns: make(map[net.Conn]struct{}), phones: make(map[net.Conn]string)}
}

// Start 启动监听（port<=0 时使用默认端口 7611）。幂等：已运行直接返回。
func (s *Server) Start(port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	if port <= 0 {
		port = defaultPort
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		// 默认端口被占用时退化为随机端口，保证「一键体验」总能成功
		if port == defaultPort {
			ln, err = net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return fmt.Errorf("演示平台监听失败: %w", err)
			}
		} else {
			return fmt.Errorf("演示平台监听失败: %w", err)
		}
	}
	s.listener = ln
	s.port = ln.Addr().(*net.TCPAddr).Port
	s.running = true
	s.conns = make(map[net.Conn]struct{})
	s.phones = make(map[net.Conn]string)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns[conn] = struct{}{}
			s.mu.Unlock()
			s.statConn.Add(1)
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				metrics.MockConns.Add(1)
				s.serveConn(conn)
				metrics.MockConns.Add(-1)
				s.statConn.Add(-1)
			s.mu.Lock()
			delete(s.conns, conn)
			delete(s.phones, conn)
			s.mu.Unlock()
			}()
		}
	}()

	logger.Info("内置演示平台已启动", "addr", ln.Addr().String())
	return nil
}

// Stop 停止演示平台并断开所有连接
func (s *Server) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	ln := s.listener
	s.listener = nil
	port := s.port
	for conn := range s.conns {
		conn.Close()
	}
	s.conns = make(map[net.Conn]struct{})
	s.phones = make(map[net.Conn]string)
	s.mu.Unlock()

	if ln != nil {
		ln.Close()
	}
	s.wg.Wait()
	logger.Info("内置演示平台已停止", "port", port)
}

// Status 返回运行状态与端口
func (s *Server) Status() (running bool, port int, conns int64) {
	s.mu.Lock()
	running = s.running
	port = s.port
	s.mu.Unlock()
	return running, port, s.statConn.Load()
}

// Port 返回监听端口（未启动返回 0）
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

// nextSN 平台下行流水号
func (s *Server) nextSN() uint16 {
	s.snMu.Lock()
	defer s.snMu.Unlock()
	s.sn++
	return s.sn
}

// serveConn 单连接处理：按首字节自动识别 JT/T 808 或 GB/T 32960
func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(connReadTimeout))

	var accum []byte
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			accum = append(accum, buf[:n]...)
			if len(accum) > 256*1024 {
				accum = accum[:0] // 防御：脏数据流防内存膨胀
			}
			accum = s.processBuffer(conn, accum)
		}
		if err != nil {
			return
		}
	}
}

// processBuffer 从累计缓冲中提取并处理完整帧，返回剩余残留
func (s *Server) processBuffer(conn net.Conn, accum []byte) []byte {
	for {
		if len(accum) == 0 {
			return accum
		}
		switch accum[0] {
		case 0x7E: // JT/T 808 帧
			end := -1
			for i := 1; i < len(accum); i++ {
				if accum[i] == 0x7E {
					end = i
					break
				}
			}
			if end < 0 {
				return accum // 等待帧尾
			}
			frame := accum[:end+1]
			accum = accum[end+1:]
			if len(frame) >= 3 {
				s.handleJT808(conn, frame)
			}
		case 0x23: // GB/T 32960 帧
			// '##' + cmd + ack + vin17 + enc1 + len2 + body + bcc = 25 + bodyLen
			if len(accum) < 25 {
				return accum
			}
			bodyLen := int(accum[23])<<8 | int(accum[24])
			total := 25 + bodyLen // 不含尾部 '\r'
			if len(accum) < total+1 {
				return accum
			}
			frame := accum[:total+1] // 含 0x0D 尾
			accum = accum[total+1:]
			s.handleGBT32960(conn, frame)
		default:
			// 脏字节：丢弃直到出现已知起始符
			accum = accum[1:]
		}
	}
}

// handleJT808 处理 JT/T 808 上行帧并自动应答
func (s *Server) handleJT808(conn net.Conn, frame []byte) {
	codec := jt808.NewCodec()
	sm4Key := s.getSM4KeyHex()
	if sm4Key != "" {
		// F3：配置了 SM4 密钥则可解密加密上行报文，并以加密应答
		_ = codec.SetSM4KeyHex(sm4Key)
	}
	// 去除首尾 0x7E 后反转义
	inner := frame[1 : len(frame)-1]
	unescaped, err := jt808.Unescape(inner)
	if err != nil {
		logger.Debug("演示平台反转义失败", "error", err)
		return
	}
	header, hdrLen, err := codec.ParseHeader(unescaped)
	if err != nil {
		logger.Debug("演示平台解析帧失败", "error", err)
		return
	}
	// 记录连接对应的终端手机号（0x8900 密钥分发等平台主动下发需要）
	s.mu.Lock()
	s.phones[conn] = header.Phone
	s.mu.Unlock()

	var resp types.MessageBody
	respMsgID := uint16(0)
	switch header.MsgID {
	case jt808.MsgIDRegister: // 0x0100 注册 → 0x8100 注册应答（成功 + 鉴权码）
		reg := &jt808.RegisterRespMessage{
			RespSeqNum: header.SeqNum,
			Result:     0,
			AuthCode:   "demo-auth-1234",
		}
		resp = reg
		respMsgID = jt808.MsgIDRegisterResp
	case jt808.MsgIDTransparentUpload: // 0x0900 数据上行透传 → 0x8001 + 密钥分发应答识别
		resp = &jt808.PlatformGeneralRespMessage{
			RespSeqNum: header.SeqNum,
			RespMsgID:  header.MsgID,
			Result:     0,
		}
		respMsgID = jt808.MsgIDPlatformGeneralResp
		// 消息体按头中 BodyLen 截断（反转义后的数据仍含尾部 1 字节校验码）
		bodyData := unescaped[hdrLen:]
		if header.BodyLen > 0 && header.BodyLen <= len(bodyData) {
			bodyData = bodyData[:header.BodyLen]
		}
		s.onTransparentUpload(header, bodyData)
	case jt808.MsgIDHeartbeat, jt808.MsgIDLocation,
		jt808.MsgIDAuth, jt808.MsgIDLocationBatch:
		resp = &jt808.PlatformGeneralRespMessage{
			RespSeqNum: header.SeqNum,
			RespMsgID:  header.MsgID,
			Result:     0,
		}
		respMsgID = jt808.MsgIDPlatformGeneralResp // 0x8001
	default:
		// 未知/无需应答的消息（0x0001 终端通用应答等）：不回复
		if header.MsgID == jt808.MsgIDTerminalGeneralResp {
			return
		}
		resp = &jt808.PlatformGeneralRespMessage{
			RespSeqNum: header.SeqNum,
			RespMsgID:  header.MsgID,
			Result:     0,
		}
		respMsgID = jt808.MsgIDPlatformGeneralResp
	}

	respHeader := &types.MessageHeader{
		MsgID:       respMsgID,
		Phone:       header.Phone,
		SeqNum:      s.nextSN(),
		Version2019: header.Version2019,
	}
	// F3：上行报文加密时，应答同步加密（预共享密钥）
	if header.EncryptMethod == jt808.EncryptMethodSM4 && sm4Key != "" {
		respHeader.EncryptMethod = jt808.EncryptMethodSM4
	}
	data, err := codec.Encode(respHeader, resp)
	if err != nil {
		logger.Debug("演示平台编码应答失败", "error", err)
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, _ = conn.Write(data)
}

// onTransparentUpload 识别 0x0900 透传体中的 SM4 密钥分发应答
// （透传类型 0x01 + 结果 1B）。body 可能为密文（终端以新密钥加密应答），
// 先按消息头加密标识解密。
func (s *Server) onTransparentUpload(header *types.MessageHeader, body []byte) {
	if len(body) == 0 {
		return
	}
	plain, err := s.decryptBody(header, body)
	if err != nil {
		logger.Debug("演示平台透传体解密失败", "phone", header.Phone, "error", err)
		return
	}
	if !jt808.IsSM4KeyDistTrans(plain) {
		return
	}
	success, perr := jt808.ParseSM4KeyResultBody(plain)
	if perr != nil {
		logger.Debug("演示平台密钥分发应答解析失败", "phone", header.Phone, "error", perr)
		return
	}
	if success {
		s.keyDistOK.Add(1)
		logger.Info("终端已应用新 SM4 密钥", "phone", header.Phone)
	} else {
		s.keyDistFail.Add(1)
		logger.Warn("终端应用新 SM4 密钥失败", "phone", header.Phone)
	}
}

// decryptBody 按消息头加密标识解密消息体（使用平台当前密钥）
func (s *Server) decryptBody(header *types.MessageHeader, body []byte) ([]byte, error) {
	if header.EncryptMethod != jt808.EncryptMethodSM4 {
		return body, nil
	}
	keyHex := s.getSM4KeyHex()
	if keyHex == "" {
		return nil, fmt.Errorf("收到 SM4 加密报文(0x%04X)但演示平台未配置 SM4 密钥", header.MsgID)
	}
	codec := jt808.NewCodec()
	if err := codec.SetSM4KeyHex(keyHex); err != nil {
		return nil, err
	}
	return codec.DecryptIfNeeded(header, body)
}

// DistributeSM4Key 密钥分发（F3 扩展二期）：向当前所有已识别手机号的
// JT/T 808 连接下发 0x8900 透传体（0x01 + 密钥长度 + 新密钥），下发后把
// 平台自身密钥切换为新密钥——终端收到即应用新密钥，其后的上行（0x0001
// 通用应答、0x0900 密钥分发应答、心跳/位置等）全部以新密钥加密，平台即可
// 正常解密。切换前后在途的个别旧密钥报文会解密失败（Debug 日志），属预期。
// 分发帧本身不加密（终端以旧密钥解帧头，密钥体无法再加密）。
// 返回成功投递的连接数。
func (s *Server) DistributeSM4Key(newKeyHex string) (int, error) {
	if len(newKeyHex) != 32 {
		return 0, fmt.Errorf("新 SM4 密钥须为 32 个 hex 字符（16 字节）")
	}
	key, err := hex.DecodeString(newKeyHex)
	if err != nil {
		return 0, fmt.Errorf("新 SM4 密钥 hex 解码失败: %w", err)
	}
	body, err := jt808.BuildSM4KeyDistBody(key)
	if err != nil {
		return 0, err
	}

	// 快照连接与其手机号，避免持锁做网络写
	s.mu.Lock()
	type target struct {
		conn  net.Conn
		phone string
	}
	targets := make([]target, 0, len(s.phones))
	for c, p := range s.phones {
		targets = append(targets, target{conn: c, phone: p})
	}
	s.mu.Unlock()

	sent := 0
	for _, t := range targets {
		codec := jt808.NewCodec() // 分发帧不加密，无需密钥
		hdr := &types.MessageHeader{
			MsgID:       jt808.MsgIDDownTransparent,
			Phone:       t.phone,
			SeqNum:      s.nextSN(),
			Version2019: true,
		}
		data, err := codec.Encode(hdr, &jt808.RawMessage{ID: jt808.MsgIDDownTransparent, Data: body})
		if err != nil {
			logger.Debug("密钥分发帧编码失败", "phone", t.phone, "error", err)
			continue
		}
		_ = t.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if _, err := t.conn.Write(data); err != nil {
			logger.Debug("密钥分发帧发送失败", "phone", t.phone, "error", err)
			continue
		}
		sent++
	}

	// 终端应用新密钥后的上行全部用新密钥加密——平台随即切换自身密钥
	s.SetSM4KeyHex(newKeyHex)

	logger.Info("SM4 密钥分发完成", "targets", len(targets), "sent", sent)
	return sent, nil
}

// KeyDistResults 返回密钥分发应答统计（成功数，失败数）
func (s *Server) KeyDistResults() (ok int64, fail int64) {
	return s.keyDistOK.Load(), s.keyDistFail.Load()
}

// handleGBT32960 处理 GB/T 32960 上行帧并自动应答（平台应答 = 同命令字 + 成功标志）
func (s *Server) handleGBT32960(conn net.Conn, frame []byte) {
	pkt, err := gbt32960codec.Decode(frame)
	if err != nil {
		logger.Debug("演示平台解析 32960 帧失败", "error", err)
		return
	}
	// 应答体：应答标志(0xFE 成功) + 时间(6B) + 流水号(2B)
	now := time.Now()
	seq := uint16(0)
	if len(pkt.Body) >= 2 {
		// 登入/登出/实时上报体均以 2 字节流水号结尾
		seq = uint16(pkt.Body[len(pkt.Body)-2])<<8 | uint16(pkt.Body[len(pkt.Body)-1])
	}
	var body []byte
	body = append(body, 0xFE) // 成功
	body = append(body, byte(now.Year()%100), byte(int(now.Month())), byte(now.Day()), byte(now.Hour()), byte(now.Minute()), byte(now.Second()))
	body = append(body, byte(seq>>8), byte(seq))

	resp, err := gbt32960codec.Encode(&gbt32960codec.Header{
		StartChar:   0x23,
		CmdFlag:     pkt.Header.CmdFlag,
		RespFlag:    0xFE,
		VIN:         pkt.Header.VIN,
		EncryptType: 0,
	}, body)
	if err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, _ = conn.Write(resp)
}

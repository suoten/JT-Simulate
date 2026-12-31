// Package jt809 JT/T 809 下级平台仿真器（独立协议栈，不再复用 JT808 报文，见 ARCH-01）
package jt809

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"
	"github.com/suoten/jt-simulate/pkg/codec/jt809"
)

// Simulator JT/T 809 下级平台接入仿真器：
// 主链路登录(0x1001) → 连接保持(0x1005) → 车辆定位信息上报(0x1205)
type Simulator struct {
	*base.Simulator
	codec *jt809.JT809Codec

	mu         sync.Mutex
	msgSN      uint32 // 消息流水号（809 为 4 字节，按标准递增）
	connected  bool
	accessCode uint32 // 下级平台接入码（取自手机号段）
}

// New 创建 JT809 仿真器
func New(cfg *base.DeviceConfig) *Simulator {
	s := &Simulator{
		Simulator:  base.NewSimulator(cfg),
		codec:      jt809.NewCodec(),
		accessCode: 1001,
	}
	// 解析手机号前缀作为接入码（纯数字部分，最多 9 位）
	phone := cfg.Phone
	num := ""
	for _, ch := range phone {
		if ch >= '0' && ch <= '9' {
			num += string(ch)
		}
	}
	if num != "" {
		if len(num) > 9 {
			num = num[:9]
		}
		var code uint64
		for _, ch := range num {
			code = code*10 + uint64(ch-'0')
		}
		if code > 0 {
			s.accessCode = uint32(code)
		}
	}
	s.SetOnRawRecv(s.handlePlatformMessage)
	s.SetFrameSplitter(splitFrames809)
	return s
}

// splitFrames809 按 0x5B...0x5D 提取完整帧
func splitFrames809(buf []byte) ([][]byte, int) {
	var frames [][]byte
	start := -1
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0x5B {
			continue
		}
		start = i
		// 寻找配对的 0x5D（转义字节不会出现裸 0x5D，但残缺帧需等待）
		for j := i + 1; j < len(buf); j++ {
			if buf[j] == 0x5D {
				frameLen := j - start + 1
				if frameLen > 2 && frameLen <= 1<<20 {
					frame := make([]byte, frameLen)
					copy(frame, buf[start:j+1])
					frames = append(frames, frame)
				}
				i = j
				start = -1
				break
			}
		}
		if start != -1 {
			break // 帧未完成，等待更多数据
		}
	}
	if start != -1 {
		return frames, len(buf) - start
	}
	return frames, 0
}

// nextMsgSN 生成递增流水号
func (s *Simulator) nextMsgSN() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgSN++
	return s.msgSN
}

// SendMsg 按协议编码并发送（头 + 体 + CRC + 转义 + 首尾标记）
func (s *Simulator) SendMsg(msgID uint16, body []byte) error {
	h := &jt809.Header{
		MsgSN:           s.nextMsgSN(),
		MsgID:           msgID,
		MsgGNSSCENTERID: s.accessCode,
		VersionFlag:     1, // 2019 版（UTC 秒级时间戳）
	}
	data, err := s.codec.Encode(h, body)
	if err != nil {
		return fmt.Errorf("809 encode msg 0x%04X: %w", msgID, err)
	}
	return s.Send(data)
}

// Online 上线：主链路登录 → 心跳（0x1005）→ 定位上报（0x1205）
func (s *Simulator) Online(ctx context.Context) error {
	if !s.Simulator.TrySetState(base.StateOffline, base.StateConnecting) {
		return fmt.Errorf("device %s is already running", s.Config().Phone)
	}
	if err := s.online(ctx); err != nil {
		s.Simulator.Disconnect()
		return err
	}
	return nil
}

func (s *Simulator) online(ctx context.Context) error {
	if err := s.Connect(ctx); err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	// 主链路登录请求（UP_CONNECT_REQ 0x1001）
	body, err := (&jt809.ConnectReqMessage{
		UserName:     s.accessCode,
		Password:     "123456",
		DownLinkIP:   "127.0.0.1",
		DownLinkPort: 28181,
	}).Marshal()
	if err != nil {
		return err
	}
	h := &jt809.Header{
		MsgSN:           s.nextMsgSN(),
		MsgID:           jt809.MsgIDUpConnectReq,
		MsgGNSSCENTERID: s.accessCode,
		VersionFlag:     1,
	}
	data, err := s.codec.Encode(h, body)
	if err != nil {
		return err
	}
	if err := s.Send(data); err != nil {
		return fmt.Errorf("send connect req: %w", err)
	}

	connCtx := s.Context()
	s.StartHeartbeat(connCtx, s.sendLinktest)
	s.StartLocationReport(connCtx, s.sendLocation)
	s.StartReconnectLoop(func(ctx context.Context) error {
		s.StartHeartbeat(ctx, s.sendLinktest)
		s.StartLocationReport(ctx, s.sendLocation)
		return nil
	})
	return nil
}

// Offline 下线（发送主链路断开请求后断开）
func (s *Simulator) Offline() {
	if s.State() == base.StateOnline {
		_ = s.SendMsg(jt809.MsgIDUpDisconnectReq, nil)
	}
	s.Disconnect()
}

// sendLinktest 主链路连接保持请求（0x1005）
func (s *Simulator) sendLinktest() error {
	return s.SendMsg(jt809.MsgIDUpLinktestReq, nil)
}

// sendLocation 车辆定位信息自动上报（0x1205，含加密标志位段）
func (s *Simulator) sendLocation() error {
	s.MoveAlongRoute()

	loc := &jt809.LocationMessage{
		VehicleColor: s.Config().PlateColor,
		VehiclePlate: s.Config().Plate,
		Lat:          s.CurLat(),
		Lon:          s.CurLon(),
		Speed:        uint16(s.CurSpeed() * 10),
		Direction:    s.CurDir(),
		Time:         time.Now().Format("060102150405"),
	}
	body, err := loc.Marshal()
	if err != nil {
		return err
	}
	// 车辆定位信息消息体前有加密标志位段（1 字节，0=不加密）
	full := append([]byte{0x00}, body...)
	return s.SendMsg(jt809.MsgIDLocationMsg, full)
}

// SendAlarm 通过 0x1300 上报报警
func (s *Simulator) SendAlarm(alarmFlag uint16) error {
	logger.Warn("JT809报警", "phone", s.Config().Phone, "alarm", fmt.Sprintf("0x%04X", alarmFlag))
	alarm := &jt809.AlarmMessage{
		VehicleColor: s.Config().PlateColor,
		VehiclePlate: s.Config().Plate,
		AlarmSource:  1, // 终端报警
		AlarmType:    alarmFlag,
		AlarmTime:    time.Now().Format("060102150405"),
		Lat:          s.CurLat(),
		Lon:          s.CurLon(),
		Speed:        uint16(s.CurSpeed() * 10),
		Direction:    s.CurDir(),
	}
	body, err := alarm.Marshal()
	if err != nil {
		return err
	}
	full := append([]byte{0x00}, body...)
	return s.SendMsg(jt809.MsgIDAlarmMsg, full)
}

// handlePlatformMessage 处理上级平台下发消息
func (s *Simulator) handlePlatformMessage(data []byte) {
	var frames [][]byte
	if len(data) > 1 && data[0] == 0x5B && data[len(data)-1] == 0x5D {
		frames = [][]byte{data}
	} else {
		frames, _ = splitFrames809(data)
	}

	for _, frame := range frames {
		h, _, err := s.codec.Decode(frame)
		if err != nil {
			logger.Debug("809 无法解析帧", "phone", s.Config().Phone, "error", err)
			continue
		}
		logger.Debug("809 收到平台消息", "phone", s.Config().Phone, "msg_id", fmt.Sprintf("0x%04X", h.MsgID))
		switch h.MsgID {
		case jt809.MsgIDUpLinktestRsp, jt809.MsgIDDnLinktestReq:
			// 从链路连接保持请求 → 回复应答
			_ = s.SendMsg(jt809.MsgIDDnLinktestRsp, nil)
		case jt809.MsgIDUpConnectRsp:
			// 连接应答：result=0 成功
			s.mu.Lock()
			s.connected = true
			s.mu.Unlock()
		}
	}
}

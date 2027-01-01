package jt808

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"
	"github.com/suoten/jt-simulate/pkg/codec/jt808"
	"github.com/suoten/jt-simulate/pkg/types"
)

// Simulator JT808终端仿真器
type Simulator struct {
	*base.Simulator
	codec *jt808.JT808Codec

	// 注册应答同步
	regRespCh chan *jt808.RegisterRespMessage

	// playbackActive 轨迹回放接管标记：置位期间抑制默认周期位置上报，
	// 0x0200 由轨迹回放引擎按其自身间隔发送（心跳不受影响）。
	// 挂在 Simulator 结构体上而非连接上，断线重连后依然生效。
	playbackActive atomic.Bool

	// encrypted F3 国密扩展：EncryptKey 配置成功后置位，消息体启用 SM4 加密
	encrypted bool
}

// SetPlaybackMode 开启/关闭轨迹回放接管模式
func (s *Simulator) SetPlaybackMode(on bool) {
	s.playbackActive.Store(on)
}

// New 创建JT808仿真器
func New(cfg *base.DeviceConfig) *Simulator {
	s := &Simulator{
		Simulator: base.NewSimulator(cfg),
		codec:     jt808.NewCodec(),
		regRespCh: make(chan *jt808.RegisterRespMessage, 1),
	}
	// 设置原始数据接收处理器——自动应答平台下发消息
	s.SetOnRawRecv(s.handlePlatformMessage)
	// 设置帧分割器：接收循环用它做 TCP 粘包/半包重组，只把完整帧交给 handlePlatformMessage
	s.SetFrameSplitter(splitFrames808)

	// F3 国密扩展：配置了 SM4 密钥则启用上行消息体加密（hex 32 字符 = 16 字节）
	if cfg.EncryptKey != "" {
		if err := s.codec.SetSM4KeyHex(cfg.EncryptKey); err != nil {
			logger.Warn("SM4 密钥配置失败，本次会话不加密", "phone", cfg.Phone, "error", err)
		} else {
			s.encrypted = true
		}
	}
	return s
}

// encodeSecured 按加密配置编码消息：启用 SM4 时对上行消息设置加密标识（F3）。
// 下行消息（应答平台）也一并加密——密钥为预共享，平台侧可解。
func (s *Simulator) encodeSecured(header *types.MessageHeader, body types.MessageBody) ([]byte, error) {
	if s.encrypted && header.EncryptMethod == jt808.EncryptMethodNone {
		header.EncryptMethod = jt808.EncryptMethodSM4
	}
	return s.codec.Encode(header, body)
}

// splitFrames808 按 0x7E 分隔符从累计缓冲中提取完整帧（含首尾分隔符），
// 返回需要保留的残缺尾部长度（跨 TCP 分片的帧等待后续数据补齐）。
func splitFrames808(buf []byte) ([][]byte, int) {
	var frames [][]byte
	start := -1
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0x7E {
			continue
		}
		if start == -1 {
			start = i
			continue
		}
		frameLen := i - start + 1
		if frameLen > 2 && frameLen <= jt808.MaxFrameSize {
			frame := make([]byte, frameLen)
			copy(frame, buf[start:i+1])
			frames = append(frames, frame)
		}
		start = i
	}
	if start == -1 {
		// 无分隔符的脏数据，全部丢弃
		return frames, 0
	}
	return frames, len(buf) - start
}

// drainRegResp 排空残留的注册应答，避免上次会话超时未消费的应答
// 在重启后被立即读到（陈旧鉴权码）
func (s *Simulator) drainRegResp() {
	for {
		select {
		case <-s.regRespCh:
			continue
		default:
		}
		return
	}
}

// Online 上线（注册→等待应答→鉴权→心跳→位置上报），带自动重连。
// 原子迁移 Offline→Connecting 防止并发双启动；任何失败都会彻底清理连接与 goroutine。
func (s *Simulator) Online(ctx context.Context) error {
	if !s.Simulator.TrySetState(base.StateOffline, base.StateConnecting) {
		return fmt.Errorf("device %s is already running", s.Config().Phone)
	}
	if err := s.online(ctx); err != nil {
		// 失败路径彻底清理，避免残留连接/goroutine 而状态却显示在线
		s.Simulator.Disconnect()
		return err
	}
	return nil
}

func (s *Simulator) online(ctx context.Context) error {
	if err := s.Connect(ctx); err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	s.drainRegResp()
	if err := s.sendRegister(); err != nil {
		return fmt.Errorf("register: %w", err)
	}

	// 等待注册应答（事件驱动，最多等 5 秒）
	select {
	case resp := <-s.regRespCh:
		if resp.Result != 0 {
			return fmt.Errorf("register rejected by platform: result=%d", resp.Result)
		}
		if resp.AuthCode != "" {
			s.SetAuthCode(resp.AuthCode)
		}
	case <-time.After(5 * time.Second):
		// 超时后仍尝试鉴权（有些平台不回复注册应答直接通过）
		logger.Warn("等待注册应答超时，继续尝试鉴权", "phone", s.Config().Phone)
	case <-s.Context().Done():
		return fmt.Errorf("disconnected while waiting register response: %w", s.Context().Err())
	}

	// 发送鉴权
	if err := s.sendAuth(); err != nil {
		return fmt.Errorf("auth: %w", err)
	}

	// 启动心跳（挂在当前连接的 ctx 上：断线即停，重连后由重连回调重启）
	connCtx := s.Context()
	s.StartHeartbeat(connCtx, s.sendHeartbeat)

	// 启动定时位置上报
	s.StartLocationReport(connCtx, s.sendLocation)

	// 启动自动重连
	s.StartReconnectLoop(func(ctx context.Context) error {
		// 重连后重新注册+鉴权（ctx 为新连接的 ctx）
		s.drainRegResp()
		if err := s.sendRegister(); err != nil {
			return err
		}
		// 等待注册应答
		select {
		case resp := <-s.regRespCh:
			if resp.Result != 0 {
				return fmt.Errorf("register rejected by platform: result=%d", resp.Result)
			}
			if resp.AuthCode != "" {
				s.SetAuthCode(resp.AuthCode)
			}
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
		if err := s.sendAuth(); err != nil {
			return err
		}
		// 重启心跳和位置上报
		s.StartHeartbeat(ctx, s.sendHeartbeat)
		s.StartLocationReport(ctx, s.sendLocation)
		return nil
	})

	return nil
}

// Offline 下线
func (s *Simulator) Offline() {
	s.Disconnect()
}

// handlePlatformMessage 处理平台下发的消息并自动应答。
// 入参 data 已由接收循环的帧分割器（splitFrames808）保证是完整帧；
// 广播包装层仍可能传入未经重组的数据块，这里做兼容切分。
func (s *Simulator) handlePlatformMessage(data []byte) {
	var frames [][]byte
	if len(data) > 1 && data[0] == 0x7E && data[len(data)-1] == 0x7E {
		frames = [][]byte{data}
	} else {
		frames = jt808.SplitByDelimiter(data)
	}

	for _, frame := range frames {
		msg, err := s.codec.Decode(frame)
		if err != nil {
			logger.Debug("无法解析帧", "phone", s.Config().Phone, "error", err, "frame_len", len(frame))
			continue // 忽略无法解析的帧
		}
		logger.Debug("收到平台消息", "phone", s.Config().Phone, "msg_id", fmt.Sprintf("0x%04X", msg.Header.MsgID))
		s.autoRespond(msg)
	}
}

// autoRespond 根据平台消息自动应答
func (s *Simulator) autoRespond(msg *types.Message) {
	cfg := s.Config()
	respHeader := &types.MessageHeader{
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	switch msg.Header.MsgID {
	case 0x8001: // 平台通用应答——不需要回复
		return

	case 0x8100: // 终端注册应答——通知等待方
		if regResp, ok := msg.Body.(*jt808.RegisterRespMessage); ok {
			if regResp.Result == 0 && regResp.AuthCode != "" {
				logger.Info("注册成功", "phone", cfg.Phone, "auth_code", regResp.AuthCode)
			}
			// 非阻塞发送到 channel（Online 可能在等待）
			select {
			case s.regRespCh <- regResp:
			default:
			}
		}
		return

	case jt808.MsgIDDownTransparent: // 0x8900 数据下行透传——SM4 密钥分发处理
		s.handleKeyDistribution(msg)
		return

	case jt808.MsgIDLocationQuery: // 0x8201 查询位置——回复当前位置
		respHeader.MsgID = jt808.MsgIDLocation
		now := time.Now()
		body := &jt808.LocationMessage{
			// 默认置位 ACC 开(Bit0) + 已定位(Bit1)，平台不再判定为"未定位/熄火"（PROTO-05）
			StatusFlag: defaultStatusFlag,
			Latitude:   s.CurLat(),
			Longitude:  s.CurLon(),
			Altitude:   defaultAltitude,
			Speed:      uint16(s.CurSpeed() * 10),
			Direction:  s.CurDir(),
			Time:       now.Format("060102150405"),
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDCommand: // 0x8103 设置参数——按国标回复 0x0001 终端通用应答（PROTO-07）
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDParamQuery: // 0x8104 查询参数——回复参数查询应答
		respHeader.MsgID = jt808.MsgIDParamResp
		body := &jt808.ParamRespMessage{
			Params: []jt808.ParamItem{},
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDTerminalCtrl: // 0x8105 终端控制——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDTextSend: // 0x8300 文本下发——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDVehicleControl: // 0x8500 车辆控制——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDPhotoCommand: // 0x8801 摄像头拍摄——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	case jt808.MsgIDTempLocationTrack: // 0x8202 临时位置跟踪——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)

	default:
		// 其他平台下发消息——回复通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		body := &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		}
		s.sendResp(respHeader, body)
	}
}

// handleKeyDistribution 处理 0x8900 SM4 密钥分发（F3 扩展二期）：
// 透传类型 0x01（透传类型 + 密钥长度 + 16 字节密钥）→ 应用新密钥（未配置
// 加密的设备由此启用加密）→ 回 0x0001 终端通用应答 + 0x0900 密钥分发应答，
// 两者均以新密钥加密（encodeSecured 自动置加密标识）。
// 分发帧本身不加密；解析失败则回通用应答 result=1，不改密钥。
func (s *Simulator) handleKeyDistribution(msg *types.Message) {
	cfg := s.Config()
	raw, ok := msg.Body.(*jt808.RawMessage)
	respHeader := &types.MessageHeader{
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}
	if !ok || !jt808.IsSM4KeyDistTrans(raw.Data) {
		// 非密钥分发透传（其他自定义透传数据）——按通用约定回通用应答
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		s.sendResp(respHeader, &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     0,
		})
		return
	}

	newKey, err := jt808.ParseSM4KeyDistBody(raw.Data)
	if err != nil {
		logger.Warn("SM4 密钥分发解析失败，密钥不变", "phone", cfg.Phone, "error", err)
		respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
		s.sendResp(respHeader, &jt808.TerminalGeneralRespMessage{
			RespSeqNum: msg.Header.SeqNum,
			RespMsgID:  msg.Header.MsgID,
			Result:     1,
		})
		return
	}

	// 应用新密钥（codec 内部有锁保护；encodeSecured 读 encrypted 标志）
	if err := s.codec.SetSM4Key(newKey); err != nil {
		logger.Error("SM4 新密钥设置失败", "phone", cfg.Phone, "error", err)
		return
	}
	s.encrypted = true
	logger.Info("已应用平台下发的新 SM4 密钥", "phone", cfg.Phone)

	// 0x0001 终端通用应答（新密钥加密）
	respHeader.MsgID = jt808.MsgIDTerminalGeneralResp
	s.sendResp(respHeader, &jt808.TerminalGeneralRespMessage{
		RespSeqNum: msg.Header.SeqNum,
		RespMsgID:  msg.Header.MsgID,
		Result:     0,
	})

	// 0x0900 密钥分发应答（新密钥加密）：透传类型 0x01 + 结果 0x00 成功
	keyRespHeader := &types.MessageHeader{
		MsgID:       jt808.MsgIDTransparentUpload,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}
	s.sendResp(keyRespHeader, &jt808.RawMessage{
		ID:   jt808.MsgIDTransparentUpload,
		Data: jt808.BuildSM4KeyResultBody(true),
	})
}

// sendResp 发送应答消息
func (s *Simulator) sendResp(header *types.MessageHeader, body types.MessageBody) {
	data, err := s.encodeSecured(header, body)
	if err != nil {
		logger.Error("编码应答失败", "phone", s.Config().Phone, "error", err)
		return
	}
	if err := s.Send(data); err != nil {
		logger.Error("发送应答失败", "phone", s.Config().Phone, "error", err)
	}
}

// sendRegister 发送注册消息
func (s *Simulator) sendRegister() error {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDRegister,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	body := &jt808.RegisterMessage{
		ProvinceID:    uint16(cfg.ProvinceID),
		CityID:        uint16(cfg.CityID),
		Manufacturer:  cfg.Manufacturer,
		TerminalModel: cfg.TerminalModel,
		TerminalID:    cfg.TerminalID,
		PlateColor:    cfg.PlateColor,
		PlateNumber:   cfg.Plate,
		VIN:           cfg.VIN, // 无牌车（PlateColor=0）时写入 17 字节 VIN（PROTO-03）
	}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// sendAuth 发送鉴权消息
func (s *Simulator) sendAuth() error {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDAuth,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	// 使用运行时鉴权码（注册应答中获取的），回退到配置中的
	authCode := cfg.AuthCode
	rtCode := s.getAuthCode()
	if rtCode != "" {
		authCode = rtCode
	}

	body := &jt808.AuthMessage{
		AuthCode: authCode,
		IMEI:     cfg.IMEI,
	}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// getAuthCode 获取运行时鉴权码
func (s *Simulator) getAuthCode() string {
	return s.Simulator.GetAuthCode()
}

// sendHeartbeat 发送心跳
func (s *Simulator) sendHeartbeat() error {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDHeartbeat,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	body := &jt808.HeartbeatMessage{}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// sendLocation 发送位置上报（沿路线移动）
func (s *Simulator) sendLocation() error {
	// 轨迹回放接管期间跳过默认上报，避免与回放引擎的双流竞争
	if s.playbackActive.Load() {
		return nil
	}

	cfg := s.Config()
	// 沿路线移动
	s.MoveAlongRoute()

	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDLocation,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	now := time.Now()

	body := &jt808.LocationMessage{
		StatusFlag: defaultStatusFlag, // ACC 开 + 已定位（PROTO-05）
		Latitude:   s.CurLat(),
		Longitude:  s.CurLon(),
		Altitude:   defaultAltitude,
		Speed:      uint16(s.CurSpeed() * 10), // 单位0.1km/h
		Direction:  s.CurDir(),
		Time:       now.Format("060102150405"),
	}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// SendLocation 发送自定义位置
func (s *Simulator) SendLocation(lat, lon float64, speed, direction uint16) error {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDLocation,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	now := time.Now()
	body := &jt808.LocationMessage{
		StatusFlag: defaultStatusFlag,
		Latitude:   lat,
		Longitude:  lon,
		Altitude:   defaultAltitude,
		Speed:      speed,
		Direction:  direction,
		Time:       now.Format("060102150405"),
	}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// JT/T 808 表18 标准报警位（PROTO-04）
const (
	AlarmEmergency uint32 = 1 << 0 // Bit0 紧急报警
	AlarmOverspeed uint32 = 1 << 1 // Bit1 超速报警
	AlarmFatigue   uint32 = 1 << 2 // Bit2 疲劳驾驶
)

// 默认 0x0200 状态标志：Bit0 ACC 开 + Bit1 已定位（PROTO-05）
const DefaultStatusFlag uint32 = 0x00000003

// 默认海拔（米）：北京坐标配 5000 米明显失真，改为常见市区海拔
const DefaultAltitude uint16 = 50

// 内部引用导出常量（保持既有调用点兼容）
const (
	defaultStatusFlag = DefaultStatusFlag
	defaultAltitude   = DefaultAltitude
)

// SendAlarm 发送报警（通过0x0200位置上报的AlarmFlag传递报警信息，uint32 支持高16位报警）
func (s *Simulator) SendAlarm(alarmFlag uint32) error {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       jt808.MsgIDLocation,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}

	now := time.Now()
	body := &jt808.LocationMessage{
		AlarmFlag:  alarmFlag,
		StatusFlag: defaultStatusFlag,
		Latitude:   s.CurLat(),
		Longitude:  s.CurLon(),
		Altitude:   defaultAltitude,
		Speed:      uint16(s.CurSpeed() * 10),
		Direction:  s.CurDir(),
		Time:       now.Format("060102150405"),
	}

	data, err := s.encodeSecured(header, body)
	if err != nil {
		return err
	}

	return s.Send(data)
}

// EncodeMessage 编码消息
func (s *Simulator) EncodeMessage(msgID uint16, body types.MessageBody) ([]byte, error) {
	cfg := s.Config()
	header := &types.MessageHeader{
		MsgID:       msgID,
		Phone:       cfg.Phone,
		SeqNum:      s.NextSeqNum(),
		Version2019: true,
		ProtocolVer: 1,
	}
	return s.encodeSecured(header, body)
}

// Codec 获取编解码器
func (s *Simulator) Codec() *jt808.JT808Codec {
	return s.codec
}

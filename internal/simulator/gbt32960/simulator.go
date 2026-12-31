package gbt32960

import (
	"context"
	"fmt"
	"time"

	"github.com/suoten/jt-simulate/internal/logger"
	"github.com/suoten/jt-simulate/internal/simulator/base"
	gbt32960 "github.com/suoten/jt-simulate/pkg/codec/gbt32960"
)

// defaultVIN 默认 17 位车辆识别码（避免用手机号冒充 VIN，见 PROTO-09）
const defaultVIN = "LSGAB52A7DF123456"

// defaultICCID 默认 20 位 ICCID
const defaultICCID = "12345678901234567890"

// Simulator GB/T 32960 仿真器（新能源汽车）
type Simulator struct {
	*base.Simulator
}

// New 创建 GBT32960 仿真器
func New(cfg *base.DeviceConfig) *Simulator {
	s := &Simulator{
		Simulator: base.NewSimulator(cfg),
	}
	// GBT32960 不需要处理平台下发消息（协议是单向上报）
	return s
}

// vin 返回设备 VIN（优先独立配置，其次默认 VIN，不再用手机号冒充）
func (s *Simulator) vin() string {
	if v := s.Config().VIN; v != "" {
		return v
	}
	return defaultVIN
}

// Online 上线（车辆登入→心跳→实时数据上报），带自动重连。
// 原子迁移 Offline→Connecting 防止并发双启动；任何失败都会彻底清理连接与 goroutine。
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

	if err := s.sendLogin(); err != nil {
		return fmt.Errorf("vehicle login: %w", err)
	}

	// 启动心跳（挂在当前连接的 ctx 上：断线即停，重连后由重连回调重启）
	connCtx := s.Context()
	s.StartHeartbeat(connCtx, s.sendHeartbeat)

	// 启动定时实时数据上报
	s.StartLocationReport(connCtx, s.sendRealtimeInfo)

	// 启动自动重连（回调收到的 ctx 为新连接的 ctx）
	s.StartReconnectLoop(func(ctx context.Context) error {
		if err := s.sendLogin(); err != nil {
			return err
		}
		s.StartHeartbeat(ctx, s.sendHeartbeat)
		s.StartLocationReport(ctx, s.sendRealtimeInfo)
		return nil
	})

	return nil
}

// Offline 下线
func (s *Simulator) Offline() {
	// 发送登出
	s.sendLogout()
	s.Disconnect()
}

// sendLogin 发送车辆登入（流水号按标准递增，不再硬编码为 1）
func (s *Simulator) sendLogin() error {
	now := time.Now().Format("060102150405")
	data, err := gbt32960.EncodeVehicleLogin(s.vin(), now, s.iccid(), s.NextSeqNum())
	if err != nil {
		return err
	}
	return s.Send(data)
}

// iccid 返回设备 ICCID
func (s *Simulator) iccid() string {
	if v := s.Config().ICCID; v != "" {
		return v
	}
	return defaultICCID
}

// sendLogout 发送车辆登出
func (s *Simulator) sendLogout() {
	now := time.Now().Format("060102150405")
	data, err := gbt32960.EncodeVehicleLogout(s.vin(), now, s.NextSeqNum())
	if err != nil {
		logger.Warn("GBT32960编码登出失败", "error", err)
		return
	}
	s.Send(data)
}

// sendHeartbeat 发送心跳
func (s *Simulator) sendHeartbeat() error {
	data, err := gbt32960.EncodeHeartbeat(s.vin())
	if err != nil {
		return err
	}
	return s.Send(data)
}

// sendRealtimeInfo 发送实时数据上报（数据项按国标固定顺序：整车→位置）
func (s *Simulator) sendRealtimeInfo() error {
	// 沿路线移动
	s.MoveAlongRoute()

	now := time.Now().Format("060102150405")

	// 整车电气参数按行车放电工况设置（见 PROTO-09）：
	// 总电压 420.0V（国标因子 0.1V）；总电流 10500 ≈ 50.0A 放电（偏移量 -1000A）
	vehData := &gbt32960.VehicleData{
		Status:       0x01,                      // 行驶
		ChargeStatus: 0x03,                      // 未充电（行车放电，与行驶状态自洽）
		Mode:         0x01,                      // 纯电
		Speed:        uint16(s.CurSpeed() * 10), // 单位 0.1km/h
		TotalMileage: 100000,
		Voltage:      4200,  // 420.0V
		Current:      10500, // 50.0A 放电
		SOC:          80,
		DCDCStatus:   0x01,
		Shift:        0x02,
		Resistance:   500,
		AccelPedal:   20,
		BrakePedal:   0,
	}
	// 位置数据（国标 9 字节：定位状态 + 经度 + 纬度）
	posData := &gbt32960.PositionData{
		LocStatus: 0x00, // 有效定位、北纬、东经
		Lat:       int32(s.CurLat() * 1000000),
		Lon:       int32(s.CurLon() * 1000000),
	}
	items := []gbt32960.RealtimeDataItem{
		{Type: gbt32960.DataItemVehicle, Data: gbt32960.EncodeVehicleData(vehData)},
		{Type: gbt32960.DataItemPosition, Data: gbt32960.EncodePositionData(posData)},
	}
	// 报文序号按标准递增（每条实时信息上报加 1）
	data, err := gbt32960.EncodeRealtimeInfo(s.vin(), now, s.NextSeqNum(), items)
	if err != nil {
		return err
	}
	return s.Send(data)
}

// SendAlarm 发送故障报警：构造报警数据项并单独上报一帧实时信息
func (s *Simulator) SendAlarm(alarmFlag uint16) error {
	logger.Warn("GBT32960报警", "vin", s.vin(), "alarm", fmt.Sprintf("0x%04X", alarmFlag))
	now := time.Now().Format("060102150405")
	alarmData := &gbt32960.AlarmData{
		MaxAlarmLevel: 0x02,
		AlarmFlag:     uint32(alarmFlag),
		SubsysCount:   0,
	}
	items := []gbt32960.RealtimeDataItem{
		{Type: gbt32960.DataItemAlarm, Data: gbt32960.EncodeAlarmData(alarmData)},
	}
	data, err := gbt32960.EncodeRealtimeInfo(s.vin(), now, s.NextSeqNum(), items)
	if err != nil {
		return err
	}
	return s.Send(data)
}

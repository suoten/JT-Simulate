package gbt32960

import (
	"encoding/binary"
	"fmt"
)

// ==================== GB/T 32960.3-2016 完整消息类型 ====================

// MsgInfo32960 32960消息信息
type MsgInfo32960 struct {
	CmdFlag byte
	Name    string
}

// AllMessages32960 32960协议全部消息列表
var AllMessages32960 = []MsgInfo32960{
	{0x01, "车辆登入"},
	{0x02, "实时信息上报"},
	{0x03, "车辆登出"},
	{0x04, "平台登入"},
	{0x05, "平台登出"},
	{0x06, "校验应答"},
	{0x07, "心跳"},
}

// ==================== 实时信息数据项类型 ====================

const (
	DataItemVehicle      byte = 0x01 // 整车数据
	DataItemMotor        byte = 0x02 // 驱动电机数据
	DataItemFuelCell     byte = 0x03 // 燃料电池数据
	DataItemEngine       byte = 0x04 // 发动机数据
	DataItemPosition     byte = 0x05 // 位置数据
	DataItemExtreme      byte = 0x06 // 极值数据
	DataItemAlarm        byte = 0x07 // 报警数据
	DataItemBattery      byte = 0x08 // BMS电池数据
	DataItemHVSystem     byte = 0x09 // 高压系统数据
	DataItemBMSInfo      byte = 0x0A // BMS版本信息
	DataItemIBattery     byte = 0x0B // 蓄电池数据
	DataItemThermal      byte = 0x0C // 热管理数据
)

// VehicleData 整车数据
// GB/T 32960.3-2016 整车数据共 20 字节：车辆状态1 + 充电状态1 + 运行模式1
// + 车速2 + 累计里程4 + 总电压2 + 总电流2 + SOC1 + DC-DC状态1 + 档位1
// + 绝缘电阻2 + 加速踏板状态1 + 制动踏板状态1（此前缺少踏板字段仅 18B，见 PROTO-08）
type VehicleData struct {
	Status       byte   // 车辆状态
	ChargeStatus byte   // 充电状态
	Mode         byte   // 模式
	Speed        uint16 // 车速(0.1km/h)
	TotalMileage uint32 // 累计里程(0.1km)
	Voltage      uint16 // 总电压(0.1V)
	Current      uint16 // 总电流(0.1A，偏移量-1000A)
	SOC          byte   // SOC(%)
	DCDCStatus   byte   // DC-DC状态
	Shift        byte   // 档位
	Resistance   uint16 // 绝缘电阻(kΩ)
	AccelPedal   byte   // 加速踏板行程(%)
	BrakePedal   byte   // 制动踏板行程(%)
}

// EncodeVehicleData 编码整车数据（20 字节）
func EncodeVehicleData(d *VehicleData) []byte {
	buf := make([]byte, 0, 20)
	buf = append(buf, d.Status)
	buf = append(buf, d.ChargeStatus)
	buf = append(buf, d.Mode)
	spBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(spBytes, d.Speed)
	buf = append(buf, spBytes...)
	miBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(miBytes, d.TotalMileage)
	buf = append(buf, miBytes...)
	vBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(vBytes, d.Voltage)
	buf = append(buf, vBytes...)
	cBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(cBytes, d.Current)
	buf = append(buf, cBytes...)
	buf = append(buf, d.SOC)
	buf = append(buf, d.DCDCStatus)
	buf = append(buf, d.Shift)
	rBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(rBytes, d.Resistance)
	buf = append(buf, rBytes...)
	buf = append(buf, d.AccelPedal)
	buf = append(buf, d.BrakePedal)
	return buf
}

// PositionData 位置数据
// GB/T 32960.3-2016 位置数据共 9 字节：定位状态(1) + 经度(4) + 纬度(4)。
// 此前多出的海拔/方向/速度 6 字节不属于国标 0x05 数据项，会导致后续
// 数据项解析偏移全部错位，编码时已移除（见 PROTO-08）
type PositionData struct {
	LocStatus byte   // 定位状态：bit0=0 有效定位/1 无效定位；bit1=0 北纬/1 南纬；bit2=0 东经/1 西经
	Lon       int32  // 经度(度*10^6，西经取绝对值并置 bit2)
	Lat       int32  // 纬度(度*10^6，南纬取绝对值并置 bit1)
	// 以下字段不属于 GB/T 32960 位置数据项，仅为兼容保留（编码时忽略）
	Altitude  uint16 // Deprecated
	Direction uint16 // Deprecated
	Speed     uint16 // Deprecated
}

// EncodePositionData 编码位置数据（国标 9 字节：定位状态 + 经度 + 纬度，经度在前）
func EncodePositionData(d *PositionData) []byte {
	buf := make([]byte, 0, 9)
	buf = append(buf, d.LocStatus)
	lonBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lonBytes, uint32(d.Lon))
	buf = append(buf, lonBytes...)
	latBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(latBytes, uint32(d.Lat))
	buf = append(buf, latBytes...)
	return buf
}

// AlarmData 报警数据
type AlarmData struct {
	MaxAlarmLevel byte   // 最高报警等级
	AlarmFlag     uint32 // 通用报警标志
	SubsysCount   byte   // 故障总数
	Alarms        []SubsysAlarm
}

type SubsysAlarm struct {
	SubsysID  byte   // 子系统编号
	AlarmCode byte   // 故障代码
	AlarmLevel byte   // 故障等级
}

// EncodeAlarmData 编码报警数据
func EncodeAlarmData(d *AlarmData) []byte {
	buf := make([]byte, 0, 6+len(d.Alarms)*3)
	buf = append(buf, d.MaxAlarmLevel)
	flagBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(flagBytes, d.AlarmFlag)
	buf = append(buf, flagBytes...)
	buf = append(buf, byte(len(d.Alarms)))
	for _, a := range d.Alarms {
		buf = append(buf, a.SubsysID)
		buf = append(buf, a.AlarmCode)
		buf = append(buf, a.AlarmLevel)
	}
	return buf
}

// EncodeRealtimeInfo 编码实时信息上报
// 数据单元 = 数据采集时间(6B 二进制) + 登入流水号(2B) + 各数据项按 GB/T 32960
// 固定顺序（整车→驱动电机→燃料电池→发动机→位置→极值→报警）直接拼接，
// 无自定义 itemCount/TLV 头（见 PROTO-08）
func EncodeRealtimeInfo(vin string, collectTime string, seqNum uint16, items []RealtimeDataItem) ([]byte, error) {
	body := make([]byte, 0, 40)
	var err error
	if body, err = appendTime32960(body, collectTime); err != nil {
		return nil, err
	}
	seq := make([]byte, 2)
	binary.BigEndian.PutUint16(seq, seqNum)
	body = append(body, seq...)

	for _, item := range items {
		body = append(body, item.Data...)
	}

	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypeRealtimeInfo,
		RespFlag:    0xFE,
		VIN:         vin,
		EncryptType: 0x01,
	}
	return Encode(h, body)
}

// RealtimeDataItem 实时数据项
type RealtimeDataItem struct {
	Type byte
	Data []byte
}

// EncodePlatformLogin 编码平台登入
func EncodePlatformLogin(platformID string, loginTime string, password string, encryptKey string) ([]byte, error) {
	body := make([]byte, 0, 40)
	// 平台唯一标识 11字节
	pid := []byte(platformID)
	for len(pid) < 11 {
		pid = append(pid, 0)
	}
	body = append(body, pid[:11]...)
	// 时间 6字节原始二进制
	var err error
	if body, err = appendTime32960(body, loginTime); err != nil {
		return nil, err
	}
	// 密码 20字节
	pwd := []byte(password)
	for len(pwd) < 20 {
		pwd = append(pwd, 0)
	}
	body = append(body, pwd[:20]...)
	// 加密密钥 16字节
	key := []byte(encryptKey)
	for len(key) < 16 {
		key = append(key, 0)
	}
	body = append(body, key[:16]...)

	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypePlatformLogin,
		RespFlag:    0xFE,
		VIN:         "                 ", // 平台登入VIN为空格
		EncryptType: 0x01,
	}
	return Encode(h, body)
}

// EncodeCheckResp 编码校验应答
func EncodeCheckResp(vin string, cmdFlag byte, respTime string, seqNum uint16, result byte) ([]byte, error) {
	body := make([]byte, 0, 10)
	body = append(body, cmdFlag)
	var err error
	if body, err = appendTime32960(body, respTime); err != nil {
		return nil, err
	}
	seq := make([]byte, 2)
	binary.BigEndian.PutUint16(seq, seqNum)
	body = append(body, seq...)
	body = append(body, result)

	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypeCheckResp,
		RespFlag:    0x01,
		VIN:         vin,
		EncryptType: 0x01,
	}
	return Encode(h, body)
}

// EncodeHeartbeat 编码心跳
func EncodeHeartbeat(vin string) ([]byte, error) {
	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypeHeartbeat,
		RespFlag:    0xFE,
		VIN:         vin,
		EncryptType: 0x01,
	}
	return Encode(h, nil)
}

// EncodeVehicleLogout 编码车辆登出
func EncodeVehicleLogout(vin string, logoutTime string, seqNum uint16) ([]byte, error) {
	body := make([]byte, 0, 10)
	var err error
	if body, err = appendTime32960(body, logoutTime); err != nil {
		return nil, err
	}
	seq := make([]byte, 2)
	binary.BigEndian.PutUint16(seq, seqNum)
	body = append(body, seq...)

	h := &Header{
		StartChar:   0x23,
		CmdFlag:     MsgTypeVehicleLogout,
		RespFlag:    0xFE,
		VIN:         vin,
		EncryptType: 0x01,
	}
	return Encode(h, body)
}

// MsgTypeStringAll 返回所有32960消息类型名称（扩展版）
func MsgTypeStringAll(cmdFlag byte) string {
	for _, m := range AllMessages32960 {
		if m.CmdFlag == cmdFlag {
			return m.Name
		}
	}
	return fmt.Sprintf("未知类型(0x%02X)", cmdFlag)
}

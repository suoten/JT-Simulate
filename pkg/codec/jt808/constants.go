package jt808

import "errors"

// ==================== JT/T 808-2019 消息ID常量 ====================
const (
	// 通用
	MsgIDTerminalGeneralResp   uint16 = 0x0001 // 终端通用应答
	MsgIDPlatformGeneralResp   uint16 = 0x8001 // 平台通用应答
	MsgIDHeartbeat             uint16 = 0x0002 // 终端心跳
	MsgIDTerminalCancel        uint16 = 0x0003 // 终端注销
	MsgIDRetransmitPack        uint16 = 0x8003 // 服务器补传分包请求（原误标为"终端注销应答"，见 JT/T 808 表 B.1）

	// 注册与鉴权
	MsgIDRegister              uint16 = 0x0100 // 终端注册
	MsgIDRegisterResp          uint16 = 0x8100 // 终端注册应答
	MsgIDAuth                  uint16 = 0x0102 // 终端鉴权

	// 参数设置/查询
	MsgIDCommand               uint16 = 0x8103 // 设置参数
	// 注意：JT/T 808 不存在 0x0103"设置参数应答"，0x8103 的应答为 0x0001 终端通用应答
	MsgIDParamQuery            uint16 = 0x8104 // 查询参数
	MsgIDParamResp             uint16 = 0x0104 // 查询参数应答
	MsgIDParamQuerySpecific    uint16 = 0x8106 // 查询指定参数
	MsgIDTerminalCtrl          uint16 = 0x8105 // 终端控制
	MsgIDTerminalPropQuery     uint16 = 0x8107 // 终端属性查询
	MsgIDTerminalPropResp      uint16 = 0x0107 // 终端属性应答
	MsgIDTerminalUpgrade       uint16 = 0x8108 // 终端升级
	MsgIDTerminalUpgradeResp   uint16 = 0x0108 // 终端升级应答

	// 位置相关
	MsgIDLocation              uint16 = 0x0200 // 位置上报
	MsgIDLocationQuery         uint16 = 0x8201 // 位置查询
	MsgIDLocationQueryResp     uint16 = 0x0201 // 位置查询应答
	MsgIDTempLocationTrack     uint16 = 0x8202 // 临时位置跟踪
	MsgIDTempLocationTrackResp uint16 = 0x0202 // 临时位置跟踪应答
	MsgIDManualAlarmConfirm    uint16 = 0x8203 // 人工确认报警
	MsgIDLinkDetection         uint16 = 0x8204 // 链路检测（2019 版；原误标为"电话簿设置"）
	MsgIDLocationBatch         uint16 = 0x0704 // 批量位置上报

	// 透传与压缩
	MsgIDTransparentUpload     uint16 = 0x0900 // 数据上行透传（原 MsgIDAlarm 误标为"报警"）
	MsgIDDataCompressUpload    uint16 = 0x0901 // 数据压缩上报（原误标为"报警附件"）
	MsgIDDownTransparent       uint16 = 0x8900 // 数据下行透传

	// 文本与事件
	MsgIDTextSend              uint16 = 0x8300 // 文本下发
	MsgIDEventSet              uint16 = 0x8301 // 事件设置
	MsgIDEventResp             uint16 = 0x0301 // 事件应答
	MsgIDEventDel              uint16 = 0x8302 // 事件删除 (2019: 提问下发改为事件删除)
	MsgIDQuestionDown          uint16 = 0x8302 // 提问下发 (2011/2013)
	MsgIDQuestionResp          uint16 = 0x0302 // 提问应答
	MsgIDInfoMenuSet           uint16 = 0x8303 // 信息点播菜单设置
	MsgIDInfoCancel            uint16 = 0x0303 // 信息点播/取消
	MsgIDInfoService           uint16 = 0x8304 // 信息服务

	// 电话与电话簿
	MsgIDPhoneCallback         uint16 = 0x8400 // 电话回拨（原 MsgIDOverspeedSet 误标为"超速报警设置"）
	MsgIDPhoneBookSet          uint16 = 0x8401 // 设置电话本（原误占 0x8204）

	// 行驶记录仪
	MsgIDRecorderCollect       uint16 = 0x8700 // 行驶记录仪数据采集命令（原误标为"信息菜单设置"）
	MsgIDRecorderUpload        uint16 = 0x0700 // 行驶记录仪数据上传（原误标为"信息菜单应答"）
	MsgIDRecorderParamDown     uint16 = 0x8701 // 行驶记录仪参数下传命令（原误标为"信息点推送"）
	MsgIDDriverIDReq           uint16 = 0x8702 // 上报驾驶员身份信息请求（原 MsgIDPhoneCallback 误占）

	// 报警相关（808 中报警通过 0x0200 AlarmFlag 传递）
	MsgIDOverspeedAlarm        uint16 = 0x0400 // 超速报警（部标协议扩展）
	MsgIDFatigueDriveAlarm     uint16 = 0x0401 // 疲劳驾驶报警（部标协议扩展）

	// 车辆控制
	MsgIDVehicleControl        uint16 = 0x8500 // 车辆控制
	MsgIDVehicleCtrlResp       uint16 = 0x0500 // 车辆控制应答（原 MsgIDFireAreaAlarm 误标为"区域路线报警"）

	// 区域设置
	MsgIDCircularAreaSet       uint16 = 0x8600 // 圆形区域设置
	MsgIDCircularAreaDel       uint16 = 0x8601 // 圆形区域删除
	MsgIDRectAreaSet           uint16 = 0x8602 // 矩形区域设置
	MsgIDRectAreaDel           uint16 = 0x8603 // 矩形区域删除
	MsgIDPolygonAreaSet        uint16 = 0x8604 // 多边形区域设置
	MsgIDPolygonAreaDel        uint16 = 0x8605 // 多边形区域删除
	MsgIDRouteSet              uint16 = 0x8606 // 路线设置
	MsgIDRouteDel              uint16 = 0x8607 // 路线删除
	MsgIDAreaQuery             uint16 = 0x8608 // 查询区域或线路数据
	MsgIDAreaQueryResp         uint16 = 0x0608 // 查询区域或线路数据应答

	// 驾驶员身份与电子运单
	MsgIDDriverID              uint16 = 0x0702 // 驾驶员身份采集上报
	MsgIDElectronicWaybill     uint16 = 0x0701 // 电子运单

	// 多媒体
	MsgIDMultimediaEvent       uint16 = 0x0800 // 多媒体事件信息上传
	MsgIDMultimediaUpload      uint16 = 0x0801 // 多媒体数据上传
	MsgIDMultimediaUploadResp  uint16 = 0x8800 // 多媒体数据上传应答
	MsgIDPhotoCommand          uint16 = 0x8801 // 摄像头立即拍摄
	MsgIDPhotoCommandResp      uint16 = 0x0805 // 摄像头立即拍摄应答
	MsgIDStorageMediaSearch    uint16 = 0x8802 // 存储多媒体数据检索
	MsgIDStorageMediaSearchResp uint16 = 0x0802 // 存储多媒体数据检索应答
	MsgIDStorageMediaUpload    uint16 = 0x8803 // 存储多媒体数据上传
	MsgIDAudioRecordCmd        uint16 = 0x8804 // 录音开始命令

	// CAN数据
	MsgIDCanData               uint16 = 0x0705 // CAN数据上传

	// RSA
	MsgIDRSAPublicKey          uint16 = 0x0A00 // 终端RSA公钥
	MsgIDRSADistribute         uint16 = 0x8A00 // 平台RSA公钥下发

	// ==================== 兼容别名（Deprecated）====================
	// 以下别名与国标含义不符，仅为兼容旧代码保留，请勿在新代码中使用
	MsgIDTerminalCancelResp    uint16 = 0x8003 // Deprecated: 0x8003 实为补传分包请求，请用 MsgIDRetransmitPack
	MsgIDCommandResp           uint16 = 0x0103 // Deprecated: 808 无此消息，0x8103 应答 0x0001 通用应答
	MsgIDAlarm                 uint16 = 0x0900 // Deprecated: 0x0900 实为数据上行透传，请用 MsgIDTransparentUpload
	MsgIDAlarmAttachment       uint16 = 0x0901 // Deprecated: 0x0901 实为数据压缩上报，请用 MsgIDDataCompressUpload
	MsgIDOverspeedSet          uint16 = 0x8400 // Deprecated: 0x8400 实为电话回拨，请用 MsgIDPhoneCallback
	MsgIDFatigueDriveSet       uint16 = 0x8401 // Deprecated: 0x8401 实为设置电话本，请用 MsgIDPhoneBookSet
	MsgIDInfoMenuResp          uint16 = 0x0700 // Deprecated: 0x0700 实为行驶记录仪数据上传，请用 MsgIDRecorderUpload
	MsgIDInfoPush              uint16 = 0x8701 // Deprecated: 0x8701 实为行驶记录仪参数下传，请用 MsgIDRecorderParamDown
	MsgIDFireAreaAlarm         uint16 = 0x0500 // Deprecated: 0x0500 实为车辆控制应答，请用 MsgIDVehicleCtrlResp
	MsgIDMultimedia            uint16 = 0x0800 // Deprecated: 别名，请用 MsgIDMultimediaEvent（多媒体事件信息上传）
	MsgIDSMSForwardResp        uint16 = 0x0703 // 短信转发应答（部标扩展）
	MsgIDBillOperate           uint16 = 0x0B00 // 计价器操作（部标扩展）
	MsgIDAlarmAttachmentResp   uint16 = 0x9001 // Deprecated: 808 标准表无 0x9001，仅为兼容保留

	// ==================== JT/T 1078 消息（复用808帧格式） ====================
	MsgIDRealtimeAVReq1078   uint16 = 0x9101
	MsgIDRealtimeAVCtrl1078  uint16 = 0x9102
	MsgIDPlaybackReq1078     uint16 = 0x9201
	MsgIDPlaybackResp1078    uint16 = 0x9202
	MsgIDPlaybackCtrl1078    uint16 = 0x9203
	MsgIDPlaybackCtrlAck1078 uint16 = 0x9204
	MsgIDRTPData1078         uint16 = 0x1200
)

// 注册应答结果码（JT/T 808-2019 表5）
const (
	RegResultSuccess         byte = 0 // 成功
	RegResultVehicleExists   byte = 1 // 车辆已被注册
	RegResultNoVehicle       byte = 2 // 数据库中无该车辆
	RegResultTerminalExists  byte = 3 // 终端已被注册
	RegResultNoVehicleRecord byte = 4 // 终端已被注册（数据库中无该车辆）
)

// 坐标缩放因子
const CoordScaleFactor = 1000000.0

// 0x0200 状态标志中的坐标符号位（自 JT/T 808-2011 起定义）
const (
	StatusFlagSouthLatitude uint32 = 0x04 // bit2: 1=南纬, 0=北纬
	StatusFlagWestLongitude uint32 = 0x08 // bit3: 1=西经, 0=东经
)

// 消息体属性长度字段（10位）可表示的最大消息体长度
const MaxBodyLen = 0x03FF // 1023

// 单帧最大长度
const MaxFrameSize = 1 * 1024 * 1024

// 错误
var (
	ErrDataTooShort    = errors.New("message data too short")
	ErrInvalidChecksum = errors.New("invalid checksum")
	ErrInvalidDelimiter = errors.New("invalid message delimiter")
)

// ==================== 版本差异 ====================

// Version808 表示808协议版本
type Version808 string

const (
	Version808_2011 Version808 = "2011"
	Version808_2013 Version808 = "2013"
	Version808_2019 Version808 = "2019"
)

// VersionFeature 版本特性
type VersionFeature struct {
	HasProtocolVer   bool // 消息头中是否有协议版本号字节(2019有)
	HasChromaParam   bool // 摄像头拍摄是否有色度参数(2019有)
	BatchItemLenSize int  // 批量位置项长度字节数(2019=2, 2011/2013=1)
	AuthHasIMEI      bool // 鉴权消息是否有IMEI(2019有)
}

// GetVersionFeature 获取版本特性
func GetVersionFeature(ver Version808) VersionFeature {
	switch ver {
	case Version808_2011:
		return VersionFeature{
			HasProtocolVer:   false,
			HasChromaParam:   false,
			BatchItemLenSize: 1,
			AuthHasIMEI:      false,
		}
	case Version808_2013:
		return VersionFeature{
			HasProtocolVer:   false,
			HasChromaParam:   false,
			BatchItemLenSize: 1,
			AuthHasIMEI:      false,
		}
	default: // 2019
		return VersionFeature{
			HasProtocolVer:   true,
			HasChromaParam:   true,
			BatchItemLenSize: 2,
			AuthHasIMEI:      true,
		}
	}
}

// VersionMsgIDs 每个版本支持的消息ID列表
// 用于前端动态过滤消息ID
type MsgInfo struct {
	ID   uint16
	Name string
	Dir  string // "up"=终端上行, "down"=平台下行, "both"=双向
}

// AllMessages 所有版本共有的消息列表（依据 JT/T 808-2019 表 B.1 校正）
var AllMessages = []MsgInfo{
	{0x0001, "终端通用应答", "up"},
	{0x8001, "平台通用应答", "down"},
	{0x0002, "终端心跳", "up"},
	{0x0003, "终端注销", "up"},
	{0x8003, "补传分包请求", "down"},
	{0x0100, "终端注册", "up"},
	{0x8100, "终端注册应答", "down"},
	{0x0102, "终端鉴权", "up"},
	{0x8103, "设置参数", "down"},
	{0x8104, "查询参数", "down"},
	{0x0104, "查询参数应答", "up"},
	{0x8105, "终端控制", "down"},
	{0x8106, "查询指定参数", "down"},
	{0x8107, "终端属性查询", "down"},
	{0x0107, "终端属性应答", "up"},
	{0x8108, "终端升级", "down"},
	{0x0108, "终端升级应答", "up"},
	{0x0200, "位置上报", "up"},
	{0x8201, "位置查询", "down"},
	{0x0201, "位置查询应答", "up"},
	{0x8202, "临时位置跟踪", "down"},
	{0x0202, "临时位置跟踪应答", "up"},
	{0x8203, "人工确认报警", "down"},
	{0x8204, "链路检测", "down"},
	{0x8300, "文本下发", "down"},
	{0x8301, "事件设置", "down"},
	{0x0301, "事件应答", "up"},
	{0x8302, "提问下发/事件删除", "down"},
	{0x0302, "提问应答", "up"},
	{0x8303, "信息点播菜单设置", "down"},
	{0x0303, "信息点播/取消", "up"},
	{0x8304, "信息服务", "down"},
	{0x8400, "电话回拨", "down"},
	{0x8401, "设置电话本", "down"},
	{0x8500, "车辆控制", "down"},
	{0x0500, "车辆控制应答", "up"},
	{0x8600, "圆形区域设置", "down"},
	{0x8601, "圆形区域删除", "down"},
	{0x8602, "矩形区域设置", "down"},
	{0x8603, "矩形区域删除", "down"},
	{0x8604, "多边形区域设置", "down"},
	{0x8605, "多边形区域删除", "down"},
	{0x8606, "路线设置", "down"},
	{0x8607, "路线删除", "down"},
	{0x8608, "查询区域或线路数据", "down"},
	{0x0608, "查询区域或线路数据应答", "up"},
	{0x8700, "行驶记录仪数据采集命令", "down"},
	{0x0700, "行驶记录仪数据上传", "up"},
	{0x8701, "行驶记录仪参数下传命令", "down"},
	{0x8702, "上报驾驶员身份信息请求", "down"},
	{0x0702, "驾驶员身份采集上报", "up"},
	{0x8703, "短信转发", "down"},
	{0x0703, "短信转发应答", "up"},
	{0x0701, "电子运单上报", "up"},
	{0x0704, "批量位置上报", "up"},
	{0x0705, "CAN数据上传", "up"},
	{0x0800, "多媒体事件信息上传", "up"},
	{0x0801, "多媒体数据上传", "up"},
	{0x8800, "多媒体数据上传应答", "down"},
	{0x8801, "摄像头立即拍摄", "down"},
	{0x0805, "摄像头拍摄应答", "up"},
	{0x8802, "存储多媒体数据检索", "down"},
	{0x0802, "存储多媒体数据检索应答", "up"},
	{0x8803, "存储多媒体数据上传", "up"},
	{0x8804, "录音开始命令", "down"},
	{0x8900, "数据下行透传", "down"},
	{0x0900, "数据上行透传", "up"},
	{0x0901, "数据压缩上报", "up"},
	{0x0A00, "终端RSA公钥", "up"},
	{0x8A00, "平台RSA公钥下发", "down"},
	{0x0B00, "计价器操作", "both"},
}

// MessagesByVersion 按版本过滤消息列表
// 2011版：不包含 0x8204, 0x8303, 0x8304, 0x8402-0x8407, 0x8608-0x8609, 0x0705, 0x0901, 0x9001, 0x0A00, 0x8A00, 0x0B00
// 2013版：在2011基础上增加 0x8402-0x8403, 0x0705, 0x0901, 0x9001
func MessagesByVersion(ver Version808) []MsgInfo {
	switch ver {
	case Version808_2011:
		exclude := map[uint16]bool{
			0x8204: true, 0x8303: true, 0x8304: true,
			0x8402: true, 0x8403: true, 0x8404: true, 0x8405: true, 0x8406: true, 0x8407: true,
			0x8608: true, 0x8609: true,
			0x0705: true, 0x0901: true, 0x9001: true,
			0x0A00: true, 0x8A00: true, 0x0B00: true,
		}
		var result []MsgInfo
		for _, m := range AllMessages {
			if !exclude[m.ID] {
				result = append(result, m)
			}
		}
		return result
	case Version808_2013:
		exclude := map[uint16]bool{
			0x8204: true, 0x8303: true, 0x8304: true,
			0x8404: true, 0x8405: true, 0x8406: true, 0x8407: true,
			0x8608: true, 0x8609: true,
			0x0A00: true, 0x8A00: true, 0x0B00: true,
		}
		var result []MsgInfo
		for _, m := range AllMessages {
			if !exclude[m.ID] {
				result = append(result, m)
			}
		}
		return result
	default:
		return AllMessages
	}
}

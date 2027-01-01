/**
 * app-pages.js 的 TypeScript 迁移版（F1 第三阶段，ROADMAP P1）
 *
 * Pages: devices, monitor, stress, scenario, trajectory, checker, settings
 * 报文字段表单: f808/f809/f1078/f32960/f905/f1045/f1253
 *
 * 迁移原则（行为保持不变，与 legacy-core.ts 相同）：
 *  - 全部原全局符号挂载 window：内联 onclick/oninput/onchange 与 core 的
 *    showPage 动态查找依赖它们；
 *  - 被内联事件直接赋值的共享状态（DEV_SEARCH / monitorFilterDir /
 *    monitorFilterKW）经 window 读写；仅模块内部读写的状态（devSelected、
 *    monitorPaused、trajRoutes 等）保留模块局部；
 *  - core 层符号（icon/_fetch/FI/NI/…）从 legacy-core 显式 import，
 *    不再走裸全局；
 *  - msgdata.js 仍为经典脚本提供 PROTOCOLS/fM（环境声明引用）。
 */
import { escH } from '../core/api';
import {
  API,
  SIMULATABLE_PROTOCOLS,
  _fetch,
  _wsUrl,
  btnIcon,
  FI,
  icon,
  locF,
  NI,
  pO,
  stateBadge,
  toast,
  vehF,
} from '../core/legacy-core';

// ---------- 只读 legacy 全局（msgdata.js 提供） ----------
// （本模块未直接引用 PROTOCOLS/fM——pO/fM 相关逻辑在 core 层；f808…f1253
//  由本模块定义并挂载 window，core 层经全局解析调用）

declare global {
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface Window {
    DEV_SEARCH: string;
    monitorFilterDir: string;
    monitorFilterKW: string;
  }
}

// ---------- 契约类型 ----------

export interface DeviceRow {
  id?: string;
  phone?: string;
  plate?: string;
  protocol?: string;
  state?: string;
  target?: string;
  interval?: number;
}
interface DeviceDetail {
  id?: string;
  phone?: string;
  plate?: string;
  protocol?: string;
  state?: string;
  target?: string;
  config?: {
    manufacturer?: string;
    terminal_model?: string;
    terminal_id?: string;
    auth_code?: string;
    heartbeat_interval?: number;
    location_interval?: number;
  };
}
interface SimpleResp {
  success?: boolean;
  error?: string;
  message?: string;
  error_type?: string;
}
interface StartResp extends SimpleResp {}
export interface MonitorMsg {
  direction?: string;
  phone?: string;
  device_id?: string;
  protocol?: string;
  msg_id?: string;
  msg_name?: string;
  hex?: string;
  time?: string;
}
interface AnalyzeResp {
  success?: boolean;
  error?: string;
  msg_id?: string;
  msg_name?: string;
  parsed?: unknown;
}
interface StressResult {
  start_time?: string;
  total_devices?: number;
  online_devices?: number;
  total_messages?: number;
  error_count?: number;
  avg_msg_rate?: number;
  avg_latency?: number;
  duration?: number;
}
interface StressStatusResp {
  running?: boolean;
  result?: StressResult;
}
interface ScenarioStatusResp {
  running?: boolean;
  scenario_name?: string;
  progress_percent?: number;
  current_step?: number;
  total_steps?: number;
}
interface TrajRoute {
  name: string;
  point_count: number;
  total_distance_m: number;
  has_time?: boolean;
  duration_s?: number;
  source?: string;
}
interface TrajSession {
  device_id?: string;
  phone?: string;
  route_name?: string;
  mode?: string;
  speed_factor?: number;
  interval?: number;
  loop?: boolean;
  waiting_device?: boolean;
  progress_percent?: number;
  cur_lat?: number;
  cur_lon?: number;
  cur_speed_kmh?: number;
  cur_dir?: number;
  points_sent?: number;
  loops_done?: number;
}
interface TrajStatusResp {
  running?: boolean;
  sessions?: TrajSession[];
}
interface UploadTrajResp extends SimpleResp {
  name?: string;
  point_count?: number;
  total_distance_m?: number;
}
interface CheckItem {
  name?: string;
  level?: string;
  passed?: boolean;
  message?: string;
}
interface CheckResult {
  score?: number;
  grade?: string;
  total?: number;
  passed?: number;
  failed?: number;
  warnings?: number;
  items?: CheckItem[];
}
interface FuzzCase {
  result?: string;
  name?: string;
  hex?: string;
  error?: string;
}
interface FuzzResult {
  total_cases?: number;
  success_cases?: number;
  crash_cases?: number;
  error_cases?: number;
  cases?: FuzzCase[];
}

// ==================== 报文字段表单 ====================

export function f808(m: string): string {
  switch (m) {
    case '0x0001': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + FI('resp_msg_id', '应答消息ID', '0x8103') + NI('result', '结果(0成功)', '0') + '</div>';
    case '0x8001': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + FI('resp_msg_id', '应答消息ID', '0x0100') + NI('result', '结果(0成功)', '0') + '</div>';
    case '0x0002': return '<p style="color:#888;font-size:13px">心跳消息无需参数</p>';
    case '0x0003': return '<p style="color:#888;font-size:13px">终端注销无需参数</p>';
    case '0x0100': return '<div class="grid-2">' + NI('province_id', '省域ID', '11') + NI('city_id', '市县域ID', '100') + FI('manufacturer', '制造商(5字节)', 'SUOTE') + FI('terminal_model', '终端型号(20字节)', 'JT-100') + FI('terminal_id', '终端ID(7字节)', '1234567') + NI('plate_color', '车牌颜色', '1') + FI('plate_number', '车牌号', '京A12345') + '</div>';
    case '0x8100': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + FI('auth_code', '鉴权码', 'AUTHCODE123') + '</div>';
    case '0x0102': return FI('auth_code', '鉴权码', 'test123') + FI('imei', 'IMEI(仅2019)', '123456789012345');
    case '0x8103': return '<div class="grid-2">' + NI('param_id', '参数ID(十进制)', '0x0001') + FI('param_value', '参数值', '1') + '</div>';
    case '0x0103': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + NI('param_count', '参数数量', '1') + '</div>';
    case '0x8104': return NI('param_id', '参数ID(十进制)', '0x0001');
    case '0x0104': return '<div class="grid-2">' + NI('param_id', '参数ID(十进制)', '0x0001') + FI('param_value', '参数值', '1') + '</div>';
    case '0x8105': return '<div class="grid-2">' + NI('command', '控制命令', '1') + FI('param', '参数', '') + '</div>';
    case '0x8107': return '<p style="color:#888;font-size:13px">终端属性查询无需参数</p>';
    case '0x0107': return '<div class="grid-2">' + NI('terminal_type', '终端类型', '1') + FI('manufacturer', '制造商(5字节)', 'SUOTE') + FI('terminal_model', '终端型号(20字节)', 'JT-100') + FI('terminal_id', '终端ID(7字节)', '1234567') + FI('iccid', 'ICCID(20位)', '8986011899100123456') + '</div>';
    case '0x8108': return '<div class="grid-2">' + NI('upgrade_type', '升级类型', '0') + FI('manufacturer', '制造商(5字节)', 'SUOTE') + FI('model', '型号(20字节)', 'JT-100') + FI('version', '版本', '1.0') + FI('url', 'URL', 'http://127.0.0.1') + '</div>';
    case '0x0108': return '<div class="grid-2">' + NI('upgrade_type', '升级类型', '0') + NI('result', '结果(0成功)', '0') + FI('upgrade_msg', '升级消息', 'OK') + '</div>';
    case '0x0200': return '<div class="grid-2">' + NI('latitude', '纬度', '39.9093') + NI('longitude', '经度', '116.3974') + NI('speed', '速度(km/h)', '60') + NI('direction', '方向(0-359)', '180') + NI('altitude', '海拔(m)', '5000') + NI('alarm_flag', '报警标志', '0') + NI('status_flag', '状态标志', '0') + '</div>';
    case '0x8201': return '<p style="color:#888;font-size:13px">位置查询无需参数</p>';
    case '0x0201': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('latitude', '纬度', '39.9093') + NI('longitude', '经度', '116.3974') + NI('speed', '速度(km/h)', '60') + NI('direction', '方向', '180') + NI('altitude', '海拔(m)', '5000') + NI('alarm_flag', '报警标志', '0') + NI('status_flag', '状态标志', '0') + '</div>';
    case '0x0704': return '<div class="grid-2">' + NI('latitude', '纬度', '39.9093') + NI('longitude', '经度', '116.3974') + NI('speed', '速度(km/h)', '60') + NI('direction', '方向(0-359)', '180') + NI('altitude', '海拔(m)', '5000') + NI('alarm_flag', '报警标志', '0') + NI('status_flag', '状态标志', '0') + '</div>';
    case '0x8202': return '<div class="grid-2">' + NI('interval', '间隔(秒)', '5') + NI('validity', '有效时间(秒)', '60') + '</div>';
    case '0x0202': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + '</div>';
    case '0x8203': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('alarm_id', '报警ID', '1') + '</div>';
    case '0x0900': return vehF() + NI('alarm_flag', '报警标志', '1') + NI('water_level', '水位', '0');
    case '0x0901': return vehF() + NI('alarm_id', '报警ID', '1') + NI('attachment_len', '附件长度', '0');
    case '0x9001': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + '</div>';
    case '0x0400': return NI('alarm_flag', '报警标志', '1');
    case '0x0401': return NI('alarm_flag', '报警标志', '1');
    case '0x8300': return NI('flag', '标志', '1') + FI('content', '文本内容', '测试文本');
    case '0x8301': return NI('event_id', '事件ID', '0') + FI('content', '事件内容', '测试事件');
    case '0x0301': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('event_id', '事件ID', '0') + '</div>';
    case '0x0302': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('answer_id', '答案ID', '0') + '</div>';
    case '0x8400': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('speed', '速度(km/h)', '120') + NI('duration', '持续时间(秒)', '10') + '</div>';
    case '0x8401': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('day_max_drive', '日最大驾驶(秒)', '28800') + NI('day_min_rest', '日最小休息(秒)', '7200') + NI('max_drive', '最大连续驾驶(秒)', '14400') + NI('min_rest', '最小休息(秒)', '1200') + '</div>';
    case '0x8500': return NI('control_flag', '控制标志', '0');
    case '0x8600': return '<div class="grid-2">' + NI('area_id', '区域ID', '1') + NI('attr', '属性', '0') + NI('latitude', '中心纬度', '39.9093') + NI('longitude', '中心经度', '116.3974') + NI('radius', '半径(m)', '500') + FI('start_time', '起始时间', '000000') + FI('end_time', '结束时间', '235959') + '</div>';
    case '0x8602': return '<div class="grid-2">' + NI('area_id', '区域ID', '1') + NI('attr', '属性', '0') + NI('upper_lat', '上纬度', '40.0') + NI('upper_lon', '上经度', '117.0') + NI('lower_lat', '下纬度', '39.5') + NI('lower_lon', '下经度', '116.0') + FI('start_time', '起始时间', '000000') + FI('end_time', '结束时间', '235959') + '</div>';
    case '0x8604': return '<div class="grid-2">' + NI('area_id', '区域ID', '1') + NI('attr', '属性', '0') + NI('lat1', '顶点1纬度', '39.9') + NI('lon1', '顶点1经度', '116.3') + FI('start_time', '起始时间', '000000') + FI('end_time', '结束时间', '235959') + '</div>';
    case '0x8606': return '<div class="grid-2">' + NI('route_id', '路线ID', '1') + NI('attr', '属性', '0') + FI('start_time', '起始时间', '000000') + FI('end_time', '结束时间', '235959') + NI('point_id', '路段ID', '1') + NI('latitude', '纬度', '39.9') + NI('longitude', '经度', '116.3') + NI('width', '路宽', '10') + NI('max_speed', '最高速度', '60') + NI('max_duration', '最长时长', '3600') + '</div>';
    case '0x0700': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('menu_type', '菜单类型', '0') + '</div>';
    case '0x0702': return FI('driver_name', '驾驶员姓名', '张三') + FI('driver_id', '驾驶员证号', '110105199001011234') + FI('licence', '从业资格证号', '1234567890') + FI('certify_org', '发证机构', '北京交通委');
    case '0x0703': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + '</div>';
    case '0x0701': return FI('waybill_data', '运单数据(JSON)', '{"id":"WB001"');
    case '0x0705': return '<div class="grid-2">' + NI('can_time', 'CAN时间', '0') + NI('can_id', 'CAN ID', '1') + '</div>';
    case '0x0801': return '<div class="grid-2">' + NI('multimedia_id', '多媒体ID', '1') + NI('multimedia_type', '类型(0图像)', '0') + NI('format', '格式(0JPEG)', '0') + NI('event_code', '事件编码', '0') + NI('channel_id', '通道ID', '1') + '</div>';
    case '0x0802': return '<div class="grid-2">' + NI('multimedia_id', '多媒体ID', '1') + NI('multimedia_type', '类型(0图像)', '0') + NI('format', '格式', '0') + NI('play_time', '播放时长', '0') + NI('package_size', '每包大小', '0') + NI('total_packages', '总包数', '1') + NI('offset', '偏移量', '0') + '</div>';
    case '0x0803': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('logical_ch', '逻辑通道', '1') + FI('start_time', '开始时间', '240101000000') + FI('end_time', '结束时间', '240101010000') + NI('media_type', '媒体类型', '0') + NI('stream_type', '码流类型', '0') + '</div>';
    case '0x0804': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + NI('multimedia_id', '多媒体ID', '1') + NI('package_size', '每包大小', '0') + NI('offset', '偏移量', '0') + '</div>';
    case '0x0805': return '<div class="grid-2">' + NI('resp_seq_num', '应答流水号', '1') + NI('result', '结果(0成功)', '0') + NI('multimedia_id', '多媒体ID', '1') + NI('channel_id', '通道ID', '1') + NI('package_size', '每包大小', '0') + '</div>';
    case '0x8801': return '<div class="grid-2">' + NI('seq_num', '流水号', '1') + NI('channel_id', '通道ID', '1') + NI('command', '命令(0拍照)', '0') + NI('interval', '间隔(秒)', '0') + NI('count', '数量', '1') + NI('resolution', '分辨率', '1') + '</div>';
    case '0x0A00': return FI('e_module', 'RSA模数(hex)', '010203') + FI('exponent', 'RSA指数(hex)', '010001');
    case '0x8A00': return FI('e_module', 'RSA模数(hex)', '010203') + FI('exponent', 'RSA指数(hex)', '010001');
    case '0x0B00': return NI('operate_type', '操作类型', '0') + FI('operate_data', '操作数据(hex)', '00');
    default: return '';
  }
}

export function f809(m: string): string {
  const vc = NI('vehicle_color', '车牌颜色', '1');
  const vp = FI('vehicle_plate', '车牌号', '京A12345');
  switch (m) {
    case '0x1001': return '<div class="grid-2">' + NI('user_name', '用户名', '1001') + FI('password', '密码', '123456') + FI('downlink_ip', '下行IP', '127.0.0.1') + NI('downlink_port', '下行端口', '8080') + '</div>';
    case '0x1003': return '<div class="grid-2">' + NI('user_name', '用户名', '1001') + FI('password', '密码', '123456') + '</div>';
    case '0x1200': return vc + vp + '<div class="grid-2">' + FI('vin', 'VIN', 'LSJA1234567890123') + NI('vehicle_type', '车辆类型', '1') + '</div>';
    case '0x1202': case '0x1203': case '0x1205': return vc + vp + locF();
    case '0x1300': return vc + vp + '<div class="grid-2">' + NI('alarm_source', '报警来源', '0') + NI('alarm_type', '报警类型', '1') + '</div>' + locF();
    case '0x1002': return '<div class="grid-2">' + NI('result', '结果(0成功)', '0') + NI('verify_code', '校验码', '12345') + FI('downlink_ip', '下行IP', '127.0.0.1') + NI('downlink_port', '下行端口', '8080') + '</div>';
    case '0x1701': return vc + vp + '<div class="grid-2">' + FI('driver_name', '驾驶员姓名', '张三') + FI('driver_id', '驾驶员证号', '110105199001011234') + FI('licence', '从业资格证号', '1234567890') + FI('org_name', '机构名称', '北京交通委') + '</div>';
    case '0x1801': return vc + vp + '<div class="grid-2">' + FI('waybill_id', '运单号', 'WB20240101001') + NI('hazard_class', '危险品类别', '3') + FI('hazard_name', '危险品名称', '汽油') + NI('weight', '重量(kg)', '10000') + FI('origin', '出发地', '北京') + FI('destination', '目的地', '天津') + '</div>';
    case '0x1501': return vc + vp + '<div class="grid-2">' + NI('total_msg', '总消息数', '100') + NI('loc_count', '定位数', '80') + NI('alarm_count', '报警数', '5') + NI('online_duration', '在线时长(秒)', '3600') + '</div>';
    default:
      if ('0x1004|0x1005|0x1006|0x9003|0x9004|0x9005|0x9006'.indexOf(m) >= 0) return '<p style="color:#888;font-size:13px">该消息无需参数</p>';
      return vc + vp + locF();
  }
}

export function f1078(m: string): string {
  const lc = NI('logical_ch', '逻辑通道', '1');
  const dt = NI('data_type', '数据类型', '0');
  const st = NI('stream_type', '码流类型', '0');
  switch (m) {
    case '0x9101': return lc + dt + st;
    case '0x9102': return lc + NI('ctrl_cmd', '控制命令', '0') + NI('switch_type', '切换类型', '0');
    case '0x9301': return lc + NI('direction', '方向', '0') + NI('speed', '速度', '5');
    case '0x9201': return lc + NI('start_time', '开始时间', '240101000000') + NI('end_time', '结束时间', '240101010000') + dt + st;
    case '0x9203': return lc + NI('ctrl_cmd', '控制命令', '0') + NI('play_speed', '播放速度', '0') + FI('play_time', '播放时间', '240101000000');
    case '0x9202': return lc + NI('result', '结果(0成功)', '0') + NI('start_time', '开始时间', '240101000000') + NI('end_time', '结束时间', '240101010000');
    case '0x9501': return lc + dt + st + NI('resolution', '分辨率', '1') + NI('frame_rate', '帧率', '25') + NI('bitrate', '码率', '1024');
    default: return lc + dt + st;
  }
}

export function f32960(m: string): string {
  switch (m) {
    case '0x01': return FI('vin', 'VIN', 'LSJA1234567890123') + FI('iccid', 'ICCID', '12345678901234567890');
    case '0x02': return locF();
    case '0x03': return FI('vin', 'VIN', 'LSJA1234567890123');
    case '0x04': return FI('platform_id', '平台ID', '10001') + FI('password', '密码', '123456') + FI('encrypt_key', '加密密钥', 'AESKEY123');
    case '0x06': return NI('cmd_flag', '命令标识', '1') + NI('result', '结果(0成功)', '0');
    case '0x07': return '<p style="color:#888;font-size:13px">心跳消息无需参数</p>';
    default: return FI('vin', 'VIN', 'LSJA1234567890123');
  }
}

export function f905(m: string): string {
  const vc = NI('vehicle_color', '车牌颜色', '1');
  const vp = FI('vehicle_plate', '车牌号', '京A12345');
  switch (m) {
    case '0x0B01': return vc + vp + locF() + '<div class="grid-2">' + NI('distance', '距离(m)', '5000') + NI('amount', '金额(分)', '2000') + '</div>';
    case '0x0B00': return vc + vp + NI('status', '状态', '0') + locF();
    case '0x8B02': return NI('dispatch_type', '调度类型', '0') + FI('content', '内容', '测试调度') + FI('passenger_phone', '乘客电话', '13800001111') + FI('pickup_addr', '上车地址', '北京站');
    case '0x8B03': return '<div class="grid-2">' + NI('unit_price', '单价(分)', '250') + NI('unit_distance', '单位距离(m)', '1000') + NI('per_km_price', '每公里价格(分)', '250') + NI('night_surcharge', '夜间附加(分)', '50') + '</div>';
    case '0x8B04': return NI('ad_type', '广告类型', '0') + NI('play_times', '播放次数', '1') + FI('content', '广告内容', '测试广告');
    default: return vc + vp + locF();
  }
}

export function f1045(m: string): string {
  const vc = NI('vehicle_color', '车牌颜色', '1');
  const vp = FI('vehicle_plate', '车牌号', '京A12345');
  const loc = locF();
  switch (m) {
    case '0x0901': return vc + vp + '<div class="grid-2">' + NI('alarm_type', '报警类型', '1') + NI('alarm_level', '报警级别', '1') + NI('alarm_param', '报警参数', '100') + NI('altitude', '海拔(m)', '500') + '</div>' + loc;
    case '0x1205': return vc + vp + '<div class="grid-2">' + NI('alarm_type', '报警类型', '1') + NI('alarm_level', '报警级别', '1') + NI('alarm_param', '报警参数', '100') + '</div>' + loc;
    case '0x120B': return vc + vp + '<div class="grid-2">' + NI('tire_position', '轮胎位置', '1') + NI('pressure', '胎压(kPa)', '250') + NI('temp', '温度', '25') + NI('battery', '电量', '90') + NI('alarm_flag', '报警标志', '0') + '</div>';
    case '0x0902': return vc + vp + '<div class="grid-2">' + NI('alarm_type', '报警类型', '1') + NI('alarm_level', '报警级别', '1') + FI('vehicle_no', '车牌号', '京A12345') + NI('vehicle_speed', '车速(km/h)', '60') + NI('distance', '距离(m)', '100') + '</div>' + loc;
    default: return vc + vp + '<div class="grid-2">' + NI('alarm_type', '报警类型', '1') + NI('alarm_level', '报警级别', '1') + '</div>' + loc;
  }
}

export function f1253(m: string): string {
  const vc = NI('vehicle_color', '车牌颜色', '1');
  const vp = FI('vehicle_plate', '车牌号', '京A12345');
  const loc = locF();
  switch (m) {
    case '0x0D01': return vc + vp + '<div class="grid-2">' + FI('waybill_id', '运单号', 'WB20240101001') + NI('hazard_class', '危险品类别', '3') + FI('hazard_name', '危险品名称', '汽油') + NI('weight', '重量(kg)', '10000') + FI('origin', '出发地', '北京') + FI('destination', '目的地', '天津') + '</div>';
    case '0x0D02': return vc + vp + '<div class="grid-2">' + NI('alarm_type', '报警类型', '1') + NI('alarm_level', '报警级别', '1') + '</div>' + loc;
    case '0x0D03': return vc + vp + '<div class="grid-2">' + NI('hazard_class', '危险品类别', '3') + NI('hazard_state', '危险品状态', '1') + NI('temp', '温度', '25') + NI('humidity', '湿度', '50') + NI('pressure', '压力(Pa)', '101325') + NI('level', '液位(mm)', '500') + '</div>' + loc;
    case '0x0D04': return vc + vp + '<div class="grid-2">' + NI('hazard_class', '危险品类别', '3') + NI('unload_amount', '卸载数量(kg)', '5000') + FI('unload_place', '卸载地点', '天津仓库') + '</div>' + loc;
    default: return vc + vp + loc;
  }
}

// ==================== 设备管理 ====================

// EASE-03：常用目标地址（config.yaml targets）缓存
let KNOWN_TARGETS: string[] = [];
export async function loadKnownTargets(): Promise<string[]> {
  if (KNOWN_TARGETS.length) return KNOWN_TARGETS;
  try {
    const r = await _fetch(API + '/targets');
    const d = (await r.json()) as { targets?: { address?: string }[] };
    KNOWN_TARGETS = (d.targets || []).map((t) => t.address || '').filter(Boolean);
  } catch {
    /* 忽略 */
  }
  return KNOWN_TARGETS;
}

// EASE-03：目标地址 datalist（常用平台下拉复用）
export function targetDatalist(): string {
  return '<datalist id="known-targets"><option value="127.0.0.1:7611">本地演示平台</option>' +
    KNOWN_TARGETS.map((a) => '<option value="' + escH(a) + '"></option>').join('') + '</datalist>';
}

// EASE-03：一键测通
export async function testTarget(inputId: string): Promise<void> {
  const input = document.getElementById(inputId) as HTMLInputElement | null;
  if (!input) return;
  const addr = input.value.trim();
  if (!addr) {
    toast('请先填写目标地址', 'error');
    return;
  }
  toast('正在测通 ' + addr + ' ...', 'info');
  try {
    const r = await _fetch(API + '/targets/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: JSON.stringify({ address: addr }),
    });
    const d = (await r.json()) as SimpleResp;
    toast(d.success ? d.message || '可达' : d.error || '不可达', d.success ? 'success' : 'error');
  } catch (e) {
    toast('测通请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

// EASE-02：批量生成设备
export async function batchCreateDevices(): Promise<void> {
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };
  overlay.innerHTML = '<div class="modal-content" style="max-width:460px"><div class="modal-header"><h3>' + icon('plus') + '批量生成设备</h3><button class="btn btn-sm" onclick="this.closest(\'.modal-overlay\').remove()">' + btnIcon('close') + '</button></div><div class="modal-body">' +
    '<div class="form-group"><label>设备数量</label><input type="number" id="batch-count" value="10" min="1" max="1000"></div>' +
    '<div class="form-group"><label>起始手机号（按位递增）</label><input type="text" id="batch-phone" value="013800000000"></div>' +
    '<div class="form-group"><label>目标地址</label><input type="text" id="batch-target" value="' + escH(getDefaultTarget()) + '"></div>' +
    '<div class="form-group"><label>协议</label><select id="batch-protocol">' + pO() + '</select></div>' +
    '<p style="color:#8b92a8;font-size:12px">车牌自动生成「测00001」样式，创建后不自动启动（可用批量启动）。</p>' +
    '</div><div class="modal-footer"><button class="btn" onclick="this.closest(\'.modal-overlay\').remove()">取消</button> <button class="btn btn-primary" id="batch-ok">开始生成</button></div></div>';
  document.body.appendChild(overlay);
  overlay.querySelector<HTMLElement>('#batch-ok')!.onclick = async () => {
    const count = parseInt((overlay.querySelector('#batch-count') as HTMLInputElement).value) || 10;
    const phone = (overlay.querySelector('#batch-phone') as HTMLInputElement).value.trim() || '013800000000';
    const target = (overlay.querySelector('#batch-target') as HTMLInputElement).value.trim();
    const protocol = (overlay.querySelector('#batch-protocol') as HTMLSelectElement).value;
    overlay.remove();
    if (!target) {
      toast('请填写目标地址', 'error');
      return;
    }
    let ok = 0;
    let fail = 0;
    for (let i = 0; i < count; i++) {
      const p = incrementPhoneJS(phone, i);
      const cfg = { id: p, protocol: protocol, phone: p, plate: '测' + String(i + 1).padStart(5, '0'), target_addr: target, location_interval: 30, heartbeat_interval: 60 };
      try {
        const r = await _fetch(API + '/devices', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify(cfg) });
        const d = (await r.json()) as SimpleResp;
        if (d.success) ok++; else fail++;
      } catch {
        fail++;
      }
    }
    toast('批量创建完成：成功 ' + ok + ' 台' + (fail ? '，失败 ' + fail + ' 台' : ''), fail ? 'error' : 'success');
    loadDevices();
  };
}

// 前端手机号递增（与后端 incrementPhone 规则一致：11-20 位数字，进位回退）
export function incrementPhoneJS(base: string, inc: number): string {
  if (!/^\d{11,20}$/.test(base)) return '0138000' + String(10000 + inc).slice(-5);
  const big = BigInt(base) + BigInt(inc);
  let out = big.toString();
  if (out.length > base.length) return base.slice(0, base.length - 5) + String(10000 + inc).slice(-5);
  while (out.length < base.length) out = '0' + out;
  return out;
}

// EASE-02：批量启停/删除（选中集合）
const devSelected: Record<string, boolean> = {};
export function toggleDevSelect(id: string, checked: boolean): void {
  if (checked) devSelected[id] = true;
  else delete devSelected[id];
  updateBatchBar();
}
function updateBatchBar(): void {
  const n = Object.keys(devSelected).length;
  const bar = document.getElementById('batch-bar');
  if (bar) {
    bar.style.display = n ? 'flex' : 'none';
    const label = bar.querySelector('#batch-count-label');
    if (label) label.textContent = '已选 ' + n + ' 台';
  }
}
export async function batchAction(action: string): Promise<void> {
  const ids = Object.keys(devSelected);
  if (!ids.length) {
    toast('请先勾选设备', 'error');
    return;
  }
  if (action === 'delete' && !confirm('确认删除选中的 ' + ids.length + ' 台设备？')) return;
  try {
    const r = await _fetch(API + '/devices/batch/' + action, { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify({ ids: ids }) });
    const d = (await r.json()) as { started?: number; stopped?: number; deleted?: number };
    toast('批量操作完成：成功 ' + (d.started || d.stopped || d.deleted || 0) + ' 台', 'success');
    Object.keys(devSelected).forEach((k) => delete devSelected[k]);
    loadDevices();
  } catch (e) {
    toast('批量操作失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export function getDefaultTarget(): string {
  try {
    const v = localStorage.getItem('jt_default_target');
    if (v) return v;
  } catch {
    /* 忽略 */
  }
  return '127.0.0.1:7611';
}
export function getDefaultInterval(): number {
  try {
    return parseInt(localStorage.getItem('jt_default_interval') || '') || 30;
  } catch {
    return 30;
  }
}
export function getDefaultHeartbeat(): number {
  try {
    return parseInt(localStorage.getItem('jt_default_heartbeat') || '') || 60;
  } catch {
    return 60;
  }
}

export function filterDevices(devs: DeviceRow[]): DeviceRow[] {
  const kw = (window as unknown as { DEV_SEARCH: string }).DEV_SEARCH;
  if (!kw) return devs;
  const k = kw.toLowerCase();
  return devs.filter((d) =>
    (d.id || '').toLowerCase().indexOf(k) >= 0 || (d.phone || '').indexOf(k) >= 0 ||
    (d.plate || '').indexOf(k) >= 0 || (d.protocol || '').indexOf(k) >= 0,
  );
}

export function renderDevices(): void {
  loadKnownTargets().then(() => {
    const page = document.getElementById('page-devices');
    if (!page) return;
    page.innerHTML =
      '<h2 class="page-title">设备管理</h2>' +
      '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 创建设备：填写终端手机号和目标平台地址；没有平台可到「仪表盘」点击「一键体验完整闭环」<br>2. 批量模拟多台车：点击「批量生成」，起始手机号自动递增<br>3. 启动设备：设备会自动连接目标平台并发送注册、鉴权、心跳、位置上报<br>4. 启动后可到「消息监控」页面查看实时报文交互</div></div></div></div>' +
      targetDatalist() +
      '<div class="grid-2"><div class="card"><h3>' + icon('plus') + '创建设备</h3>' +
      '<div class="form-group"><label>设备ID <span style="color:var(--text-dim);text-transform:none;font-weight:400">（留空自动用手机号）</span></label><input type="text" id="dev-id" placeholder="自动生成"></div>' +
      '<div class="grid-2"><div class="form-group"><label>协议类型</label><select id="dev-protocol">' + pO() + '</select></div><div class="form-group"><label>终端手机号 <span style="color:var(--danger);text-transform:none">*</span></label><input type="text" id="dev-phone" value="013800001234" placeholder="12位数字"></div></div>' +
      '<div class="grid-2"><div class="form-group"><label>车牌号</label><input type="text" id="dev-plate" value="京A12345"></div><div class="form-group" style="display:flex;gap:6px;align-items:flex-end"><div style="flex:1"><label>目标地址（平台监听地址）</label><input type="text" id="dev-target" value="' + escH(getDefaultTarget()) + '" list="known-targets" placeholder="如 127.0.0.1:7611"></div><button class="btn btn-sm" onclick="testTarget(\'dev-target\')" title="TCP 握手测通">' + btnIcon('link') + '测通</button></div></div>' +
      '<div class="grid-2"><div class="form-group"><label>上报间隔(秒)</label><input type="number" id="dev-interval" value="' + getDefaultInterval() + '" min="1"></div><div class="form-group"><label>心跳间隔(秒)</label><input type="number" id="dev-heartbeat" value="' + getDefaultHeartbeat() + '" min="1"></div></div>' +
      '<button class="btn btn-primary" onclick="createDevice()">' + btnIcon('plus') + '创建设备</button> ' +
      '<button class="btn" onclick="batchCreateDevices()">' + btnIcon('bolt') + '批量生成</button>' +
      '<details style="margin-top:12px"><summary style="color:#8b92a8;font-size:12px;cursor:pointer">高级参数（VIN / ICCID / 制造商 / IMEI / 起始坐标，UX-08）</summary>' +
      '<div class="grid-2" style="margin-top:8px">' + FI('vin', 'VIN(17位，2019注册)', '') + FI('iccid', 'ICCID(20位)', '') + FI('imei', 'IMEI(15位，2019鉴权)', '') + FI('auth_code', '鉴权码', '') + '</div>' +
      '<div class="grid-2">' + NI('start_lat', '起始纬度', '39.9093') + NI('start_lon', '起始经度', '116.3974') + '</div></details>' +
      '</div>' +
      '<div class="card"><h3>' + icon('devices') + '设备列表 <button class="btn btn-sm" onclick="loadDevices()" style="margin-left:8px" id="dev-refresh-btn">' + btnIcon('refresh') + '刷新</button>' +
      '<input type="text" id="dev-search" placeholder="搜索 ID/手机号/车牌/协议" oninput="DEV_SEARCH=this.value;loadDevices()" style="margin-left:10px;padding:4px 10px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.12);border-radius:6px;color:#ddd;font-size:12px;width:180px">' +
      '</h3><div id="batch-bar" style="display:none;align-items:center;gap:8px;margin-bottom:10px;padding:8px 10px;background:rgba(79,195,247,0.08);border-radius:8px;font-size:12px"><span id="batch-count-label" style="color:var(--accent)"></span><button class="btn btn-sm btn-primary" onclick="batchAction(\'start\')">批量启动</button><button class="btn btn-sm" onclick="batchAction(\'stop\')">批量停止</button><button class="btn btn-sm btn-danger" onclick="batchAction(\'delete\')">批量删除</button></div><div id="dev-list"><p style="color:#888">加载中...</p></div></div></div>';
    // SEC-05：事件委托替代内联 onclick 字符串拼接
    const listEl = document.getElementById('dev-list')!;
    listEl.addEventListener('click', (e) => {
      const btn = (e.target as HTMLElement).closest('button[data-action]');
      if (!btn) return;
      const id = btn.getAttribute('data-id') || '';
      const action = btn.getAttribute('data-action') || '';
      if (action === 'start') startDevice(id);
      else if (action === 'stop') stopDevice(id);
      else if (action === 'detail') showDeviceDetail(id);
      else if (action === 'delete') confirmDelDevice(id);
    });
    loadDevices();
    window.devTimer = setInterval(loadDevices, 5000);
  });
}

export async function createDevice(): Promise<void> {
  const cfg: Record<string, string | number> = {
    id: (document.getElementById('dev-id') as HTMLInputElement).value,
    protocol: (document.getElementById('dev-protocol') as HTMLSelectElement).value,
    phone: (document.getElementById('dev-phone') as HTMLInputElement).value,
    plate: (document.getElementById('dev-plate') as HTMLInputElement).value,
    target_addr: (document.getElementById('dev-target') as HTMLInputElement).value,
    location_interval: parseInt((document.getElementById('dev-interval') as HTMLInputElement).value) || 30,
    heartbeat_interval: parseInt((document.getElementById('dev-heartbeat') as HTMLInputElement).value) || 60,
  };
  // UX-08：高级参数（存在即提交）
  const adv: Record<string, string> = { vin: 'vin', iccid: 'iccid', imei: 'imei', auth_code: 'auth_code' };
  Object.keys(adv).forEach((k) => {
    const el = document.getElementById('f-' + adv[k]) as HTMLInputElement | null;
    if (el && el.value.trim()) cfg[k] = el.value.trim();
  });
  ['start_lat', 'start_lon'].forEach((k) => {
    const el = document.getElementById('f-' + k) as HTMLInputElement | null;
    if (el && parseFloat(el.value)) cfg[k] = parseFloat(el.value);
  });
  if (!cfg.phone) {
    toast('请填写终端手机号', 'error');
    return;
  }
  if (cfg.vin && !/^[A-HJ-NPR-Z0-9]{17}$/i.test(String(cfg.vin))) {
    toast('VIN 必须为 17 位（不含 I/O/Q）', 'error');
    return;
  }
  // T6：不支持设备仿真的协议提前提示（能力见 README 矩阵）
  if (!SIMULATABLE_PROTOCOLS[String(cfg.protocol)]) {
    toast('「' + cfg.protocol + '」暂不支持设备仿真（仅报文工坊/合规检查可用），请选择 jt808 / jt809 / gbt32960', 'warning');
    return;
  }
  try {
    const r = await _fetch(API + '/devices', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify(cfg) });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast('设备创建成功', 'success');
      loadDevices();
    } else toast('创建失败: ' + (d.error || '未知错误'), 'error');
  } catch (e) {
    toast('请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function loadDevices(): Promise<void> {
  try {
    const r = await _fetch(API + '/devices');
    const d = (await r.json()) as { devices?: DeviceRow[] };
    const list = document.getElementById('dev-list');
    if (!list) return;
    const devs = filterDevices(d.devices || []);
    if (devs.length === 0) {
      list.innerHTML = '<div class="empty-state">' + icon('empty', 'empty-icon') + '<p>' + ((window as unknown as { DEV_SEARCH: string }).DEV_SEARCH ? '无匹配设备' : '暂无设备，请在左侧创建') + '</p></div>';
      return;
    }
    let h = '<table><thead><tr><th style="width:28px"><input type="checkbox" onchange="toggleSelectAll(this)"></th><th>ID</th><th>协议</th><th>手机号</th><th>车牌</th><th>目标地址</th><th>上报间隔</th><th>状态</th><th>操作</th></tr></thead><tbody>';
    devs.forEach((dev) => {
      const isOnline = dev.state === 'online';
      const isConnecting = dev.state === 'connecting';
      const escId = escH(dev.id || '');
      const btnStart = (isOnline || isConnecting)
        ? '<button class="btn btn-sm" disabled>' + (isConnecting ? '连接中' : '已启动') + '</button>'
        : '<button class="btn btn-sm btn-primary" data-action="start" data-id="' + escId + '">' + btnIcon('play') + '启动</button>';
      const btnStop = (isOnline || isConnecting)
        ? '<button class="btn btn-sm btn-danger" data-action="stop" data-id="' + escId + '">' + btnIcon('stop') + '停止</button>'
        : '<button class="btn btn-sm" disabled>已停止</button>';
      const btnDetail = '<button class="btn btn-sm" data-action="detail" data-id="' + escId + '" title="查看详情">' + btnIcon('eye') + '</button>';
      const btnDel = '<button class="btn btn-sm btn-danger" data-action="delete" data-id="' + escId + '" title="删除">' + btnIcon('trash') + '</button>';
      const checked = (dev.id && devSelected[dev.id]) ? ' checked' : '';
      h += '<tr><td><input type="checkbox" onchange="toggleDevSelect(\'' + escId + '\',this.checked)"' + checked + '></td><td>' + escId + '</td><td>' + escH(dev.protocol || '') + '</td><td>' + escH(dev.phone || '') + '</td><td>' + escH(dev.plate || '') + '</td><td style="font-size:12px;color:#8b92a8">' + escH(dev.target || '-') + '</td><td>' + (dev.interval || 30) + 's</td><td>' + stateBadge(dev.state) + '</td><td style="white-space:nowrap">' + btnStart + ' ' + btnStop + ' ' + btnDetail + ' ' + btnDel + '</td></tr>';
    });
    h += '</tbody></table>';
    list.innerHTML = h;
  } catch {
    const el = document.getElementById('dev-list');
    if (el) el.innerHTML = '<p style="color:#ef5350">加载失败</p>';
  }
}

export function toggleSelectAll(cb: HTMLInputElement): void {
  document.querySelectorAll<HTMLInputElement>('#dev-list tbody input[type=checkbox]').forEach((el) => {
    el.checked = cb.checked;
    const id = el.getAttribute('onchange')?.match(/'([^']*)'/);
    if (id) toggleDevSelect(id[1], cb.checked);
  });
}

export function confirmDelDevice(id: string): void {
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };
  const body = document.createElement('div');
  body.className = 'modal-content';
  body.style.maxWidth = '400px';
  body.innerHTML = '<div class="modal-header"><h3>' + icon('warning') + '确认删除</h3></div><div class="modal-body"><p style="color:#ccc;font-size:14px">确定要删除设备 <b style="color:var(--accent)"></b> 吗？此操作不可撤销。</p></div><div class="modal-footer"><button class="btn">取消</button> <button class="btn btn-danger">确认删除</button></div>';
  body.querySelector('.modal-body b')!.textContent = id; // SEC-05：textContent 注入
  body.querySelector<HTMLElement>('.btn')!.onclick = () => {
    overlay.remove();
  };
  body.querySelector<HTMLElement>('.btn-danger')!.onclick = () => {
    delDevice(id);
    overlay.remove();
  };
  overlay.appendChild(body);
  document.body.appendChild(overlay);
}

export async function showDeviceDetail(id: string): Promise<void> {
  try {
    const r = await _fetch(API + '/devices/' + encodeURIComponent(id));
    const d = (await r.json()) as DeviceDetail;
    const overlay = document.createElement('div');
    overlay.className = 'modal-overlay';
    overlay.onclick = (e) => {
      if (e.target === overlay) overlay.remove();
    };
    let html = '<div class="modal-content"><div class="modal-header"><h3>' + icon('devices') + '设备详情 - ' + escH(id) + '</h3><button class="btn btn-sm" onclick="this.closest(\'.modal-overlay\').remove()">' + btnIcon('close') + '</button></div>';
    const cfg = d.config || {};
    html += '<div class="modal-body">';
    html += '<div class="detail-row"><span class="detail-label">设备ID</span><span class="detail-value">' + escH(d.id || '') + '</span></div>';
    html += '<div class="detail-row"><span class="detail-label">协议</span><span class="detail-value">' + escH(d.protocol || '') + '</span></div>';
    html += '<div class="detail-row"><span class="detail-label">手机号</span><span class="detail-value">' + escH(d.phone || '') + '</span></div>';
    html += '<div class="detail-row"><span class="detail-label">车牌号</span><span class="detail-value">' + escH(d.plate || '') + '</span></div>';
    html += '<div class="detail-row"><span class="detail-label">目标地址</span><span class="detail-value">' + escH(d.target || '') + '</span></div>';
    html += '<div class="detail-row"><span class="detail-label">状态</span><span class="detail-value">' + stateBadge(d.state) + '</span></div>';
    if (cfg.manufacturer) html += '<div class="detail-row"><span class="detail-label">制造商</span><span class="detail-value">' + escH(cfg.manufacturer) + '</span></div>';
    if (cfg.terminal_model) html += '<div class="detail-row"><span class="detail-label">终端型号</span><span class="detail-value">' + escH(cfg.terminal_model) + '</span></div>';
    if (cfg.terminal_id) html += '<div class="detail-row"><span class="detail-label">终端ID</span><span class="detail-value">' + escH(cfg.terminal_id) + '</span></div>';
    if (cfg.auth_code) html += '<div class="detail-row"><span class="detail-label">鉴权码</span><span class="detail-value">' + escH(cfg.auth_code) + '</span></div>';
    if (cfg.heartbeat_interval) html += '<div class="detail-row"><span class="detail-label">心跳间隔</span><span class="detail-value">' + cfg.heartbeat_interval + '秒</span></div>';
    if (cfg.location_interval) html += '<div class="detail-row"><span class="detail-label">位置上报间隔</span><span class="detail-value">' + cfg.location_interval + '秒</span></div>';
    html += '</div>';
    html += '<div class="modal-footer"><button class="btn btn-primary" onclick="this.closest(\'.modal-overlay\').remove()">关闭</button></div>';
    overlay.innerHTML = html + '</div>';
    document.body.appendChild(overlay);
  } catch (e) {
    toast('获取详情失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function startDevice(id: string): Promise<void> {
  try {
    const r = await _fetch(API + '/devices/' + encodeURIComponent(id) + '/start', { method: 'POST' });
    const d = (await r.json()) as StartResp;
    if (d.success) {
      toast(d.message || '设备已启动', 'success');
    } else {
      if (d.error_type === 'connection_failed') {
        toast('无法连接到目标平台', 'error');
        showConnectionHelp(id);
      } else {
        toast(d.error || '启动失败', 'error');
      }
    }
    loadDevices();
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
}

export async function stopDevice(id: string): Promise<void> {
  try {
    const r = await _fetch(API + '/devices/' + encodeURIComponent(id) + '/stop', { method: 'POST' });
    const d = (await r.json()) as SimpleResp;
    if (d.success) toast('设备已停止', 'success');
    else toast(d.error || '停止失败', 'error');
    loadDevices();
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
}

export async function delDevice(id: string): Promise<void> {
  try {
    const r = await _fetch(API + '/devices/' + encodeURIComponent(id), { method: 'DELETE' });
    const d = (await r.json()) as SimpleResp;
    if (d.success) toast('设备已删除', 'success');
    else toast(d.error || '删除失败', 'error');
    loadDevices();
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
}

export function showConnectionHelp(id: string): void {
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };
  overlay.innerHTML = '<div class="modal-content"><div class="modal-header"><h3>' + icon('info') + '连接失败 - 排查指南</h3><button class="btn btn-sm" onclick="this.closest(\'.modal-overlay\').remove()">' + btnIcon('close') + '</button></div><div class="modal-body"><div style="padding:14px;background:var(--danger-bg);border-radius:var(--radius-sm);border-left:3px solid var(--danger);margin-bottom:16px"><p style="color:var(--danger);font-size:13px;margin:0">设备无法连接到目标平台，请按以下步骤排查：</p></div><ol style="color:#ccc;font-size:13px;line-height:2;padding-left:20px"><li><b>想先跑通流程？</b> 到「仪表盘」点击「一键体验完整闭环」，内置演示平台即刻可用，无需外部环境</li><li><b>检查目标平台是否已启动</b> - 确认目标平台正在运行并监听对应端口</li><li><b>检查端口是否正确</b> - 常见端口 7611（JT/T 808），可用旁边「测通」按钮快速验证</li><li><b>检查防火墙设置</b> - 确保防火墙未阻止该端口</li></ol><p style="color:#8b92a8;font-size:12px;margin-top:12px">设备ID: ' + escH(id) + '</p></div><div class="modal-footer"><button class="btn btn-primary" onclick="this.closest(\'.modal-overlay\').remove()">我知道了</button></div></div>';
  document.body.appendChild(overlay);
}

// ==================== 消息监控 ====================

let monitorPaused = false;
let monitorReconnectTimer: number | null = null;
export const MONITOR_SAMPLES: Record<string, string> = {
  jt808: '7E0200001C013800001234000100000000000000000260F7B406F015581388003C00B4260923142409BC7E',
  jt809: '23235C003100000000000000000000000000005B000000000000000000000000000000000000004F',
  gbt32960: '232301FE4C534A413132333435363738393031323301000728010101010101010001E240F100010028',
};

export function renderMonitor(): void {
  const page = document.getElementById('page-monitor');
  if (!page) return;
  page.innerHTML =
    '<h2 class="page-title">消息监控</h2>' +
    '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 选择要监控的设备，点击「开始监控」（最多保留最新 ' + window.MONITOR_LIMIT + ' 条）<br>2. [UP] 表示终端上报消息，[DOWN] 表示平台下发消息<br>3. 支持暂停滚屏、方向/关键字筛选、点击报文查看解析详情、导出抓包日志<br>4. 连接断开会自动重连（EASE-04）</div></div></div></div>' +
    '<div class="card"><div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap"><div class="form-group" style="flex:1;min-width:180px"><label>监控设备</label><select id="monitor-device"><option value="">全部设备</option></select></div>' +
    '<button class="btn btn-primary" id="monitor-start-btn" onclick="startMonitor()">' + btnIcon('play') + '开始监控</button><button class="btn btn-danger hidden" id="monitor-stop-btn" onclick="stopMonitor()">' + btnIcon('stop') + '停止监控</button>' +
    '<button class="btn btn-sm" id="monitor-pause-btn" onclick="toggleMonitorPause()">暂停滚屏</button>' +
    '<select id="monitor-dir-filter" onchange="monitorFilterDir=this.value;renderMonitorList()" style="padding:5px 8px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.12);border-radius:6px;color:#ddd;font-size:12px"><option value="">全部方向</option><option value="up">仅上行</option><option value="down">仅下行</option></select>' +
    '<input type="text" id="monitor-kw" placeholder="关键字过滤（ID/手机号/hex）" oninput="monitorFilterKW=this.value.toLowerCase();renderMonitorList()" style="padding:5px 8px;background:rgba(255,255,255,0.06);border:1px solid rgba(255,255,255,0.12);border-radius:6px;color:#ddd;font-size:12px;width:170px">' +
    '<button class="btn btn-sm" onclick="clearMonitor()">清空</button><button class="btn btn-sm" onclick="exportMonitor()">导出JSON</button>' +
    '<span id="monitor-count" style="color:var(--text-muted);font-size:13px;margin-left:auto">共 0 条</span></div>' +
    '<div id="monitor-list" style="margin-top:16px;max-height:600px;overflow-y:auto;font-family:Consolas,monospace;font-size:12px">' +
    '<p style="color:#888;padding:20px;text-align:center">点击「开始监控」查看实时报文</p></div></div>';
  loadMonitorDevices();
}

export async function loadMonitorDevices(): Promise<void> {
  try {
    const r = await _fetch(API + '/devices');
    const d = (await r.json()) as { devices?: DeviceRow[] };
    const sel = document.getElementById('monitor-device') as HTMLSelectElement | null;
    if (!sel) return;
    (d.devices || []).forEach((dev) => {
      const o = document.createElement('option');
      o.value = dev.id || '';
      o.textContent = (dev.id || '') + ' (' + (dev.protocol || '') + ')';
      sel.appendChild(o);
    });
  } catch {
    /* 忽略 */
  }
}

export function toggleMonitorPause(): void {
  monitorPaused = !monitorPaused;
  const btn = document.getElementById('monitor-pause-btn');
  if (btn) btn.textContent = monitorPaused ? '恢复滚屏' : '暂停滚屏';
}

export function renderMonitorList(): void {
  const list = document.getElementById('monitor-list');
  if (!list) return;
  list.innerHTML = '';
  let shown = 0;
  (window.monitorMsgs as MonitorMsg[]).forEach((msg) => {
    if (!monitorMsgMatch(msg)) return;
    list.appendChild(buildMonitorRow(msg));
    shown++;
  });
  list.scrollTop = list.scrollHeight;
  const c = document.getElementById('monitor-count');
  if (c) c.textContent = '共 ' + shown + ' 条';
}

export function monitorMsgMatch(msg: MonitorMsg): boolean {
  const dir = (window as unknown as { monitorFilterDir: string }).monitorFilterDir;
  const kwFilter = (window as unknown as { monitorFilterKW: string }).monitorFilterKW;
  if (dir && msg.direction !== dir) return false;
  if (kwFilter) {
    const hay = (String(msg.phone || '') + ' ' + (msg.msg_id || '') + ' ' + (msg.msg_name || '') + ' ' + (msg.hex || '')).toLowerCase();
    if (hay.indexOf(kwFilter) < 0) return false;
  }
  return true;
}

export function exportMonitor(): void {
  const data = (window.monitorMsgs as MonitorMsg[]).filter(monitorMsgMatch);
  if (!data.length) {
    toast('无可导出的消息', 'error');
    return;
  }
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = 'jt-monitor-' + new Date().toISOString().replace(/[:.]/g, '-') + '.json';
  a.click();
  URL.revokeObjectURL(a.href);
  toast('已导出 ' + data.length + ' 条消息', 'success');
}

export function startMonitor(): void {
  if (window.ws) window.ws.close();
  monitorPaused = false;
  window.monitorMsgs = [];
  const list = document.getElementById('monitor-list');
  if (list) list.innerHTML = '';
  connectMonitorWS(false);
}

export function connectMonitorWS(isReconnect: boolean): void {
  const devSel = document.getElementById('monitor-device') as HTMLSelectElement | null;
  const dev = devSel ? devSel.value : '';
  let url = _wsUrl('/api/v1/ws/monitor');
  if (dev) url += (window.AUTH_TOKEN ? '&' : '?') + 'device=' + encodeURIComponent(dev);
  const socket = new WebSocket(url);
  window.ws = socket;
  socket.onopen = () => {
    if (monitorReconnectTimer) {
      clearTimeout(monitorReconnectTimer);
      monitorReconnectTimer = null;
    }
    toast(isReconnect ? '监控已重连' : '监控已启动', 'success');
    document.getElementById('monitor-start-btn')!.classList.add('hidden');
    document.getElementById('monitor-stop-btn')!.classList.remove('hidden');
  };
  socket.onmessage = (e: MessageEvent) => {
    let msg: MonitorMsg;
    try {
      msg = JSON.parse(e.data as string) as MonitorMsg;
    } catch {
      return; // JSON.parse 容错（UX-01）
    }
    (window.monitorMsgs as MonitorMsg[]).push(msg);
    if (window.monitorMsgs.length > window.MONITOR_LIMIT) window.monitorMsgs.shift(); // 环形缓存
    if (monitorPaused) return;
    if (!monitorMsgMatch(msg)) return;
    const list = document.getElementById('monitor-list');
    if (!list) return;
    // 超限时移除最早 DOM 节点
    const rows = list.children;
    let visible = 0;
    for (let i = 0; i < rows.length; i++) {
      if (rows[i].className === 'monitor-row') visible++;
    }
    list.appendChild(buildMonitorRow(msg));
    if (visible > window.MONITOR_LIMIT) {
      for (let j = 0; j < rows.length; j++) {
        if (rows[j].className === 'monitor-row') {
          rows[j].remove();
          break;
        }
      }
    }
    list.scrollTop = list.scrollHeight;
    const c = document.getElementById('monitor-count');
    if (c) c.textContent = '共 ' + window.monitorMsgs.length + ' 条';
  };
  socket.onclose = () => {
    document.getElementById('monitor-start-btn')!.classList.remove('hidden');
    document.getElementById('monitor-stop-btn')!.classList.add('hidden');
    if (monitorReconnectTimer) return; // 已有重连任务在等待
    // ARCH-02：自动重连（最多 10 次，间隔 3s；离开监控页时自动放弃）
    let attempts = 0;
    const iv = setInterval(() => {
      attempts++;
      if (attempts > 10 || document.querySelector('#page-monitor.hidden')) {
        clearInterval(iv);
        monitorReconnectTimer = null;
        if (attempts > 10) toast('监控已断开（自动重连失败，请手动重新开始）', 'error');
        return;
      }
      toast('监控断开，第 ' + attempts + ' 次自动重连...', 'info');
      connectMonitorWS(true);
    }, 3000);
    monitorReconnectTimer = iv;
  };
  socket.onerror = () => {
    toast('监控连接失败', 'error');
  };
}

export function stopMonitor(): void {
  if (monitorReconnectTimer) {
    clearInterval(monitorReconnectTimer);
    monitorReconnectTimer = null;
  }
  if (window.ws) {
    window.ws.close();
    window.ws = null;
  }
  toast('监控已停止', 'info');
}

export function clearMonitor(): void {
  window.monitorMsgs = [];
  const list = document.getElementById('monitor-list');
  if (list) list.innerHTML = '<p style="color:#888;padding:20px;text-align:center">已清空</p>';
  const c = document.getElementById('monitor-count');
  if (c) c.textContent = '共 0 条';
}

export function buildMonitorRow(msg: MonitorMsg): HTMLElement {
  // UX-01：显示 phone/msg_id/msg_name（Hub 下发的是 phone 而非 device_id）
  const dir = msg.direction === 'up' ? '<span style="color:#4fc3f7">[UP]</span>' : '<span style="color:#81c784">[DOWN]</span>';
  const time = escH(msg.time || '');
  const hex = (msg.hex || '').substring(0, 80);
  const div = document.createElement('div');
  div.className = 'monitor-row';
  div.style.cssText = 'padding:6px 8px;border-bottom:1px solid rgba(255,255,255,0.05);cursor:pointer';
  div.innerHTML = dir + ' <span style="color:#888">' + time + '</span> <span style="color:#ccc">' + escH(msg.phone || msg.device_id || '') + '</span> <span style="color:#aaa">' + escH(msg.protocol || '') + '</span> <span style="color:#4fc3f7">' + escH(msg.msg_id || '') + ' ' + escH(msg.msg_name || '') + '</span> <span style="color:#66bb6a">' + escH(hex) + '</span>';
  // UX-01：点击报文弹出解析详情
  div.onclick = () => {
    if (!msg.hex) return;
    showAnalyzeModal(msg.protocol || 'jt808', msg.hex);
  };
  return div;
}

export function showAnalyzeModal(protocol: string, hex: string): void {
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };
  const content = document.createElement('div');
  content.className = 'modal-content';
  content.innerHTML = '<div class="modal-header"><h3>' + icon('search') + '报文解析详情</h3><button class="btn btn-sm" onclick="this.closest(\'.modal-overlay\').remove()">' + btnIcon('close') + '</button></div><div class="modal-body"><div id="monitor-analyze-body"><p style="color:#888">解析中...</p></div></div><div class="modal-footer"><button class="btn btn-primary" onclick="gotoPage(\'workshop\')">到工坊深入分析</button></div>';
  overlay.appendChild(content);
  document.body.appendChild(overlay);
  _fetch(API + '/workshop/analyze', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ protocol: protocol, hex: hex }) })
    .then((r) => r.json())
    .then((d: AnalyzeResp) => {
      const el = content.querySelector('#monitor-analyze-body')!;
      if (d.success) {
        el.innerHTML = '<div style="margin-bottom:8px"><span style="color:#888;font-size:13px">消息ID: </span><span style="color:#4fc3f7">' + escH(d.msg_id) + '</span> <span style="color:#888;margin-left:12px;font-size:13px">名称: </span><span style="color:#66bb6a">' + escH(d.msg_name) + '</span></div><pre class="result-pre">' + escH(JSON.stringify(d.parsed, null, 2)) + '</pre>';
      } else {
        el.innerHTML = '<p style="color:#ef5350">' + escH(d.error || '解析失败') + '</p>';
      }
    })
    .catch((e: unknown) => {
      toast('解析失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
    });
}

// ==================== 压力测试 ====================

export function renderStress(): void {
  loadKnownTargets().then(() => {
    const page = document.getElementById('page-stress');
    if (!page) return;
    page.innerHTML =
      '<h2 class="page-title">压力测试</h2>' +
      '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 选择预设档位或手动设置设备数量/时长<br>2. 填写目标平台地址，建议先「测通」<br>3. 点击「开始压测」，运行中可实时查看 QPS/延迟并随时停止<br>4. 高于 2000 台并发会对目标平台产生显著压力，请确认环境</div></div></div></div>' +
      targetDatalist() +
      '<div class="grid-2"><div class="card"><h3>' + icon('bolt') + '压测配置</h3>' +
      '<div style="display:flex;gap:8px;margin-bottom:12px;flex-wrap:wrap">' +
      '<button class="btn btn-sm" onclick="stressPreset(10,30,10)">快速冒烟（10台·30s）</button>' +
      '<button class="btn btn-sm" onclick="stressPreset(100,120,20)">日常联调（100台·2min）</button>' +
      '<button class="btn btn-sm" onclick="stressPreset(1000,300,20)">高并发压测（1000台·5min）</button></div>' +
      '<div class="grid-2"><div class="form-group"><label>设备数量（≤10000）</label><input type="number" id="stress-count" value="10" min="1" max="10000"></div><div class="form-group"><label>测试时长(秒，≤3600)</label><input type="number" id="stress-duration" value="60" min="1" max="3600"></div></div>' +
      '<div class="grid-2"><div class="form-group" style="display:flex;gap:6px;align-items:flex-end"><div style="flex:1"><label>目标地址</label><input type="text" id="stress-target" value="' + escH(getDefaultTarget()) + '" list="known-targets"></div><button class="btn btn-sm" onclick="testTarget(\'stress-target\')">' + btnIcon('link') + '测通</button></div>' +
      '<div class="form-group"><label>协议</label><select id="stress-protocol">' + pO() + '</select></div></div>' +
      '<div id="stress-estimate" style="color:#8b92a8;font-size:12px;margin-bottom:10px"></div>' +
      '<button class="btn btn-primary" id="stress-start-btn" onclick="startStress()">' + btnIcon('bolt') + '开始压测</button> ' +
      '<button class="btn btn-danger" id="stress-stop-btn" onclick="stopStress()">' + btnIcon('stop') + '停止压测</button></div>' +
      '<div class="card"><h3>' + icon('chart') + '压测结果</h3><div id="stress-result"><p style="color:#888">尚未开始压测</p></div></div></div>';
    updateStressEstimate();
    (document.getElementById('stress-count') as HTMLInputElement).addEventListener('input', updateStressEstimate);
    (document.getElementById('stress-duration') as HTMLInputElement).addEventListener('input', updateStressEstimate);
    updateStressStatus(); // UX-04：进入页面恢复运行状态
    window.stressTimer = setInterval(updateStressStatus, 2000);
  });
}

// EASE-07：预设档位
export function stressPreset(count: number, dur: number, _interval: number): void {
  (document.getElementById('stress-count') as HTMLInputElement).value = String(count);
  (document.getElementById('stress-duration') as HTMLInputElement).value = String(dur);
  updateStressEstimate();
  toast('已套用预设档位', 'info');
}

// EASE-07：实时风险预估
export function updateStressEstimate(): void {
  const el = document.getElementById('stress-estimate');
  if (!el) return;
  const count = parseInt((document.getElementById('stress-count') as HTMLInputElement).value) || 0;
  const dur = parseInt((document.getElementById('stress-duration') as HTMLInputElement).value) || 0;
  const qps = count / 30; // 默认 30s 上报间隔
  const est = qps * dur;
  const warn = count > 2000 ? '<span style="color:#ef5350;font-weight:600">⚠ 高并发：将建立 ' + count + ' 条 TCP 连接，确认目标环境可承受！</span>' : '';
  el.innerHTML = '预计每秒消息数 ≈ ' + qps.toFixed(1) + ' · 预计总消息 ≈ ' + Math.round(est).toLocaleString() + ' · TCP 连接数 = ' + count + ' ' + warn;
}

export async function startStress(): Promise<void> {
  const cfg = {
    device_count: parseInt((document.getElementById('stress-count') as HTMLInputElement).value) || 10,
    duration: parseInt((document.getElementById('stress-duration') as HTMLInputElement).value) || 60,
    target_addr: (document.getElementById('stress-target') as HTMLInputElement).value,
    protocol: (document.getElementById('stress-protocol') as HTMLSelectElement).value,
  };
  const btn = document.getElementById('stress-start-btn') as HTMLButtonElement;
  btn.disabled = true;
  btn.textContent = '压测中...';
  try {
    const r = await _fetch(API + '/stress/run', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify(cfg) });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast(d.message || '压测已启动', 'success');
      if (!window.stressTimer) window.stressTimer = setInterval(updateStressStatus, 2000);
      updateStressStatus();
    } else {
      toast(d.error || '压测失败', 'error');
      btn.disabled = false;
      btn.innerHTML = btnIcon('bolt') + '开始压测';
    }
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
    btn.disabled = false;
    btn.innerHTML = btnIcon('bolt') + '开始压测';
  }
}

export async function stopStress(): Promise<void> {
  try {
    const r = await _fetch(API + '/stress/stop', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: '{}' });
    const d = (await r.json()) as SimpleResp;
    toast(d.message || d.error || '已发送停止指令', d.success ? 'success' : 'error');
    updateStressStatus();
  } catch (e) {
    toast('停止请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function updateStressStatus(): Promise<void> {
  try {
    const r = await _fetch(API + '/stress/status');
    const d = (await r.json()) as StressStatusResp;
    const el = document.getElementById('stress-result');
    if (!el) return;
    const btn = document.getElementById('stress-start-btn') as HTMLButtonElement | null;
    const stopBtn = document.getElementById('stress-stop-btn');
    if (d.running) {
      if (btn) {
        btn.disabled = true;
        btn.textContent = '压测中...';
      }
      if (stopBtn) stopBtn.classList.remove('hidden');
      const res = d.result || {};
      el.innerHTML = '<div style="text-align:center;padding:8px"><span class="dot" style="background:#4caf50;animation:pulse 1.5s infinite;display:inline-block;margin-right:8px"></span><span style="color:#4caf50">压测运行中...</span></div>' +
        '<div class="grid-2">' +
        '<div class="stat-item"><div class="stat-label">在线设备</div><div class="stat-value">' + (res.online_devices || 0) + ' / ' + (res.total_devices || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">总消息数</div><div class="stat-value">' + (res.total_messages || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">消息速率</div><div class="stat-value">' + (res.avg_msg_rate || 0).toFixed(1) + ' msg/s</div></div>' +
        '<div class="stat-item"><div class="stat-label">错误数</div><div class="stat-value" style="color:#ef5350">' + (res.error_count || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">平均建连延迟</div><div class="stat-value">' + (res.avg_latency || 0).toFixed(1) + ' ms</div></div>' +
        '<div class="stat-item"><div class="stat-label">已运行</div><div class="stat-value">' + (res.duration || 0) + 's</div></div>' +
        '</div>';
    } else {
      if (window.stressTimer) {
        clearInterval(window.stressTimer);
        window.stressTimer = null;
      }
      if (btn) {
        btn.disabled = false;
        btn.innerHTML = btnIcon('bolt') + '开始压测';
      }
      if (stopBtn) stopBtn.classList.add('hidden');
      const res = d.result || {};
      if (res.start_time) {
        el.innerHTML = '<div class="grid-2">' +
          '<div class="stat-item"><div class="stat-label">总设备数</div><div class="stat-value">' + (res.total_devices || 0) + '</div></div>' +
          '<div class="stat-item"><div class="stat-label">在线设备</div><div class="stat-value">' + (res.online_devices || 0) + '</div></div>' +
          '<div class="stat-item"><div class="stat-label">总消息数</div><div class="stat-value">' + (res.total_messages || 0) + '</div></div>' +
          '<div class="stat-item"><div class="stat-label">错误数</div><div class="stat-value" style="color:#ef5350">' + (res.error_count || 0) + '</div></div>' +
          '<div class="stat-item"><div class="stat-label">平均速率</div><div class="stat-value">' + (res.avg_msg_rate || 0).toFixed(1) + ' msg/s</div></div>' +
          '<div class="stat-item"><div class="stat-label">平均建连延迟</div><div class="stat-value">' + (res.avg_latency || 0).toFixed(1) + ' ms</div></div>' +
          '</div>';
      } else {
        el.innerHTML = '<p style="color:#888">尚未开始压测</p>';
      }
    }
  } catch {
    /* 忽略 */
  }
}

// ==================== 场景模拟 ====================

export function renderScenario(): void {
  loadKnownTargets().then(() => {
    const page = document.getElementById('page-scenario');
    if (!page) return;
    page.innerHTML =
      '<h2 class="page-title">场景模拟</h2>' +
      '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 选择预设场景（如车辆上线、超速报警等）<br>2. 填写目标平台地址（可先「测通」）<br>3. 点击「开始模拟」，系统会按场景脚本真实发送注册/鉴权/心跳/位置报文<br>4. 可在「消息监控」页面查看实时报文交互</div></div></div></div>' +
      '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--warning)">' + icon('link', 'card-icon') + '</div><div><div style="color:var(--warning);font-size:13px;font-weight:600;margin-bottom:6px">外部平台联调</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">如需与外部平台联调测试：<br>1. 启动目标平台并确认监听端口（常见 7611）<br>2. 在下方填写平台地址，点击「测通」验证连通性<br>3. 开始模拟后，场景步骤会真实发送协议报文并等待平台应答<br>4. 没有现成平台？到「仪表盘」点击「一键体验完整闭环」</div></div></div></div>' +
      targetDatalist() +
      '<div class="grid-2"><div class="card"><h3>' + icon('scenario') + '场景选择</h3>' +
      '<div class="form-group"><label>预设场景</label><select id="scenario-name"><option value="vehicle_online">终端上线流程</option><option value="overspeed_alarm">超速报警</option><option value="fatigue_drive">疲劳驾驶</option><option value="emergency_alarm">紧急报警</option><option value="offline_reconnect">离线重连</option></select></div>' +
      '<div class="form-group" style="display:flex;gap:6px;align-items:flex-end"><div style="flex:1"><label>目标地址</label><input type="text" id="scenario-target" value="' + escH(getDefaultTarget()) + '" list="known-targets"></div><button class="btn btn-sm" onclick="testTarget(\'scenario-target\')">' + btnIcon('link') + '测通</button></div>' +
      '<button class="btn btn-primary" id="scenario-start-btn" onclick="runScenario()">' + btnIcon('play') + '开始模拟</button>' +
      '<button class="btn btn-danger hidden" id="scenario-stop-btn" onclick="stopScenario()">' + btnIcon('stop') + '停止模拟</button></div>' +
      '<div class="card"><h3>' + icon('chart') + '场景状态</h3><div id="scenario-status"><p style="color:#888">加载中...</p></div></div></div>';
    updateScenarioStatus(); // UX-02：进入页面即拉取运行状态
    window.scenarioTimer = setInterval(updateScenarioStatus, 2000);
  });
}

export async function runScenario(): Promise<void> {
  const cfg = {
    name: (document.getElementById('scenario-name') as HTMLSelectElement).value,
    target: (document.getElementById('scenario-target') as HTMLInputElement).value,
  };
  try {
    const body = JSON.stringify(cfg);
    const r = await _fetch(API + '/scenarios/run', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: body });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast('场景已启动', 'success');
      document.getElementById('scenario-start-btn')!.classList.add('hidden');
      document.getElementById('scenario-stop-btn')!.classList.remove('hidden');
      window.scenarioTimer = setInterval(updateScenarioStatus, 2000);
    } else {
      toast(d.error || '启动失败', 'error');
    }
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
}

export async function stopScenario(): Promise<void> {
  try {
    const r = await _fetch(API + '/scenarios/stop', { method: 'POST' });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast('场景已停止', 'success');
    } else {
      toast(d.error || '停止失败', 'error');
    }
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
  document.getElementById('scenario-start-btn')!.classList.remove('hidden');
  document.getElementById('scenario-stop-btn')!.classList.add('hidden');
  if (window.scenarioTimer) {
    clearInterval(window.scenarioTimer);
    window.scenarioTimer = null;
  }
}

export async function updateScenarioStatus(): Promise<void> {
  try {
    const r = await _fetch(API + '/scenarios/status');
    const d = (await r.json()) as ScenarioStatusResp;
    const el = document.getElementById('scenario-status');
    if (!el) return;
    if (d.running) {
      el.innerHTML = '<div style="display:flex;align-items:center;gap:8px;margin-bottom:12px"><span class="dot" style="background:#4caf50;animation:pulse 1.5s infinite"></span><span style="color:#4caf50;font-weight:600">运行中</span><span style="color:#888">' + escH(d.scenario_name || '') + '</span></div>';
      if (d.progress_percent !== undefined) {
        el.innerHTML += '<div style="background:rgba(255,255,255,0.05);border-radius:4px;height:8px;overflow:hidden;margin-bottom:8px"><div style="background:var(--accent);height:100%;width:' + d.progress_percent + '%;transition:width 0.3s"></div></div><p style="color:#888;font-size:12px;margin:0">进度 ' + d.progress_percent + '%</p>';
      }
      if (d.current_step !== undefined && d.total_steps !== undefined) {
        el.innerHTML += '<p style="color:#888;font-size:13px">步骤: ' + (d.current_step + 1) + ' / ' + d.total_steps + '（1-based，与进度条一致）</p>';
      }
    } else {
      el.innerHTML = '<p style="color:#888">未运行</p>';
      document.getElementById('scenario-start-btn')!.classList.remove('hidden');
      document.getElementById('scenario-stop-btn')!.classList.add('hidden');
      if (window.scenarioTimer) {
        clearInterval(window.scenarioTimer);
        window.scenarioTimer = null;
      }
    }
  } catch {
    /* 忽略 */
  }
}

// ==================== 轨迹回放 ====================

let trajRoutes: TrajRoute[] = [];
let trajSessions: TrajSession[] = [];
const TRAJ808 = ['jt808', 'jt1078', 'jt905', 'jt1045', 'jt1253'];

export function renderTrajectory(): void {
  const page = document.getElementById('page-trajectory');
  if (!page) return;
  page.innerHTML =
    '<h2 class="page-title">轨迹回放</h2>' +
    '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 上传轨迹文件：支持 GPX（&lt;trkpt&gt;）或文本格式（每行：<code style="color:var(--accent)">纬度,经度[,速度km/h][,时间]</code>，时间支持秒偏移 / HH:MM:SS / 日期时间，# 开头为注释）<br>2. 在「设备管理」创建并<b style="color:var(--warning)">启动</b>一台 JT808 系协议设备（轨迹回放按上报间隔自动发送 0x0200 位置报文）<br>3. 选择设备与轨迹，配置上报间隔、回放模式、循环后点击「开始回放」<br>4. 在「消息监控」页面实时查看 0x0200 报文中动态变化的经纬度、速度、方向</div></div></div></div>' +
    '<div class="grid-2">' +
    '<div class="card"><h3>' + icon('save') + '轨迹文件</h3>' +
    '<div class="form-group"><label>选择或拖入文件（.gpx / .txt / .csv，≤20MB）</label><input type="file" id="traj-file" accept=".gpx,.txt,.csv,text/plain,application/gpx+xml" style="width:100%"></div>' +
    '<div id="traj-dropzone" style="border:1px dashed rgba(255,255,255,0.2);border-radius:8px;padding:18px;text-align:center;color:#8b92a8;font-size:12px;margin-bottom:6px;cursor:pointer">将 GPX / TXT 轨迹文件拖到这里即可快速上传</div>' +
    '<div class="form-group"><label>轨迹名称 <span style="color:var(--text-dim);text-transform:none;font-weight:400">（留空用文件名）</span></label><input type="text" id="traj-name" placeholder="如：示例-北京环路"></div>' +
    '<button class="btn btn-primary" id="traj-upload-btn" onclick="uploadTraj()">' + btnIcon('save') + '上传轨迹</button>' +
    '<div style="margin-top:10px;color:var(--text-muted);font-size:12px">没有轨迹文件？下载示例：<a href="' + API + '/trajectory/samples/beijing-loop" download style="color:var(--accent)">示例-北京环路.gpx</a> · <a href="' + API + '/trajectory/samples/changan-jie" download style="color:var(--accent)">示例-长安街直线.txt</a></div>' +
    '<h3 style="margin-top:20px">' + icon('chart') + '已保存轨迹 <button class="btn btn-sm" onclick="loadTrajRoutes()" style="margin-left:8px">' + btnIcon('refresh') + '刷新</button></h3>' +
    '<div id="traj-route-list"><p style="color:#888">加载中...</p></div></div>' +
    '<div class="card"><h3>' + icon('activity') + '回放控制</h3>' +
    '<div class="grid-2"><div class="form-group"><label>绑定终端（需在线）</label><select id="traj-device"></select></div>' +
    '<div class="form-group"><label>轨迹</label><select id="traj-route" onchange="onTrajRouteChange()"></select></div></div>' +
    '<div id="traj-route-meta" style="color:#8b92a8;font-size:12px;margin:-6px 0 10px"></div>' +
    '<div class="grid-2"><div class="form-group"><label>上报间隔(秒)</label><input type="number" id="traj-interval" value="5" min="1" max="3600"></div>' +
    '<div class="form-group"><label>回放模式</label><select id="traj-mode"><option value="uniform">匀速推进（按模拟车速）</option><option value="timeline">按时间回放（需轨迹含时间）</option></select></div></div>' +
    '<div class="grid-2"><div class="form-group"><label>模拟车速(km/h) <span style="color:var(--text-dim);text-transform:none;font-weight:400">匀速模式</span></label><input type="number" id="traj-speed" value="40" min="1" max="500"></div>' +
    '<div class="form-group"><label>时间倍速 <span style="color:var(--text-dim);text-transform:none;font-weight:400">时间模式</span></label><input type="number" id="traj-factor" value="1" min="0.1" step="0.1"></div></div>' +
    '<div class="form-group"><label style="display:flex;align-items:center;gap:8px;cursor:pointer"><input type="checkbox" id="traj-loop" checked> 循环回放（到终点后回到起点继续）</label></div>' +
    '<button class="btn btn-primary" id="traj-start-btn" onclick="startTraj()">' + btnIcon('play') + '开始回放</button> ' +
    '<button class="btn btn-danger" onclick="stopTrajAll()">' + btnIcon('stop') + '停止全部</button></div>' +
    '</div>' +
    '<div class="card" style="margin-top:16px"><h3>' + icon('network') + '回放状态</h3><div id="traj-status"><p style="color:#888">加载中...</p></div></div>';
  loadTrajRoutes();
  loadTrajDevices();
  updateTrajStatus();
  window.trajTimer = setInterval(updateTrajStatus, 2000);
  // EASE-06：拖拽上传
  const dz = document.getElementById('traj-dropzone') as HTMLElement | null;
  if (dz) {
    dz.onclick = () => {
      const f = document.getElementById('traj-file') as HTMLInputElement | null;
      if (f) f.click();
    };
    dz.ondragover = (e: DragEvent) => {
      e.preventDefault();
      dz.style.borderColor = 'var(--accent)';
    };
    dz.ondragleave = () => {
      dz.style.borderColor = '';
    };
    dz.ondrop = (e: DragEvent) => {
      e.preventDefault();
      dz.style.borderColor = '';
      const files = e.dataTransfer?.files;
      if (files && files.length) {
        const f = document.getElementById('traj-file') as HTMLInputElement;
        f.files = files;
        uploadTraj();
      }
    };
  }
}

export async function loadTrajRoutes(): Promise<void> {
  try {
    const r = await _fetch(API + '/trajectory/routes');
    const d = (await r.json()) as { routes?: TrajRoute[] };
    trajRoutes = d.routes || [];
    const list = document.getElementById('traj-route-list');
    if (!list) return;
    if (trajRoutes.length === 0) {
      list.innerHTML = '<div class="empty-state">' + icon('empty', 'empty-icon') + '<p>暂无轨迹，请先上传</p></div>';
    } else {
      let h = '<table><thead><tr><th>名称</th><th>点数</th><th>距离</th><th>时长</th><th>格式</th><th>操作</th></tr></thead><tbody>';
      trajRoutes.forEach((rt, i) => {
        h += '<tr><td>' + escH(rt.name) + '</td><td>' + rt.point_count + '</td><td>' + (rt.total_distance_m / 1000).toFixed(2) + 'km</td><td>' + (rt.has_time ? fmtDur(rt.duration_s) : '-') + '</td><td>' + escH(rt.source || '') + '</td><td><button class="btn btn-sm btn-danger" onclick="delTrajRoute(' + i + ')">' + btnIcon('trash') + '</button></td></tr>';
      });
      list.innerHTML = h + '</tbody></table>';
    }
    fillTrajRouteSelect();
  } catch {
    const el = document.getElementById('traj-route-list');
    if (el) el.innerHTML = '<p style="color:#ef5350">加载失败</p>';
  }
}

export function fillTrajRouteSelect(): void {
  const sel = document.getElementById('traj-route') as HTMLSelectElement | null;
  if (!sel) return;
  const prev = sel.value;
  sel.innerHTML = trajRoutes.length === 0
    ? '<option value="">（请先上传轨迹）</option>'
    : trajRoutes.map((rt) => '<option value="' + escH(rt.name) + '">' + escH(rt.name) + '</option>').join('');
  if (prev && trajRoutes.some((rt) => rt.name === prev)) sel.value = prev;
  onTrajRouteChange();
}

export function onTrajRouteChange(): void {
  const sel = document.getElementById('traj-route') as HTMLSelectElement | null;
  const meta = document.getElementById('traj-route-meta');
  if (!sel || !meta) return;
  const rt = trajRoutes.find((r) => r.name === sel.value);
  const modeSel = document.getElementById('traj-mode') as HTMLSelectElement | null;
  if (modeSel) {
    const opt = modeSel.querySelector<HTMLOptionElement>('option[value=timeline]');
    if (opt) {
      opt.disabled = !rt || !rt.has_time;
    }
    if (sel.value === '' || modeSel.selectedIndex < 0) {
      modeSel.value = 'uniform';
    }
    if (opt && opt.disabled && modeSel.value === 'timeline') modeSel.value = 'uniform';
  }
  if (!rt) {
    meta.textContent = '';
    return;
  }
  meta.textContent = '共 ' + rt.point_count + ' 个点，全长 ' + (rt.total_distance_m / 1000).toFixed(2) + ' km' + (rt.has_time ? '，录制时长 ' + fmtDur(rt.duration_s) + '（可按时间回放）' : '（无时间信息，仅支持匀速推进）');
}

export async function uploadTraj(): Promise<void> {
  const input = document.getElementById('traj-file') as HTMLInputElement | null;
  if (!input || !input.files || !input.files.length) {
    toast('请选择轨迹文件', 'error');
    return;
  }
  if (input.files[0].size === 0) {
    toast('选中的文件是空的（0 字节）：请先确认文件里已保存轨迹内容再上传（可右键文件→属性查看大小），或点击下方「下载示例」获取现成轨迹文件', 'error');
    return;
  }
  const btn = document.getElementById('traj-upload-btn') as HTMLButtonElement;
  btn.disabled = true;
  try {
    const fd = new FormData();
    fd.append('file', input.files[0]);
    const name = (document.getElementById('traj-name') as HTMLInputElement).value;
    if (name) fd.append('name', name);
    const r = await _fetch(API + '/trajectory/upload', { method: 'POST', body: fd });
    const d = (await r.json()) as UploadTrajResp;
    if (d.success) {
      toast('轨迹已导入: ' + d.name + '（' + d.point_count + ' 点，' + ((d.total_distance_m || 0) / 1000).toFixed(2) + 'km）', 'success');
      input.value = '';
      (document.getElementById('traj-name') as HTMLInputElement).value = '';
      loadTrajRoutes();
    } else toast(d.error || '上传失败', 'error');
  } catch (e) {
    toast('上传失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
  btn.disabled = false;
}

export function delTrajRoute(i: number): void {
  const rt = trajRoutes[i];
  if (!rt) return;
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };
  overlay.innerHTML = '<div class="modal-content" style="max-width:400px"><div class="modal-header"><h3>' + icon('warning') + '确认删除</h3></div><div class="modal-body"><p style="color:#ccc;font-size:14px">确定要删除轨迹 <b style="color:var(--accent)">' + escH(rt.name) + '</b> 吗？此操作不可撤销。</p></div><div class="modal-footer"><button class="btn" onclick="this.closest(\'.modal-overlay\').remove()">取消</button> <button class="btn btn-danger" onclick="doDelTrajRoute(' + i + ');this.closest(\'.modal-overlay\').remove()">确认删除</button></div></div>';
  document.body.appendChild(overlay);
}

export async function doDelTrajRoute(i: number): Promise<void> {
  const rt = trajRoutes[i];
  if (!rt) return;
  try {
    const r = await _fetch(API + '/trajectory/routes/' + encodeURIComponent(rt.name), { method: 'DELETE' });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast('轨迹已删除', 'success');
      loadTrajRoutes();
    } else toast(d.error || '删除失败', 'error');
  } catch (e) {
    toast('删除失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function loadTrajDevices(): Promise<void> {
  try {
    const r = await _fetch(API + '/devices');
    const d = (await r.json()) as { devices?: DeviceRow[] };
    const devs = (d.devices || []).filter((dev) => TRAJ808.indexOf(dev.protocol || '') >= 0);
    const sel = document.getElementById('traj-device') as HTMLSelectElement | null;
    if (!sel) return;
    const prev = sel.value;
    sel.innerHTML = devs.length === 0
      ? '<option value="">（无 JT808 系设备，请先在设备管理创建）</option>'
      : devs.map((dev) => {
          const tag = dev.state === 'online' ? ' [在线]' : dev.state === 'connecting' ? ' [连接中]' : ' [离线]';
          return '<option value="' + escH(dev.id || '') + '">' + escH(dev.id || '') + '（' + escH(dev.phone || '') + '）' + tag + '</option>';
        }).join('');
    if (prev && devs.some((dev) => dev.id === prev)) sel.value = prev;
  } catch {
    /* 忽略 */
  }
}

export async function startTraj(): Promise<void> {
  const dev = document.getElementById('traj-device') as HTMLSelectElement;
  const route = document.getElementById('traj-route') as HTMLSelectElement;
  if (!dev.value) {
    toast('请选择要绑定轨迹的设备', 'error');
    return;
  }
  if (!route.value) {
    toast('请选择轨迹', 'error');
    return;
  }
  const cfg = {
    device_id: dev.value,
    route_name: route.value,
    interval: parseInt((document.getElementById('traj-interval') as HTMLInputElement).value) || 5,
    loop: (document.getElementById('traj-loop') as HTMLInputElement).checked,
    mode: (document.getElementById('traj-mode') as HTMLSelectElement).value,
    speed: parseFloat((document.getElementById('traj-speed') as HTMLInputElement).value) || 40,
    speed_factor: parseFloat((document.getElementById('traj-factor') as HTMLInputElement).value) || 1,
  };
  try {
    const r = await _fetch(API + '/trajectory/start', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify(cfg) });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast(d.message || '回放已启动', 'success');
      updateTrajStatus();
    } else toast(d.error || '启动失败', 'error');
  } catch (e) {
    toast('请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function stopTrajAll(): Promise<void> {
  try {
    const r = await _fetch(API + '/trajectory/stop', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: '{}' });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast(d.message || '已停止', 'success');
      updateTrajStatus();
    } else toast(d.error || '停止失败', 'error');
  } catch (e) {
    toast('请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function stopTrajSession(i: number): Promise<void> {
  const s = trajSessions[i];
  if (!s) return;
  try {
    const r = await _fetch(API + '/trajectory/stop', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify({ device_id: s.device_id }) });
    const d = (await r.json()) as SimpleResp;
    if (d.success) {
      toast('已停止 ' + s.device_id + ' 的回放', 'success');
      updateTrajStatus();
    } else toast(d.error || '停止失败', 'error');
  } catch (e) {
    toast('请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  }
}

export async function updateTrajStatus(): Promise<void> {
  try {
    const r = await _fetch(API + '/trajectory/status');
    const d = (await r.json()) as TrajStatusResp;
    trajSessions = d.sessions || [];
    const el = document.getElementById('traj-status');
    if (!el) return;
    if (!d.running || trajSessions.length === 0) {
      el.innerHTML = '<p style="color:#888">未在回放。选择在线设备与轨迹后点击「开始回放」。</p>';
      return;
    }
    let h = '';
    trajSessions.forEach((s, i) => {
      const modeLabel = s.mode === 'timeline' ? '按时间回放（' + (s.speed_factor || 1) + 'x）' : '匀速推进';
      h += '<div style="border:1px solid rgba(255,255,255,0.08);border-radius:8px;padding:12px;margin-bottom:10px">';
      h += '<div style="display:flex;align-items:center;gap:8px;margin-bottom:8px;flex-wrap:wrap"><span class="dot" style="background:' + (s.waiting_device ? '#ffb74d' : '#4caf50') + ';animation:pulse 1.5s infinite"></span><b style="color:#ccc">' + escH(s.device_id || '') + '</b><span style="color:#888;font-size:12px">' + escH(s.phone || '') + '</span><span class="badge ' + (s.waiting_device ? 'badge-yellow' : 'badge-green') + '">' + (s.waiting_device ? '等待设备上线' : '回放中') + '</span><span style="color:#8b92a8;font-size:12px">' + escH(s.route_name || '') + ' · ' + modeLabel + ' · ' + s.interval + 's' + (s.loop ? ' · 循环' : '') + '</span><span style="flex:1"></span><button class="btn btn-sm btn-danger" onclick="stopTrajSession(' + i + ')">' + btnIcon('stop') + '停止</button></div>';
      h += '<div style="background:rgba(255,255,255,0.05);border-radius:4px;height:8px;overflow:hidden;margin:6px 0 10px"><div style="background:var(--accent);height:100%;width:' + (s.progress_percent || 0) + '%;transition:width 0.3s"></div></div>';
      h += '<div class="grid-2">' +
        '<div class="stat-item"><div class="stat-label">当前位置</div><div class="stat-value" style="font-size:15px">' + (s.cur_lat || 0).toFixed(5) + ', ' + (s.cur_lon || 0).toFixed(5) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">速度 / 方向</div><div class="stat-value" style="font-size:15px">' + (s.cur_speed_kmh || 0).toFixed(1) + ' km/h / ' + (s.cur_dir || 0) + '°</div></div>' +
        '<div class="stat-item"><div class="stat-label">已发 0x0200</div><div class="stat-value">' + (s.points_sent || 0) + ' 条</div></div>' +
        '<div class="stat-item"><div class="stat-label">回放圈数</div><div class="stat-value">' + (s.loops_done || 0) + '</div></div>' +
        '</div>';
      h += '</div>';
    });
    h += '<p style="color:#8b92a8;font-size:12px">提示：到「消息监控」页面可实时查看回放产生的 0x0200 位置上报报文。</p>';
    el.innerHTML = h;
  } catch {
    /* 忽略 */
  }
}

export function fmtDur(sec: number | undefined): string {
  const s = Math.round(sec || 0);
  if (s < 60) return s + 's';
  if (s < 3600) return Math.floor(s / 60) + 'm' + (s % 60 ? (s % 60) + 's' : '');
  return Math.floor(s / 3600) + 'h' + Math.floor((s % 3600) / 60) + 'm';
}

// ==================== 合规检查 ====================

export function renderChecker(): void {
  const page = document.getElementById('page-checker');
  if (!page) return;
  page.innerHTML =
    '<h2 class="page-title">合规检查</h2>' +
    '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 选择协议类型（切换协议后可点击「填入示例」获取对应合法样本）<br>2. 填写或粘贴一条报文（Hex格式）<br>3. 点击「开始检查」，查看总分/等级与逐项结果（错误/警告分级显示）<br>4. 可在「报文工坊」生成测试报文后复制到此检查</div></div></div></div>' +
    '<div class="card"><h3>' + icon('check') + '合规检查</h3>' +
    '<div class="grid-2"><div class="form-group"><label>协议类型</label><select id="check-protocol" onchange="onCheckProtoChange()">' + pO() + '</select></div>' +
    '<div class="form-group" style="display:flex;align-items:flex-end"><button class="btn btn-sm" onclick="fillCheckSample()">' + btnIcon('copy') + '填入示例报文</button></div></div>' +
    '<div class="form-group"><label>报文 (Hex)</label><textarea id="check-hex" rows="4" placeholder="7E 02 00 00 1C ..." style="font-family:Consolas,monospace;word-break:break-all">7E0200001C013800001234000100000000000000000260F7B406F015581388003C00B4260923142409BC7E</textarea></div>' +
    '<button class="btn btn-primary" id="check-start-btn" onclick="runCheck()">' + btnIcon('check') + '开始检查</button></div>' +
    '<div id="check-result" style="margin-top:16px"></div>' +
    '<div class="card" style="margin-top:16px"><h3>' + icon('bolt') + 'Fuzz 健壮性测试</h3>' +
    '<p style="color:var(--text-muted);font-size:12px;line-height:1.6;margin-bottom:12px">自动生成各种异常报文（空帧、超长帧、非法字段等）测试协议解析器的健壮性</p>' +
    '<button class="btn btn-primary" id="fuzz-start-btn" onclick="runFuzz()">' + btnIcon('bolt') + '开始 Fuzz 测试</button>' +
    '<div id="fuzz-result" style="margin-top:16px"></div></div>';
}

// UX-06：切换协议提供对应合法示例
export function fillCheckSample(): void {
  const p = (document.getElementById('check-protocol') as HTMLSelectElement).value;
  const sample = MONITOR_SAMPLES[p] || '';
  const ta = document.getElementById('check-hex') as HTMLTextAreaElement;
  if (sample) {
    ta.value = sample;
    toast('已填入 ' + p + ' 示例报文', 'info');
  } else toast('该协议暂无内置示例，请在报文工坊生成', 'info');
}

export function onCheckProtoChange(): void {
  fillCheckSample();
}

export async function runCheck(): Promise<void> {
  const hex = (document.getElementById('check-hex') as HTMLTextAreaElement).value.trim();
  if (!hex) {
    toast('请输入报文Hex', 'error');
    return;
  }
  const cfg = { protocol: (document.getElementById('check-protocol') as HTMLSelectElement).value, hex: hex };
  const btn = document.getElementById('check-start-btn') as HTMLButtonElement;
  btn.disabled = true;
  btn.textContent = '检查中...';
  try {
    const r = await _fetch(API + '/check/compliance', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' }, body: JSON.stringify(cfg) });
    const d = (await r.json()) as { success?: boolean; error?: string; result?: CheckResult };
    const el = document.getElementById('check-result') as HTMLElement;
    if (d.success && d.result) {
      const res = d.result;
      let h = '<div class="card"><h3>检查结果</h3>';
      // UX-06：展示总分/等级/警告数
      h += '<div class="grid-3">';
      h += '<div class="stat-item"><div class="stat-label">总分</div><div class="stat-value" style="color:' + ((res.score ?? 0) >= 80 ? '#4caf50' : (res.score ?? 0) >= 60 ? '#ffb74d' : '#ef5350') + '">' + (res.score !== undefined ? res.score : '-') + '</div></div>';
      h += '<div class="stat-item"><div class="stat-label">等级</div><div class="stat-value">' + escH(res.grade || '-') + '</div></div>';
      h += '<div class="stat-item"><div class="stat-label">总检查项 / 通过 / 失败 / 警告</div><div class="stat-value" style="font-size:15px">' + (res.total || 0) + ' / <span style="color:#4caf50">' + (res.passed || 0) + '</span> / <span style="color:#ef5350">' + (res.failed || 0) + '</span> / <span style="color:#ffb74d">' + (res.warnings || 0) + '</span></div></div>';
      h += '</div>';
      if (res.items && res.items.length > 0) {
        h += '<table style="margin-top:16px"><thead><tr><th>消息</th><th>级别</th><th>结果</th><th>详情</th></tr></thead><tbody>';
        res.items.forEach((item) => {
          const levelColor = item.level === 'error' ? '#ef5350' : item.level === 'warning' ? '#ffb74d' : '#4fc3f7';
          const resultHtml = item.passed ? '<span style="color:#4caf50">通过</span>' : (item.level === 'warning' ? '<span style="color:#ffb74d">警告</span>' : '<span style="color:#ef5350">失败</span>');
          h += '<tr><td>' + escH(item.name || '') + '</td><td style="color:' + levelColor + '">' + escH(item.level || '') + '</td><td>' + resultHtml + '</td><td style="font-size:12px;color:#888;word-break:break-all">' + escH(item.message || '') + '</td></tr>';
        });
        h += '</tbody></table>';
      }
      h += '</div>';
      el.innerHTML = h;
      toast('检查完成', 'success');
    } else {
      el.innerHTML = '<div class="card"><p style="color:#ef5350">' + escH(d.error || '检查失败') + '</p></div>';
      toast(d.error || '检查失败', 'error');
    }
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
  btn.disabled = false;
  btn.innerHTML = btnIcon('check') + '开始检查';
}

// ==================== Fuzz测试 ====================

export async function runFuzz(): Promise<void> {
  const btn = document.getElementById('fuzz-start-btn') as HTMLButtonElement | null;
  if (btn) {
    btn.disabled = true;
    btn.textContent = 'Fuzz测试中...';
  }
  try {
    const r = await _fetch(API + '/check/fuzz', { method: 'POST', headers: { 'Content-Type': 'application/json; charset=utf-8' } });
    const d = (await r.json()) as { success?: boolean; error?: string; result?: FuzzResult };
    const el = document.getElementById('fuzz-result');
    if (!el) return;
    if (d.success && d.result) {
      const res = d.result;
      el.innerHTML = '<div class="grid-4">' +
        '<div class="stat-item"><div class="stat-label">总用例</div><div class="stat-value">' + (res.total_cases || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">成功</div><div class="stat-value" style="color:#4caf50">' + (res.success_cases || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">崩溃</div><div class="stat-value" style="color:#ef5350">' + (res.crash_cases || 0) + '</div></div>' +
        '<div class="stat-item"><div class="stat-label">错误</div><div class="stat-value" style="color:#ffa726">' + (res.error_cases || 0) + '</div></div>' +
        '</div>';
      if (res.cases && res.cases.length > 0) {
        let h = '<div style="margin-top:16px;max-height:400px;overflow-y:auto">';
        res.cases.forEach((c) => {
          const color = c.result === 'success' ? '#4caf50' : c.result === 'crash' ? '#ef5350' : '#ffa726';
          h += '<div style="padding:8px;border-bottom:1px solid rgba(255,255,255,0.05);font-size:12px;word-break:break-all"><span style="color:' + color + '">[' + (c.result || '').toUpperCase() + ']</span> <span style="color:#888">' + escH(c.name || '') + '</span> <span style="color:#66bb6a;font-family:monospace;word-break:break-all">' + escH((c.hex || '').substring(0, 120)) + (c.hex && c.hex.length > 120 ? '…' : '') + '</span>';
          if (c.error) h += ' <span style="color:#ef5350">' + escH(c.error) + '</span>';
          h += '</div>';
        });
        el.innerHTML += h + '</div>';
      }
      toast('Fuzz测试完成', 'success');
    } else {
      el.innerHTML = '<p style="color:#ef5350">' + escH(d.error || '测试失败') + '</p>';
      toast(d.error || '测试失败', 'error');
    }
  } catch (e) {
    toast(e instanceof Error ? e.message : String(e), 'error');
  }
  if (btn) {
    btn.disabled = false;
    btn.innerHTML = btnIcon('bolt') + '开始 Fuzz 测试';
  }
}

// ==================== 设置 ====================

export function renderSettings(): void {
  const savedTarget = getDefaultTarget();
  const savedInterval = getDefaultInterval();
  const savedHeartbeat = getDefaultHeartbeat();
  const page = document.getElementById('page-settings');
  if (!page) return;
  page.innerHTML =
    '<h2 class="page-title">设置</h2>' +
    '<div class="card"><h3>' + icon('settings') + '系统设置（保存后新建设备/压测/场景页将使用以下默认值）</h3>' +
    '<div class="form-group"><label>默认目标地址</label><input type="text" id="settings-default-target" value="' + escH(savedTarget) + '"></div>' +
    '<div class="form-group"><label>默认上报间隔(秒)</label><input type="number" id="settings-default-interval" value="' + savedInterval + '" min="1"></div>' +
    '<div class="form-group"><label>默认心跳间隔(秒)</label><input type="number" id="settings-default-heartbeat" value="' + savedHeartbeat + '" min="1"></div>' +
    '<button class="btn btn-primary" onclick="saveSettings()">' + btnIcon('save') + '保存设置</button></div>' +
    '<div class="card"><h3>' + icon('shield') + '访问令牌（服务模式）</h3><p style="color:#888;font-size:13px;margin-bottom:10px">远程访问启用了鉴权的服务端时，在此填写访问令牌（JT_SIMULATE_TOKEN）。</p>' +
    '<div class="form-group" style="display:flex;gap:8px;align-items:flex-end"><div style="flex:1"><label>访问令牌</label><input type="password" id="settings-token" value="' + escH(window.AUTH_TOKEN || '') + '" autocomplete="off"></div><button class="btn" onclick="saveTokenSetting()">保存令牌</button></div></div>' +
    '<div class="card"><h3>' + icon('info') + '关于</h3><p style="color:#888;font-size:13px;line-height:1.8">JT-Simulate v1.0 - 部标协议仿真平台<br>支持协议：JT/T 808, JT/T 809, JT/T 1078, JT/T 905, JT/T 1045, JT/T 1253, GB/T 32960<br>设备仿真：JT/T 808、JT/T 809、GB/T 32960；其余协议支持编解码/工坊/合规检查<br>开发者：硕腾网络</p></div>';
}

// UX-05：真实持久化（localStorage），供设备/压测/场景页读取
export function saveSettings(): void {
  const t = (document.getElementById('settings-default-target') as HTMLInputElement).value.trim();
  const i = parseInt((document.getElementById('settings-default-interval') as HTMLInputElement).value) || 30;
  const hb = parseInt((document.getElementById('settings-default-heartbeat') as HTMLInputElement).value) || 60;
  try {
    localStorage.setItem('jt_default_target', t);
    localStorage.setItem('jt_default_interval', String(i));
    localStorage.setItem('jt_default_heartbeat', String(hb));
  } catch {
    toast('保存失败：localStorage 不可用', 'error');
    return;
  }
  toast('设置已保存：默认目标 ' + t + '，上报 ' + i + 's，心跳 ' + hb + 's', 'success');
}

export function saveTokenSetting(): void {
  const v = (document.getElementById('settings-token') as HTMLInputElement).value.trim();
  try {
    if (v) localStorage.setItem('jt_simulate_token', v);
    else localStorage.removeItem('jt_simulate_token');
  } catch {
    /* 忽略 */
  }
  window.AUTH_TOKEN = v;
  toast(v ? '令牌已保存，后续请求将自动携带' : '令牌已清除', 'success');
}

// ---------- 挂载全局（供内联 onclick/oninput/onchange 与 core showPage 使用） ----------

const w = window as unknown as Record<string, unknown>;
w.DEV_SEARCH = '';
w.monitorFilterDir = '';
w.monitorFilterKW = '';

Object.assign(w, {
  f808, f809, f1078, f32960, f905, f1045, f1253,
  KNOWN_TARGETS,
  loadKnownTargets, targetDatalist, testTarget, batchCreateDevices, incrementPhoneJS,
  devSelected, toggleDevSelect, updateBatchBar, batchAction,
  getDefaultTarget, getDefaultInterval, getDefaultHeartbeat, filterDevices,
  renderDevices, createDevice, loadDevices, toggleSelectAll, confirmDelDevice,
  showDeviceDetail, startDevice, stopDevice, delDevice, showConnectionHelp,
  MONITOR_SAMPLES,
  renderMonitor, loadMonitorDevices, toggleMonitorPause, renderMonitorList,
  monitorMsgMatch, exportMonitor, startMonitor, connectMonitorWS, stopMonitor,
  clearMonitor, buildMonitorRow, showAnalyzeModal,
  renderStress, stressPreset, updateStressEstimate, startStress, stopStress, updateStressStatus,
  renderScenario, runScenario, stopScenario, updateScenarioStatus,
  TRAJ808,
  renderTrajectory, loadTrajRoutes, fillTrajRouteSelect, onTrajRouteChange, uploadTraj,
  delTrajRoute, doDelTrajRoute, loadTrajDevices, startTraj, stopTrajAll, stopTrajSession,
  updateTrajStatus, fmtDur,
  renderChecker, fillCheckSample, onCheckProtoChange, runCheck, runFuzz,
  renderSettings, saveSettings, saveTokenSetting,
});

/**
 * F1 第三阶段单测：core 工具 + pages 纯逻辑（jsdom 环境）。
 * 覆盖：XSS 转义、手机号递增、时长格式化、状态徽章、设备过滤、
 * 监控过滤、报文字段表单、压测风险预估。
 */
import { describe, it, expect, beforeEach } from 'vitest';
import { escH } from '../core/api';
import { stateBadge, FI, NI, icon } from '../core/legacy-core';
import {
  incrementPhoneJS,
  fmtDur,
  filterDevices,
  monitorMsgMatch,
  f808,
  f809,
  f32960,
  updateStressEstimate,
} from '../pages/legacy-pages';
import type { DeviceRow, MonitorMsg } from '../pages/legacy-pages';

// ---------- core/api ----------

describe('escH（SEC-05 XSS 转义）', () => {
  it('转义尖括号与引号', () => {
    expect(escH('<script>alert(1)</script>')).toBe('&lt;script&gt;alert(1)&lt;/script&gt;');
    expect(escH('a"b\'c&d')).toBe('a&quot;b&#39;c&amp;d');
  });
  it('数字与非字符串安全转换', () => {
    expect(escH(123)).toBe('123');
    expect(escH(null)).toBe('');
    expect(escH(undefined)).toBe('');
  });
});

// ---------- core/legacy-core ----------

describe('stateBadge', () => {
  it('online 徽章', () => {
    const h = stateBadge('online');
    expect(h).toContain('badge-green');
    expect(h).toContain('dot-online');
    expect(h).toContain('在线');
  });
  it('未知状态兜底', () => {
    const h = stateBadge(undefined);
    expect(h).toContain('badge-gray');
    expect(h).toContain('未知');
  });
});

describe('FI / NI 表单片段', () => {
  it('FI 生成文本输入并转义 value', () => {
    const h = FI('vin', 'VIN', 'x"<');
    expect(h).toContain('id="f-vin"');
    expect(h).toContain('value="x&quot;&lt;"');
    expect(h).toContain('type="text"');
  });
  it('NI 默认值为 0 且为 number 输入', () => {
    const h = NI('speed', '速度');
    expect(h).toContain('id="f-speed"');
    expect(h).toContain('value="0"');
    expect(h).toContain('type="number"');
  });
});

describe('icon', () => {
  it('已知图标返回对应 SVG', () => {
    expect(icon('play')).toContain('<polygon points="5,3 19,12 5,21"/>');
    expect(icon('play')).toContain('class="card-icon"');
  });
  it('未知图标回退 empty', () => {
    expect(icon('not-exist')).toBe(icon('empty'));
  });
});

// ---------- pages/legacy-pages ----------

describe('incrementPhoneJS（EASE-02 批量手机号递增）', () => {
  it('普通递增并保持前导零', () => {
    expect(incrementPhoneJS('013800001234', 1)).toBe('013800001235');
    expect(incrementPhoneJS('013800001234', 10)).toBe('013800001244');
  });
  it('末段进位', () => {
    expect(incrementPhoneJS('0138000099999', 1)).toBe('0138000100000');
  });
  it('位数溢出时回退末 5 位（与后端 incrementPhone 一致）', () => {
    expect(incrementPhoneJS('99999999999', 1)).toBe('99999910001');
  });
  it('非法格式走兜底', () => {
    expect(incrementPhoneJS('abc', 0)).toBe('013800010000');
    expect(incrementPhoneJS('123', 5)).toBe('013800010005');
  });
});

describe('fmtDur（轨迹时长格式化）', () => {
  it('秒/分/时', () => {
    expect(fmtDur(45)).toBe('45s');
    expect(fmtDur(60)).toBe('1m');
    expect(fmtDur(125)).toBe('2m5s');
    expect(fmtDur(3600)).toBe('1h0m'); // 与 legacy 实现一致（整点也带 0m）
    expect(fmtDur(3661)).toBe('1h1m');
    expect(fmtDur(0)).toBe('0s');
    expect(fmtDur(undefined)).toBe('0s');
  });
});

describe('filterDevices（DEV_SEARCH 关键字过滤）', () => {
  const devs: DeviceRow[] = [
    { id: 'demo001', phone: '013800001234', plate: '京A12345', protocol: 'jt808' },
    { id: 'car-b', phone: '013800001239', plate: '测00002', protocol: 'gbt32960' },
  ];
  beforeEach(() => {
    (window as unknown as { DEV_SEARCH: string }).DEV_SEARCH = '';
  });
  it('空关键字返回全部', () => {
    expect(filterDevices(devs)).toHaveLength(2);
  });
  it('按协议过滤', () => {
    (window as unknown as { DEV_SEARCH: string }).DEV_SEARCH = 'jt808';
    expect(filterDevices(devs)).toHaveLength(1);
    expect(filterDevices(devs)[0].id).toBe('demo001');
  });
  it('按 ID 大小写不敏感过滤', () => {
    (window as unknown as { DEV_SEARCH: string }).DEV_SEARCH = 'CAR-B';
    expect(filterDevices(devs)).toHaveLength(1);
    expect(filterDevices(devs)[0].id).toBe('car-b');
  });
});

describe('monitorMsgMatch（方向/关键字过滤）', () => {
  const msg: MonitorMsg = { direction: 'up', phone: '013800001234', msg_id: '0x0200', msg_name: '位置上报', hex: '7E0200...' };
  beforeEach(() => {
    (window as unknown as { monitorFilterDir: string }).monitorFilterDir = '';
    (window as unknown as { monitorFilterKW: string }).monitorFilterKW = '';
  });
  it('无过滤全通过', () => {
    expect(monitorMsgMatch(msg)).toBe(true);
  });
  it('方向过滤', () => {
    (window as unknown as { monitorFilterDir: string }).monitorFilterDir = 'down';
    expect(monitorMsgMatch(msg)).toBe(false);
    (window as unknown as { monitorFilterDir: string }).monitorFilterDir = 'up';
    expect(monitorMsgMatch(msg)).toBe(true);
  });
  it('关键字匹配 msg_id', () => {
    (window as unknown as { monitorFilterKW: string }).monitorFilterKW = '0x0200';
    expect(monitorMsgMatch(msg)).toBe(true);
  });
  it('关键字不匹配 hex/名称', () => {
    (window as unknown as { monitorFilterKW: string }).monitorFilterKW = 'not-exist';
    expect(monitorMsgMatch(msg)).toBe(false);
  });
});

describe('报文字段表单 f808/f809/f32960', () => {
  it('f808 0x0200 位置上报字段', () => {
    const h = f808('0x0200');
    expect(h).toContain('f-latitude');
    expect(h).toContain('f-longitude');
    expect(h).toContain('f-alarm_flag');
  });
  it('f808 未知消息返回空', () => {
    expect(f808('0xFFFF')).toBe('');
  });
  it('f809 0x1205 车辆定位包含位置字段', () => {
    const h = f809('0x1205');
    expect(h).toContain('f-vehicle_color');
    expect(h).toContain('f-latitude');
  });
  it('f809 无参消息', () => {
    expect(f809('0x1005')).toContain('无需参数');
  });
  it('f32960 0x01 车辆登入包含 VIN/ICCID', () => {
    const h = f32960('0x01');
    expect(h).toContain('f-vin');
    expect(h).toContain('f-iccid');
  });
});

describe('updateStressEstimate（EASE-07 风险预估）', () => {
  it('按 30s 上报间隔估算 QPS 与总消息数', () => {
    document.body.innerHTML =
      '<div id="stress-estimate"></div>' +
      '<input id="stress-count" value="100">' +
      '<input id="stress-duration" value="60">';
    updateStressEstimate();
    const el = document.getElementById('stress-estimate')!;
    expect(el.innerHTML).toContain('预计每秒消息数 ≈ 3.3');
    expect(el.innerHTML).toContain('TCP 连接数 = 100');
    expect(el.innerHTML).not.toContain('高并发');
  });
  it('超过 2000 台给出高并发警告', () => {
    document.body.innerHTML =
      '<div id="stress-estimate"></div>' +
      '<input id="stress-count" value="5000">' +
      '<input id="stress-duration" value="300">';
    updateStressEstimate();
    const el = document.getElementById('stress-estimate')!;
    expect(el.innerHTML).toContain('高并发');
    expect(el.innerHTML).toContain('5000 条 TCP 连接');
  });
  it('元素缺失时安全返回', () => {
    document.body.innerHTML = '';
    expect(() => updateStressEstimate()).not.toThrow();
  });
});

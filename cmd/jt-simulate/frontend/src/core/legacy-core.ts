/**
 * app-core.js 的 TypeScript 迁移版（F1 第二阶段，ROADMAP P1）
 *
 * 迁移原则（行为保持不变）：
 *  - 全部原全局符号仍挂载到 window：app-pages.js 与内联 onclick 依赖它们；
 *  - 共享可变状态（AUTH_TOKEN / ws / monitorMsgs / *Timer）一律通过 window
 *    读写——app-pages.js 仍以裸标识符赋值（等价于写 window），模块内若用
 *    局部变量会与之脱钩；
 *  - 只读的 legacy 全局（PROTOCOLS/fM/f808…f1253，分别来自 msgdata.js 与
 *    app-pages.js）用环境声明直接引用全局标识符；
 *  - 模块脚本为 deferred 执行，晚于所有经典脚本——本文件的 window 赋值会
 *    覆盖 msgdata.js 中带缺陷的旧版 FI/NI/pO（与旧加载顺序 app-core 在
 *    msgdata 之后的效果一致）。
 *
 * 修复记录（继承自原 app-core.js）：
 *   BUG-01(WS URL)、SEC-05(XSS)、SEC-06(token 不入历史)、UX-03/05、
 *   EASE-01/08、PERF-08(visibilitychange)
 */
import { escH } from './api';

// ---------- 只读 legacy 全局（msgdata.js / app-pages.js 提供） ----------

interface ProtocolVer {
  v: string;
  l: string;
}
interface ProtocolDef {
  id: string;
  name: string;
  vs: ProtocolVer[];
}
interface MsgDef {
  i: string;
  n: string;
  d: string;
}

declare const PROTOCOLS: ProtocolDef[];
declare const fM: (p: string, v: string) => MsgDef[];
declare const f808: (m: string) => string;
declare const f809: (m: string) => string;
declare const f1078: (m: string) => string;
declare const f32960: (m: string) => string;
declare const f905: (m: string) => string;
declare const f1045: (m: string) => string;
declare const f1253: (m: string) => string;

declare global {
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface Window {
    API: string;
    AUTH_TOKEN: string | null;
    ws: WebSocket | null;
    monitorMsgs: unknown[];
    dashTimer: number | null;
    devTimer: number | null;
    stressTimer: number | null;
    scenarioTimer: number | null;
    trajTimer: number | null;
    MONITOR_LIMIT: number;
    SIMULATABLE_PROTOCOLS: Record<string, number>;
    __tokenPromptShown?: boolean;
  }
}

export const API = '/api/v1';

// ---------- Token 管理（服务模式认证，SEC-06） ----------

(function bootstrapToken(): void {
  const p = new URLSearchParams(location.search);
  const t = p.get('token');
  if (t) {
    window.AUTH_TOKEN = t;
    try {
      localStorage.setItem('jt_simulate_token', t);
    } catch {
      /* 隐私模式等场景忽略 */
    }
    // 立即从地址栏清除 token，避免泄漏到浏览器历史/Referer
    try {
      p.delete('token');
      const qs = p.toString();
      history.replaceState(null, '', location.pathname + (qs ? '?' + qs : '') + location.hash);
    } catch {
      /* 忽略 */
    }
  }
  if (!window.AUTH_TOKEN) {
    try {
      window.AUTH_TOKEN = localStorage.getItem('jt_simulate_token');
    } catch {
      /* 忽略 */
    }
  }
  if (!window.AUTH_TOKEN && (location.hostname === '127.0.0.1' || location.hostname === 'localhost')) {
    window.AUTH_TOKEN = '';
  }
})();

// fetch 包装器：自动注入 Authorization header；401 时弹出 Token 输入引导（UX-05）
export async function _fetch(url: string, opt: RequestInit = {}): Promise<Response> {
  opt.headers = opt.headers ?? {};
  if (window.AUTH_TOKEN) {
    (opt.headers as Record<string, string>)['Authorization'] = 'Bearer ' + window.AUTH_TOKEN;
  }
  const r = await fetch(url, opt);
  if (r.status === 401 && !url.includes('/workshop/analyze')) {
    void r
      .clone()
      .json()
      .catch(() => ({}))
      .then(() => {
        if (!window.__tokenPromptShown) {
          window.__tokenPromptShown = true;
          promptForToken(() => {
            window.__tokenPromptShown = false;
          });
        }
      });
  }
  return r;
}

export function promptForToken(after?: () => void): void {
  const overlay = document.createElement('div');
  overlay.className = 'modal-overlay';
  overlay.onclick = (e) => {
    if (e.target === overlay) {
      overlay.remove();
      if (after) after();
    }
  };
  overlay.innerHTML =
    '<div class="modal-content" style="max-width:420px"><div class="modal-header"><h3>' +
    icon('shield') +
    '需要访问令牌</h3></div><div class="modal-body"><p style="color:#bbb;font-size:13px">服务模式已启用鉴权。请输入服务端 JT_SIMULATE_TOKEN 对应的令牌：</p><div class="form-group"><input type="password" id="token-input" placeholder="粘贴访问令牌" autocomplete="off"></div></div><div class="modal-footer"><button class="btn" id="token-cancel">取消</button> <button class="btn btn-primary" id="token-ok">保存并重试</button></div></div>';
  document.body.appendChild(overlay);
  overlay.querySelector<HTMLElement>('#token-cancel')!.onclick = () => {
    overlay.remove();
    if (after) after();
  };
  overlay.querySelector<HTMLElement>('#token-ok')!.onclick = () => {
    const input = overlay.querySelector<HTMLInputElement>('#token-input');
    const v = (input?.value ?? '').trim();
    if (v) {
      window.AUTH_TOKEN = v;
      try {
        localStorage.setItem('jt_simulate_token', v);
      } catch {
        /* 忽略 */
      }
    }
    overlay.remove();
    if (after) after();
  };
}

// BUG-01：修复三元运算符与字符串拼接优先级错误（HTTPS 下 base 丢失 host）
export function _wsUrl(path: string): string {
  const scheme = location.protocol === 'https:' ? 'wss://' : 'ws://';
  let base = scheme + location.host + path;
  if (window.AUTH_TOKEN) {
    base += '?token=' + encodeURIComponent(window.AUTH_TOKEN);
  }
  return base;
}

export function copyToClipboard(text: string): void {
  // UX-08：优先使用现代 Clipboard API，降级 execCommand
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(text).then(
      () => toast('已复制到剪贴板', 'success'),
      () => _legacyCopy(text),
    );
    return;
  }
  _legacyCopy(text);
}

export function _legacyCopy(text: string): void {
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  try {
    document.execCommand('copy');
    toast('已复制到剪贴板', 'success');
  } catch {
    toast('复制失败', 'error');
  }
  document.body.removeChild(ta);
}

export function copyEncodeOutput(): void {
  const el = document.getElementById('encode-output');
  if (el) copyToClipboard(el.textContent ?? '');
}

// EASE-08：Toast 改为可堆叠队列（不再互相覆盖），错误提示停留更久
export function toast(msg: string, type?: string): void {
  let wrap = document.getElementById('toast-stack');
  if (!wrap) {
    wrap = document.createElement('div');
    wrap.id = 'toast-stack';
    wrap.style.cssText =
      'position:fixed;top:16px;right:16px;z-index:10000;display:flex;flex-direction:column;gap:8px;max-width:360px';
    document.body.appendChild(wrap);
  }
  const t = document.createElement('div');
  t.className = 'toast toast-' + (type || 'info');
  t.style.cssText = 'position:static;display:flex;align-items:flex-start;gap:8px;margin:0';
  const iconTxt = type === 'success' ? '✓' : type === 'error' ? '✕' : type === 'warning' ? '⚠' : 'ℹ';
  const iconEl = document.createElement('span');
  iconEl.textContent = iconTxt;
  t.appendChild(iconEl);
  const msgEl = document.createElement('span');
  msgEl.textContent = String(msg);
  msgEl.style.wordBreak = 'break-all';
  t.appendChild(msgEl);
  wrap.appendChild(t);
  const stay = type === 'error' ? 6000 : 3000;
  setTimeout(() => {
    t.classList.add('hide');
    setTimeout(() => t.remove(), 300);
  }, stay);
}

// T6：支持设备仿真的协议白名单（能力矩阵与 README 一致；
// 1078/905/1045/1253 仅支持报文工坊编解码与合规检查，创建设备前提前提示）
export const SIMULATABLE_PROTOCOLS: Record<string, number> = { jt808: 1, jt809: 1, gbt32960: 1 };

// EASE-08：Esc 关闭最上层弹窗
document.addEventListener('keydown', (e: KeyboardEvent) => {
  if (e.key === 'Escape') {
    const overlays = document.querySelectorAll('.modal-overlay');
    if (overlays.length) overlays[overlays.length - 1].remove();
  }
});

const ICO: Record<string, string> = {
  dashboard:
    '<svg viewBox="0 0 24 24"><rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/></svg>',
  workshop:
    '<svg viewBox="0 0 24 24"><path d="M14.7 6.3a4 4 0 0 1-5.4 5.4L4 17v3h3l5.3-5.3a4 4 0 0 1 5.4-5.4l-3 3L13 10.7l1.7-4.4z"/></svg>',
  devices:
    '<svg viewBox="0 0 24 24"><rect x="5" y="2" width="14" height="20" rx="2"/><line x1="12" y1="18" x2="12" y2="18.01"/></svg>',
  monitor:
    '<svg viewBox="0 0 24 24"><path d="M2 12h2m4 0h2m4 0h2m4 0h2"/><path d="M6 8a4 4 0 0 1 0 8m12-8a4 4 0 0 0 0 8m-9-9a8 8 0 0 1 6 0m-6 10a8 8 0 0 0 6 0"/></svg>',
  stress: '<svg viewBox="0 0 24 24"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z"/></svg>',
  scenario: '<svg viewBox="0 0 24 24"><path d="M4 4h16v16H4z"/><path d="M4 9h16M9 4v16"/></svg>',
  checker:
    '<svg viewBox="0 0 24 24"><path d="M9 11l2 2 4-4"/><circle cx="12" cy="12" r="9"/></svg>',
  settings:
    '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10l2 2M5 19l2-2m10-10l2-2"/></svg>',
  play: '<svg viewBox="0 0 24 24"><polygon points="5,3 19,12 5,21"/></svg>',
  stop: '<svg viewBox="0 0 24 24"><rect x="6" y="6" width="12" height="12" rx="1"/></svg>',
  plus: '<svg viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></svg>',
  trash:
    '<svg viewBox="0 0 24 24"><path d="M3 6h18M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2m2 0v14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V6"/></svg>',
  send: '<svg viewBox="0 0 24 24"><path d="M22 2L11 13M22 2l-7 20-4-9-9-4 20-7z"/></svg>',
  search: '<svg viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/></svg>',
  shield:
    '<svg viewBox="0 0 24 24"><path d="M12 2l9 4v6c0 5-3.5 8-9 10-5.5-2-9-5-9-10V6l9-4z"/></svg>',
  info: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M12 8v.01M11 12h1v4h1"/></svg>',
  cube: '<svg viewBox="0 0 24 24"><path d="M12 2l9 5v10l-9 5-9-5V7l9-5z"/><path d="M12 2v10m0 0l9-5m-9 5l-9-5"/></svg>',
  activity: '<svg viewBox="0 0 24 24"><path d="M3 12h4l2-7 4 14 2-7h6"/></svg>',
  server:
    '<svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="6" rx="1"/><rect x="3" y="14" width="18" height="6" rx="1"/><circle cx="7" cy="7" r="0.5" fill="currentColor"/><circle cx="7" cy="17" r="0.5" fill="currentColor"/></svg>',
  network:
    '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/></svg>',
  message: '<svg viewBox="0 0 24 24"><path d="M3 5h18v12H8l-5 4V5z"/></svg>',
  empty:
    '<svg viewBox="0 0 24 24"><path d="M12 2l9 5v10l-9 5-9-5V7l9-5z"/><path d="M12 7v5"/><circle cx="12" cy="15" r="0.5"/></svg>',
  refresh:
    '<svg viewBox="0 0 24 24"><path d="M3 12a9 9 0 0 1 15-6.7L21 8M21 8V3M21 8h-5M21 12a9 9 0 0 1-15 6.7L3 16M3 16v5M3 16h5"/></svg>',
  eye: '<svg viewBox="0 0 24 24"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>',
  edit:
    '<svg viewBox="0 0 24 24"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"/></svg>',
  close: '<svg viewBox="0 0 24 24"><path d="M18 6L6 18M6 6l12 12"/></svg>',
  copy: '<svg viewBox="0 0 24 24"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>',
  bolt: '<svg viewBox="0 0 24 24"><path d="M13 2L3 14h9l-1 8 10-12h-9l1-8z"/></svg>',
  chart: '<svg viewBox="0 0 24 24"><path d="M3 3v18h18M7 16l4-4 4 2 5-7"/></svg>',
  check: '<svg viewBox="0 0 24 24"><path d="M9 11l2 2 4-4"/><circle cx="12" cy="12" r="9"/></svg>',
  warning:
    '<svg viewBox="0 0 24 24"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4M12 17h.01"/></svg>',
  link: '<svg viewBox="0 0 24 24"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>',
  save: '<svg viewBox="0 0 24 24"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><path d="M17 21v-8H7v8M7 3v5h8"/></svg>',
};

export function icon(name: string, cls?: string): string {
  return '<span class="' + (cls || 'card-icon') + '">' + (ICO[name] || ICO.empty) + '</span>';
}
export function btnIcon(name: string): string {
  return '<span class="btn-icon">' + (ICO[name] || ICO.empty) + '</span>';
}

export function FI(id: string, l: string, v?: string): string {
  return '<div class="form-group"><label>' + l + '</label><input type="text" id="f-' + id + '" value="' + escH(v || '') + '"></div>';
}
export function NI(id: string, l: string, v?: string): string {
  return '<div class="form-group"><label>' + l + '</label><input type="number" id="f-' + id + '" value="' + escH(v || '0') + '"></div>';
}
export function pO(): string {
  return PROTOCOLS.map((p) => '<option value="' + p.id + '">' + p.name + '</option>').join('');
}
export function stateBadge(state?: string): string {
  const colors: Record<string, string> = {
    online: 'badge-green',
    connecting: 'badge-yellow',
    offline: 'badge-gray',
    closing: 'badge-gray',
    unknown: 'badge-gray',
  };
  const labels: Record<string, string> = {
    online: '在线',
    connecting: '连接中',
    offline: '离线',
    closing: '关闭中',
    unknown: '未知',
  };
  const c = colors[state ?? ''] || 'badge-gray';
  const l = labels[state ?? ''] || state || '未知';
  const dot =
    state === 'online'
      ? '<span class="state-dot dot-online"></span>'
      : state === 'connecting'
        ? '<span class="state-dot dot-connecting"></span>'
        : '<span class="state-dot dot-offline"></span>';
  return dot + '<span class="badge ' + c + '">' + l + '</span>';
}
export function locF(): string {
  return '<div class="grid-2">' + NI('latitude', '纬度', '39.9093') + NI('longitude', '经度', '116.3974') + NI('speed', '速度(km/h)', '60') + NI('direction', '方向(0-359)', '180') + '</div>';
}
export function vehF(): string {
  return NI('vehicle_color', '车牌颜色(0-9)', '1') + FI('vehicle_plate', '车牌号', '京A12345');
}

// 导航（UX-03：统一按 data-page 查找，不再用数字下标）
export function navEl(page: string): Element | null {
  return document.querySelector('.nav-item[data-page="' + page + '"]');
}
export function gotoPage(n: string): void {
  showPage(n, navEl(n));
}
document.querySelectorAll<HTMLElement>('.nav-item').forEach((el) => {
  el.setAttribute('tabindex', '0'); // UX-07：键盘可达
  el.setAttribute('role', 'button');
  el.addEventListener('click', () => showPage(el.dataset.page ?? '', el));
  el.addEventListener('keydown', (e: KeyboardEvent) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      showPage(el.dataset.page ?? '', el);
    }
  });
});

// PERF-08：统一清理页面轮询定时器（状态存 window，与 app-pages.js 共享）
export function clearPageTimers(): void {
  const keys = ['dashTimer', 'devTimer', 'stressTimer', 'scenarioTimer', 'trajTimer'] as const;
  keys.forEach((k) => {
    const t = window[k];
    if (typeof t === 'number') clearInterval(t);
    window[k] = null;
  });
}

export function showPage(n: string, el?: Element | null): void {
  clearPageTimers();
  const currentWs = window.ws;
  if (n !== 'monitor' && currentWs) {
    currentWs.close();
    window.ws = null;
  }
  document.querySelectorAll('.page').forEach((e) => e.classList.add('hidden'));
  const page = document.getElementById('page-' + n);
  if (page) page.classList.remove('hidden');
  document.querySelectorAll('.nav-item').forEach((e) => e.classList.remove('active'));
  if (el) el.classList.add('active');
  // 渲染函数分布在 legacy app-pages.js（renderDevices/renderMonitor/renderStress/
  // renderScenario/renderTrajectory/renderChecker/renderSettings）与本模块，
  // 统一经 window 动态查找（调用时机在全部脚本就绪之后）
  const PAGE_RENDERS: Record<string, string> = {
    dashboard: 'renderDashboard',
    workshop: 'renderWorkshop',
    devices: 'renderDevices',
    monitor: 'renderMonitor',
    stress: 'renderStress',
    scenario: 'renderScenario',
    trajectory: 'renderTrajectory',
    checker: 'renderChecker',
    settings: 'renderSettings',
  };
  const fn = (window as unknown as Record<string, unknown>)[PAGE_RENDERS[n]] as (() => void) | undefined;
  if (typeof fn === 'function') fn();
}

// PERF-08：标签页隐藏时暂停轮询，恢复时立即刷新一次
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    clearPageTimers();
  } else {
    const active = document.querySelector<HTMLElement>('.nav-item.active');
    if (active) showPage(active.dataset.page ?? '', active);
  }
});

// ---------- 仪表盘 ----------

interface StatsResponse {
  total_devices?: number;
  online_devices?: number;
  total_messages?: number;
}

export function renderDashboard(): void {
  const dashPage = document.getElementById('page-dashboard');
  if (!dashPage) return; // 可测性：jsdom 单测环境无页面骨架
  const b = PROTOCOLS.map((p) => {
    const vs = p.vs.map((v) => '<span class="badge badge-blue" style="margin:2px">' + v.l + '</span>').join('');
    return '<div style="margin-bottom:8px"><span style="color:#4fc3f7;margin-right:8px">' + p.name + ':</span>' + vs + '</div>';
  }).join('');
  document.getElementById('page-dashboard')!.innerHTML =
    '<h2 class="page-title">仪表盘</h2>' +
    '<div class="stat-grid">' +
    '<div class="stat-card"><div class="stat-icon-bar" style="color:#4fc3f7;margin-bottom:8px">' + icon('devices', 'card-icon') + '</div><div class="stat-value" id="stat-total">-</div><div class="stat-label">设备总数</div></div>' +
    '<div class="stat-card"><div class="stat-icon-bar" style="color:#66bb6a;margin-bottom:8px">' + icon('server', 'card-icon') + '</div><div class="stat-value" id="stat-online" style="color:#66bb6a">-</div><div class="stat-label">在线设备</div></div>' +
    '<div class="stat-card"><div class="stat-icon-bar" style="color:#64b5f6;margin-bottom:8px">' + icon('message', 'card-icon') + '</div><div class="stat-value" id="stat-messages" style="color:#64b5f6">-</div><div class="stat-label">消息总数</div></div>' +
    '<div class="stat-card"><div class="stat-icon-bar" style="color:#66bb6a;margin-bottom:8px">' + icon('activity', 'card-icon') + '</div><div class="stat-value" id="stat-status" style="color:#66bb6a">运行中</div><div class="stat-label">系统状态</div></div>' +
    '</div>' +
    '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:8px">快速入门</div><div style="color:var(--text-muted);font-size:12px;line-height:2">' +
    '<div style="margin-bottom:10px">没有现成平台？点击下方按钮，<b style="color:var(--accent)">30 秒体验完整闭环</b>（自动启动内置演示平台 + 创建示例设备）</div>' +
    '<button class="btn btn-primary" id="demo-start-btn" onclick="startDemoExperience()" style="margin-bottom:12px">' + btnIcon('play') + '一键体验完整闭环</button>' +
    '<div style="margin-bottom:6px"><strong style="color:var(--accent)">第1步：</strong>到「报文工坊」构造和验证报文编解码</div>' +
    '<div style="margin-bottom:6px"><strong style="color:var(--accent)">第2步：</strong>到「设备管理」创建仿真设备，填入目标平台地址</div>' +
    '<div style="margin-bottom:6px"><strong style="color:var(--accent)">第3步：</strong>启动设备后到「消息监控」查看实时报文交互</div>' +
    '<div style="margin-bottom:6px"><strong style="color:var(--accent)">第4步：</strong>到「场景模拟」运行预置场景测试完整业务流程</div>' +
    '<div><strong style="color:var(--accent)">第5步：</strong>到「合规检查」验证报文是否符合协议规范</div>' +
    '</div></div></div></div>' +
    '<div class="card"><h3>' + icon('cube') + '支持协议与版本</h3>' + b + '</div>' +
    '<div class="card"><h3>' + icon('activity') + '快速操作</h3>' +
    '<button class="btn btn-primary" onclick="gotoPage(\'workshop\')">' + btnIcon('send') + '构造报文</button> ' +
    '<button class="btn btn-primary" onclick="gotoPage(\'devices\')">' + btnIcon('plus') + '创建设备</button> ' +
    '<button class="btn btn-primary" onclick="gotoPage(\'stress\')">' + btnIcon('stress') + '压力测试</button> ' +
    '<button class="btn btn-primary" onclick="gotoPage(\'checker\')">' + btnIcon('shield') + '合规检查</button>' +
    '</div>';
  loadStats();
  window.dashTimer = setInterval(loadStats, 3000);
}

export async function loadStats(): Promise<void> {
  try {
    const r = await _fetch(API + '/stats');
    const d = (await r.json()) as StatsResponse;
    updateSidebarStatus(true); // 侧边栏状态联动（UX-07）
    const total = document.getElementById('stat-total');
    if (total) total.textContent = String(d.total_devices || 0);
    const online = document.getElementById('stat-online');
    if (online) {
      const o = d.online_devices || 0;
      online.textContent = String(o);
      online.style.color = o > 0 ? '#66bb6a' : '#888';
    }
    const messages = document.getElementById('stat-messages');
    if (messages) messages.textContent = String(d.total_messages || 0);
  } catch {
    // 侧边栏状态联动 /health（UX-07：不再永远显示「系统运行中」）
    updateSidebarStatus(false);
  }
}

export function updateSidebarStatus(ok: boolean): void {
  const f = document.querySelector('.sidebar-footer span:last-child');
  const d = document.querySelector('.sidebar-footer .dot');
  if (f) f.textContent = ok ? '系统运行中' : '服务不可达';
  if (d) (d as HTMLElement).style.background = ok ? '#4caf50' : '#ef5350';
}

// EASE-01：一键体验完整闭环（启动内置演示平台 → 创建示例设备 → 启动 → 跳转监控）
interface MockStartResp {
  success: boolean;
  error?: string;
  target_addr?: string;
  port?: number;
}
interface DeviceResp {
  success: boolean;
  error?: string;
}

export async function startDemoExperience(): Promise<void> {
  const btn = document.getElementById('demo-start-btn') as HTMLButtonElement | null;
  if (btn) {
    btn.disabled = true;
    btn.textContent = '体验启动中...';
  }
  try {
    let r = await _fetch(API + '/mock/start', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: '{}',
    });
    let d = (await r.json()) as MockStartResp;
    if (!d.success) {
      toast('演示平台启动失败: ' + (d.error || '未知错误'), 'error');
      return;
    }
    const addr = d.target_addr || '127.0.0.1:' + (d.port || 7611);
    toast('内置演示平台已就绪：' + addr, 'success');
    // 创建示例设备
    const cfg = {
      id: 'demo001',
      protocol: 'jt808',
      phone: '013800001234',
      plate: '京A12345',
      target_addr: addr,
      location_interval: 5,
      heartbeat_interval: 15,
      auth_code: 'demo-auth-1234',
      manufacturer: 'SUOTE',
      terminal_model: 'JT-DEMO',
      terminal_id: 'DEMO001',
    };
    r = await _fetch(API + '/devices', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json; charset=utf-8' },
      body: JSON.stringify(cfg),
    });
    d = (await r.json()) as DeviceResp;
    if (d.success) {
      toast('示例设备 demo001 已创建', 'success');
    } else {
      toast('设备已存在或创建失败: ' + (d.error || ''), 'info');
    }
    // 启动设备
    r = await _fetch(API + '/devices/demo001/start', { method: 'POST' });
    d = (await r.json()) as DeviceResp;
    toast(d.success ? '设备已上线，正在向演示平台上报位置' : '设备启动异常: ' + (d.error || ''), d.success ? 'success' : 'error');
    gotoPage('monitor');
  } catch (e) {
    toast('请求失败: ' + (e instanceof Error ? e.message : String(e)), 'error');
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = btnIcon('play') + '一键体验完整闭环';
    }
  }
}

// ---------- 报文工坊 ----------

export function renderWorkshop(): void {
  document.getElementById('page-workshop')!.innerHTML =
    '<h2 class="page-title">报文工坊</h2>' +
    '<div class="card guide-card"><div style="display:flex;align-items:flex-start;gap:12px"><div style="flex-shrink:0;color:var(--accent)">' + icon('info', 'card-icon') + '</div><div><div style="color:var(--accent);font-size:13px;font-weight:600;margin-bottom:6px">使用指南</div><div style="color:var(--text-muted);font-size:12px;line-height:1.8">1. 选择协议类型和版本（如 JT/T 808-2019）<br>2. 选择消息ID（如 0x0200 位置上报）<br>3. 填写字段参数，点击「生成报文」<br>4. 生成的报文会自动填入右侧分析框，点击「分析报文」验证编解码一致性<br>5. 可将报文复制到其他工具或发送给目标平台测试</div></div></div></div>' +
    '<div class="grid-2"><div class="card"><h3>' + icon('workshop') + '报文构造</h3><div class="form-group"><label>协议类型</label><select id="encode-protocol" onchange="onPC()">' + pO() + '</select></div><div class="form-group"><label>协议版本</label><select id="encode-version" onchange="updateMID()"></select></div><div class="form-group"><label>消息ID</label><select id="encode-msgid" onchange="updateF()"></select></div><div class="form-group"><label>终端手机号/VIN</label><input type="text" id="encode-phone" value="013800001234"></div><div id="encode-fields"></div><button class="btn btn-primary" onclick="encodeMsg()">' + btnIcon('send') + '生成报文</button><div style="margin-top:12px"><div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:4px"><label style="font-size:12px;color:#aaa;display:block;margin:0">报文Hex</label><button class="btn btn-sm" id="encode-copy-btn" onclick="copyEncodeOutput()" style="display:none">' + btnIcon('copy') + '复制</button></div><div class="hex-output" id="encode-output">点击生成报文</div></div></div><div class="card"><h3>' + icon('search') + '报文分析</h3><div class="form-group"><label>协议</label><select id="analyze-protocol">' + pO() + '</select></div><div class="form-group"><label>Hex报文</label><textarea id="analyze-hex" rows="5" placeholder="7E 02 00 00 1C ..." style="font-family:Consolas,monospace"></textarea></div><button class="btn btn-primary" onclick="analyzeMsg()">' + btnIcon('search') + '分析报文</button><div id="analyze-result" style="margin-top:12px"></div></div></div>';
  onPC();
}

export function sel(id: string): HTMLSelectElement {
  return document.getElementById(id) as HTMLSelectElement;
}

export function onPC(): void {
  const p = sel('encode-protocol').value;
  const pr = PROTOCOLS.find((x) => x.id === p);
  const vs = sel('encode-version');
  vs.innerHTML = '';
  (pr ? pr.vs : []).forEach((v) => {
    const o = document.createElement('option');
    o.value = v.v;
    o.textContent = v.l;
    vs.appendChild(o);
  });
  updateMID();
}

export function updateMID(): void {
  const p = sel('encode-protocol').value;
  const v = sel('encode-version').value;
  const s = sel('encode-msgid');
  s.innerHTML = '';
  fM(p, v).forEach((m) => {
    const o = document.createElement('option');
    o.value = m.i;
    o.textContent = m.i + ' ' + m.n + ' [' + m.d + ']';
    s.appendChild(o);
  });
  updateF();
}

export function updateF(): void {
  const p = sel('encode-protocol').value;
  const mid = sel('encode-msgid').value;
  const c = document.getElementById('encode-fields')!;
  let h = '';
  if (p === 'jt808') h = f808(mid);
  else if (p === 'jt809') h = f809(mid);
  else if (p === 'jt1078') h = f1078(mid);
  else if (p === 'gbt32960') h = f32960(mid);
  else if (p === 'jt905') h = f905(mid);
  else if (p === 'jt1045') h = f1045(mid);
  else if (p === 'jt1253') h = f1253(mid);
  if (!h) h = '<p style="color:#888;font-size:13px">该消息使用默认参数构造</p>';
  c.innerHTML = h;
}

// EASE-05：工坊字段采集兼容 select/textarea（UX-08）
export function collectEncodeFields(): Record<string, string | number> {
  const fields: Record<string, string | number> = {};
  document.querySelectorAll<HTMLInputElement | HTMLSelectElement>('#encode-fields [id^="f-"]').forEach((el) => {
    const key = el.id.substring(2);
    if (el instanceof HTMLSelectElement) {
      fields[key] = el.value;
      return;
    }
    fields[key] = el.type === 'number' ? parseFloat(el.value) || 0 : el.value;
  });
  return fields;
}

interface EncodeResp {
  success: boolean;
  hex?: string;
  error?: string;
}
interface AnalyzeIssue {
  level: string;
  field: string;
  message: string;
}
interface AnalyzeResp {
  success: boolean;
  error?: string;
  msg_id?: string;
  msg_name?: string;
  phone?: string;
  seq_num?: string | number;
  issues?: AnalyzeIssue[];
  parsed?: unknown;
}

export async function encodeMsg(): Promise<void> {
  const p = sel('encode-protocol').value;
  const v = sel('encode-version').value;
  const mid = sel('encode-msgid').value;
  const phone = (document.getElementById('encode-phone') as HTMLInputElement).value;
  const out = document.getElementById('encode-output')!;
  out.style.color = '#66bb6a';
  out.textContent = '生成中...';
  try {
    const r = await _fetch(API + '/workshop/encode', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ protocol: p, version: v, msg_id: mid, phone: phone, fields: collectEncodeFields() }),
    });
    const d = (await r.json()) as EncodeResp;
    if (d.success) {
      out.textContent = d.hex ?? '';
      const ah = document.getElementById('analyze-hex') as HTMLInputElement | null;
      const ap = document.getElementById('analyze-protocol') as HTMLSelectElement | null;
      const cb = document.getElementById('encode-copy-btn');
      if (ah) ah.value = d.hex ?? '';
      if (ap) ap.value = p;
      if (cb) cb.style.display = 'inline-flex';
    } else {
      out.style.color = '#ef5350';
      out.textContent = '错误: ' + (d.error || '未知错误');
    }
  } catch (e) {
    out.style.color = '#ef5350';
    out.textContent = '请求失败: ' + (e instanceof Error ? e.message : String(e));
  }
}

export async function analyzeMsg(): Promise<void> {
  const p = sel('analyze-protocol').value;
  const hex = (document.getElementById('analyze-hex') as HTMLTextAreaElement).value;
  const result = document.getElementById('analyze-result')!;
  result.innerHTML = '<p style="color:#888">分析中...</p>';
  try {
    const r = await _fetch(API + '/workshop/analyze', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ protocol: p, hex: hex }),
    });
    const d = (await r.json()) as AnalyzeResp;
    if (d.success) {
      let iss = '';
      if (d.issues && d.issues.length > 0) {
        iss = '<div style="margin-top:8px">';
        d.issues.forEach((i) => {
          const c = i.level === 'error' ? '#ef5350' : '#ff9800';
          iss += '<div style="color:' + c + ';font-size:13px;margin:2px 0">[' + escH(i.level.toUpperCase()) + '] ' + escH(i.field) + ': ' + escH(i.message) + '</div>';
        });
        iss += '</div>';
      }
      result.innerHTML =
        '<div style="margin-bottom:8px"><span style="color:#888;font-size:13px">消息ID: </span><span style="color:#4fc3f7">' + escH(d.msg_id) + '</span> <span style="color:#888;font-size:13px;margin-left:12px">名称: </span><span style="color:#66bb6a">' + escH(d.msg_name) + '</span></div><div style="margin-bottom:8px"><span style="color:#888;font-size:13px">终端: </span><span>' + escH(d.phone) + '</span> <span style="color:#888;font-size:13px;margin-left:12px">流水号: </span><span>' + escH(d.seq_num) + '</span></div>' +
        iss +
        '<div style="margin-top:12px"><label style="font-size:12px;color:#aaa;display:block;margin-bottom:4px">解析结果</label><pre class="result-pre">' + escH(JSON.stringify(d.parsed, null, 2)) + '</pre></div>';
    } else {
      result.innerHTML = '<div style="color:#ef5350">分析失败: ' + escH(d.error || '未知错误') + '</div>';
    }
  } catch (e) {
    result.innerHTML = '<div style="color:#ef5350">请求失败: ' + escH(e instanceof Error ? e.message : String(e)) + '</div>';
  }
}

// ---------- 挂载全局（供 legacy app-pages.js 与内联 onclick 使用） ----------

window.API = API;
window.MONITOR_LIMIT = 500; // PERF-08：监控环形缓存上限
window.ws = null;
window.monitorMsgs = [];
window.dashTimer = null;
window.devTimer = null;
window.stressTimer = null;
window.scenarioTimer = null;
window.trajTimer = null;
window.SIMULATABLE_PROTOCOLS = SIMULATABLE_PROTOCOLS;

Object.assign(window as unknown as Record<string, unknown>, {
  _fetch,
  promptForToken,
  _wsUrl,
  copyToClipboard,
  _legacyCopy,
  copyEncodeOutput,
  toast,
  icon,
  btnIcon,
  escH,
  FI,
  NI,
  pO,
  stateBadge,
  locF,
  vehF,
  navEl,
  gotoPage,
  showPage,
  renderDashboard,
  loadStats,
  updateSidebarStatus,
  startDemoExperience,
  renderWorkshop,
  onPC,
  updateMID,
  updateF,
  collectEncodeFields,
  encodeMsg,
  analyzeMsg,
});

// 初始化
renderDashboard();

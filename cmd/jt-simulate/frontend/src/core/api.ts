/**
 * JT-Simulate 前端 core 层（F1 第一阶段，ROADMAP P1）
 *
 * 与后端 openapi.yaml（/api/v1/openapi.yaml）契约对齐的类型化 API 客户端。
 * 第一阶段仅作为类型基础挂载到 window.JTCore；页面脚本（app-pages.js）
 * 仍使用 legacy app-core.js 的全局实现——迁移期间两者共存，逐页切换。
 */

// ---------- 契约类型（与 internal/simulator/base.DeviceConfig 对齐） ----------

export interface DeviceConfig {
  id?: string;
  protocol: string;
  phone: string;
  plate?: string;
  plate_color?: number;
  target_addr: string;
  auth_code?: string;
  /** SM4 密钥（hex 32 字符 = 16 字节，F3 国密扩展），留空不加密 */
  encrypt_key?: string;
  vin?: string;
  iccid?: string;
  province_id?: number;
  city_id?: number;
  manufacturer?: string;
  terminal_model?: string;
  terminal_id?: string;
  location_interval?: number;
  heartbeat_interval?: number;
}

export interface ApiResponse<T = unknown> {
  success: boolean;
  error?: string;
  message?: string;
  data?: T;
}

export interface EngineStats {
  total_devices: number;
  online_devices: number;
  total_messages: number;
  up_messages: number;
  down_messages: number;
}

// ---------- 基础工具 ----------

/** HTML 转义（防 XSS，SEC-05：补引号转义） */
export function escH(s: string | number | undefined | null): string {
  if (s === undefined || s === null) return '';
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

/** 可堆叠 Toast（EASE-08；与 legacy toast 行为一致） */
export function toast(msg: string, type: 'success' | 'error' | 'info' = 'info'): void {
  const fn = (window as unknown as Record<string, unknown>).toast as
    | ((m: string, t?: string) => void)
    | undefined;
  if (typeof fn === 'function') {
    fn(msg, type);
    return;
  }
  // legacy 尚未加载时的兜底
  // eslint-disable-next-line no-console
  console.log(`[${type}] ${msg}`);
}

/** 构造 WebSocket URL（BUG-01 修复语义：优先页面协议/同源） */
export function wsUrl(path: string): string {
  const proto = window.location.protocol === 'https:' ? 'wss' : 'ws';
  return `${proto}://${window.location.host}${path}`;
}

// ---------- API 客户端 ----------

export class ApiClient {
  constructor(private basePath = '/api/v1') {}

  /** 认证头（桌面/本机模式后端自动豁免，带不带 token 均可） */
  private headers(extra?: Record<string, string>): Record<string, string> {
    const h: Record<string, string> = { ...(extra ?? {}) };
    const token = (window as unknown as Record<string, string>).AUTH_TOKEN;
    if (token) h['Authorization'] = `Bearer ${token}`;
    return h;
  }

  async get<T = unknown>(path: string): Promise<T> {
    const resp = await fetch(this.basePath + path, { headers: this.headers() });
    return this.handle(resp) as Promise<T>;
  }

  async post<T = unknown>(path: string, body?: unknown): Promise<T> {
    const resp = await fetch(this.basePath + path, {
      method: 'POST',
      headers: this.headers(body !== undefined ? { 'Content-Type': 'application/json; charset=utf-8' } : undefined),
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    return this.handle(resp) as Promise<T>;
  }

  async put<T = unknown>(path: string, body: unknown): Promise<T> {
    const resp = await fetch(this.basePath + path, {
      method: 'PUT',
      headers: this.headers({ 'Content-Type': 'application/json; charset=utf-8' }),
      body: JSON.stringify(body),
    });
    return this.handle(resp) as Promise<T>;
  }

  async del<T = unknown>(path: string): Promise<T> {
    const resp = await fetch(this.basePath + path, { method: 'DELETE', headers: this.headers() });
    return this.handle(resp) as Promise<T>;
  }

  private async handle(resp: Response): Promise<unknown> {
    if (resp.status === 401) {
      toast('认证失败：请从启动日志获取令牌并重新进入', 'error');
      throw new Error('unauthorized');
    }
    const text = await resp.text();
    try {
      const json = JSON.parse(text) as ApiResponse;
      if (!resp.ok && !json.success) {
        throw new Error(json.error || `HTTP ${resp.status}`);
      }
      return json;
    } catch (e) {
      if (e instanceof SyntaxError) {
        // 非JSON响应（如 metrics 文本）
        return text;
      }
      throw e;
    }
  }

  // 便捷方法
  listDevices(): Promise<{ devices: DeviceConfig[] }> {
    return this.get('/devices');
  }
  stats(): Promise<EngineStats> {
    return this.get('/stats');
  }
  startMock(port?: number, sm4Key?: string): Promise<{ port: number }> {
    return this.post('/mock/start', { port, sm4_key: sm4Key });
  }
}

export const api = new ApiClient();

// ---------- 挂载：供后续页面迁移使用 ----------

declare global {
  interface Window {
    JTCore: typeof api & {
      escH: typeof escH;
      toast: typeof toast;
      wsUrl: typeof wsUrl;
    };
  }
}

window.JTCore = Object.assign(api, { escH, toast, wsUrl });

export {};

/**
 * Vitest 测试环境 setup。
 *
 * legacy 模块（core/legacy-core.ts）在模块顶层执行 renderDashboard()，
 * 其中引用 msgdata.js 提供的全局 PROTOCOLS / fM——测试环境没有经典脚本，
 * 这里提供最小实现，避免 import 阶段 ReferenceError。
 */
(globalThis as unknown as Record<string, unknown>).PROTOCOLS = [
  { id: 'jt808', name: 'JT/T 808', vs: [{ v: '2019', l: 'JT/T 808-2019' }] },
  { id: 'gbt32960', name: 'GB/T 32960', vs: [{ v: '2016', l: 'GB/T 32960.3-2016' }] },
];
(globalThis as unknown as Record<string, unknown>).fM = () => [];

export {};

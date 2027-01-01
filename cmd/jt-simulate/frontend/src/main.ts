// F1（ROADMAP P1）第二阶段入口：
// - src/core/api：类型化 API client（挂载 window.JTCore，与 openapi.yaml 契约对齐）
// - src/core/legacy-core：原 app-core.js 的 TS 迁移版（挂载全部 legacy 全局，
//   供 app-pages.js 与内联 onclick 使用）
// msgdata.js / app-pages.js 仍为经典 <script> 零变换加载（第三阶段逐页迁移）。
import './core/api';
import './core/legacy-core';

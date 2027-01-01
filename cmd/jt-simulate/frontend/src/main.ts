// F1（ROADMAP P1）第三阶段入口：
// - src/core/api：类型化 API client（挂载 window.JTCore，与 openapi.yaml 契约对齐）
// - src/core/legacy-core：原 app-core.js 的 TS 迁移版
// - src/pages/legacy-pages：原 app-pages.js 的 TS 迁移版（设备/监控/压测/场景/
//   轨迹/合规检查/设置）
// msgdata.js 仍为经典 <script> 零变换加载（协议字典后续单独迁移）。
import './core/api';
import './core/legacy-core';
import './pages/legacy-pages';

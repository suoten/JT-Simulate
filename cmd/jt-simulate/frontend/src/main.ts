// F1（ROADMAP P1）第一阶段入口：
// 加载类型化 core 层（挂载 window.JTCore）。legacy 页面脚本（app-core.js /
// app-pages.js）经 index.html 经典 <script> 零变换加载，行为不变；
// 后续迁移按页面逐个切换到 JTCore。
import './core/api';

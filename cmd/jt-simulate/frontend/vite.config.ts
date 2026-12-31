import { defineConfig } from 'vite';

// F1（ROADMAP P1）第一阶段：
//  - legacy 页面脚本（app-core.js / app-pages.js / msgdata.js / app.css）位于 public/，
//    以经典 <script> 方式零变换接入——保证 window 全局与内联 onclick 行为不变；
//  - 新 TS core 层（src/）经模块入口打包，为渐进迁移提供类型检查与构建基建；
//  - 产物输出 dist/（Go //go:embed all:cmd/jt-simulate/frontend/dist 路径不变）。
export default defineConfig({
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    // dev 模式下 API 代理到本机服务，避免跨域
    proxy: {
      '/api': 'http://127.0.0.1:8095',
      '/ws': { target: 'ws://127.0.0.1:8095', ws: true },
    },
  },
});

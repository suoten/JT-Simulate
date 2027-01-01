import { defineConfig } from 'vitest/config';

// F1 第三阶段：Vitest 单测（jsdom 环境，覆盖 core 工具与 pages 纯逻辑）
export default defineConfig({
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.ts'],
  },
});

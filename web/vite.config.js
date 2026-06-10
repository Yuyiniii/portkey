import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 开发时把 /api 与 /ws 代理到 Go 后端（默认 :8123）。
export default defineConfig({
  plugins: [vue()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8123',
      '/webhook': 'http://localhost:8123',
      '/ws': { target: 'ws://localhost:8123', ws: true },
    },
  },
})

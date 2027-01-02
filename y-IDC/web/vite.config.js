import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    // 允许开发服务器加载仓库根 common/js/（ESM 公共前端库）
    fs: { allow: ['../..'] },
    proxy: { '/api': 'http://127.0.0.1:21000' },
  },
  build: {
    outDir: 'dist',
    // dist/m 是随仓库提交的 y-mobile H5 产物，不能被 IDC 前端构建清空（CI 校验 dist 一致性）
    emptyOutDir: false,
  },
})

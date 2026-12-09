import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

export default defineConfig({
  root: 'web',
  base: './',
  plugins: [vue()],
  server: { proxy: { '/api/studio': 'http://127.0.0.1:8077' } },
  preview: { proxy: {} },
  build: { outDir: '../dist', emptyOutDir: true },
})

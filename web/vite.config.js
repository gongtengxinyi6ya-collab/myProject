import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

const proxy = {
  '/api': { target: process.env.VITE_GATEWAY || 'http://127.0.0.1:8080', changeOrigin: true },
}

export default defineConfig({
  plugins: [vue()],
  server: { host: '0.0.0.0', port: 5173, proxy },
  preview: { host: '0.0.0.0', port: 5173, proxy },
})

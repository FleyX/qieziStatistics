import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const backend = loadEnv(mode, '.', 'QIEZI_').QIEZI_BACKEND || 'http://127.0.0.1:13433'
  return {
    plugins: [vue()],
    server: { proxy: { '/qiezi/api': backend, '/qiezijs': backend } },
  }
})

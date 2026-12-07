import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  // 后端服务地址：优先读取 VITE_API_BASE，开发环境默认使用本地 8080 端口
  const backend = env.VITE_API_BASE || 'http://localhost:8080'

  return {
    plugins: [vue()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url))
      }
    },
    define: {
      // 构建时注入实际使用的后端地址，生产环境为空字符串表示与前端同源
      __API_BASE__: JSON.stringify(mode === 'development' ? backend : env.VITE_API_BASE || '')
    },
    server: {
      port: 5173,
      proxy: {
        '/api': { target: backend, changeOrigin: true },
        '/health': { target: backend, changeOrigin: true }
      }
    }
  }
})

import { createApp } from 'vue'
import { createPinia } from 'pinia'
import router from './router'
import App from './App.vue'
import { API_BASE } from './api'
import './style.css'

// 启动时打印当前使用的后端地址
const backendUrl = API_BASE || window.location.origin
try {
  const u = new URL(backendUrl)
  const port = u.port || (u.protocol === 'https:' ? '443' : '80')
  console.info(`[Kilnix] 后端服务地址: ${u.hostname}:${port} (${backendUrl})`)
} catch {
  console.info(`[Kilnix] 后端服务地址: ${backendUrl}`)
}

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.mount('#app')

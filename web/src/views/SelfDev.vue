<template>
  <div class="min-h-full flex flex-col">
    <header class="border-b border-slate-800 bg-slate-950/80 backdrop-blur sticky top-0 z-10 shrink-0">
      <div class="max-w-6xl mx-auto px-6 py-4 flex items-center gap-4">
        <router-link to="/" class="text-slate-500 hover:text-slate-300"><ArrowLeft class="w-5 h-5" /></router-link>
        <div class="w-9 h-9 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
          <Wrench class="w-5 h-5 text-indigo-400" />
        </div>
        <div class="flex-1">
          <h1 class="text-lg font-semibold">系统升级</h1>
          <p class="text-xs text-slate-500">通过对话修改 Kilnix 源码，构建校验通过后自动平滑重启</p>
        </div>
        <span class="tag bg-fuchsia-500/15 text-fuchsia-300 border border-fuchsia-500/30">{{ auth.roleLabel }}</span>
        <span v-if="activeModel" class="tag bg-slate-800 text-slate-400 font-mono" title="当前使用的 AI 模型">
          <Cpu class="w-3 h-3" /> {{ activeModel }}
        </span>
        <span class="tag" :class="stateCls">{{ stateLabel }}</span>
      </div>
    </header>

    <main class="flex-1 min-h-0 max-w-6xl w-full mx-auto px-6 py-6 grid grid-cols-1 lg:grid-cols-5 gap-4">
      <!-- 对话区 -->
      <section class="lg:col-span-3 card flex flex-col min-h-[520px]">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2">
          <MessageSquare class="w-4 h-4 text-fuchsia-400" />
          <h2 class="text-sm font-semibold">升级对话</h2>
        </div>

        <div class="flex-1 overflow-y-auto p-4 space-y-3">
          <div v-if="messages.length === 0" class="text-center py-10">
            <div class="w-12 h-12 mx-auto rounded-xl bg-gradient-to-br from-indigo-500/20 to-fuchsia-500/20 flex items-center justify-center mb-3">
              <Bot class="w-6 h-6 text-indigo-400" />
            </div>
            <p class="text-xs text-slate-500">描述你想对 Kilnix 做的修改，例如：</p>
            <div class="mt-3 space-y-1.5 text-left inline-block">
              <button v-for="q in quickPrompts" :key="q" class="block text-[11px] px-2.5 py-1 rounded bg-slate-800 hover:bg-slate-700 text-slate-400 hover:text-slate-200 transition" @click="instruction = q">{{ q }}</button>
            </div>
          </div>

          <div v-for="(m, i) in messages" :key="i" class="flex gap-2" :class="m.role === 'user' ? 'justify-end' : ''">
            <div
              class="max-w-[88%] px-3 py-2 rounded-lg text-sm whitespace-pre-wrap"
              :class="m.role === 'user'
                ? 'bg-indigo-500/20 text-indigo-100 border border-indigo-500/30'
                : 'bg-slate-800/80 text-slate-300 border border-slate-700'"
            >{{ m.content }}</div>
          </div>

          <div v-if="status.state === 'running'" class="flex items-center gap-2 text-xs text-slate-400">
            <Loader2 class="w-3.5 h-3.5 animate-spin text-indigo-400" />
            正在分析源码并生成修改...
          </div>
        </div>

        <div class="p-3 border-t border-slate-800">
          <div class="flex gap-2">
            <textarea
              v-model="instruction"
              class="input min-h-[76px] resize-none flex-1"
              placeholder="例如：给首页增加一个系统状态卡片"
              @keydown.enter.exact.prevent="send"
            ></textarea>
            <button class="btn-primary self-end" :disabled="!instruction.trim() || status.state === 'running' || sending" @click="send">
              <Send class="w-4 h-4" />
            </button>
          </div>
          <p class="text-[11px] text-slate-600 mt-2">AI 只会修改 internal/、cmd/、web/src/ 等源码；构建失败会自动回滚。</p>
        </div>
      </section>

      <!-- 任务状态 -->
      <section class="lg:col-span-2 card flex flex-col h-[480px] lg:h-[560px]">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2 shrink-0">
          <Terminal class="w-4 h-4 text-indigo-400" />
          <h2 class="text-sm font-semibold">执行日志</h2>
          <button class="ml-auto text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" title="刷新" @click="refreshStatus">
            <RefreshCw class="w-3.5 h-3.5" />
          </button>
        </div>
        <div ref="logEl" class="flex-1 overflow-auto p-3 font-mono text-[11px] leading-relaxed min-h-0">
          <div v-for="(l, i) in status.logs" :key="i" class="whitespace-pre-wrap" :class="logCls(l)">{{ l }}</div>
          <div v-if="status.logs.length === 0" class="text-slate-600">暂无日志</div>
        </div>
        <div v-if="status.summary" class="p-3 border-t border-slate-800 text-xs text-emerald-300 shrink-0">
          ✅ {{ status.summary }}
        </div>
      </section>
    </main>

    <!-- 重启遮罩 -->
    <div v-if="upgrading" class="fixed inset-0 z-50 bg-slate-950/90 backdrop-blur flex flex-col items-center justify-center text-center px-6">
      <Loader2 class="w-10 h-10 text-indigo-400 animate-spin mb-4" />
      <p class="text-sm text-slate-200">升级完成，系统正在平滑重启</p>
      <p class="text-xs text-slate-500 mt-1">{{ overlayHint }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { ArrowLeft, Wrench, MessageSquare, Bot, Send, Loader2, Terminal, RefreshCw, Cpu } from 'lucide-vue-next'
import { api, type SelfDevStatus } from '@/api'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()

interface Msg { role: 'user' | 'assistant'; content: string }
const messages = ref<Msg[]>([])
const instruction = ref('')
const status = ref<SelfDevStatus>({ state: 'idle', logs: [], summary: '', restarting: false })
const activeModel = ref('')
const sending = ref(false)
const upgrading = ref(false)
const overlayHint = ref('正在编译并启动新版本，页面会自动重连...')
const logEl = ref<HTMLElement | null>(null)
let timer: number | null = null
let lastState = 'idle'

const quickPrompts = [
  '在首页增加一个系统运行状态卡片',
  '给项目列表增加按名称搜索',
  '把登录页文案改得更简洁',
  '给系统配置页增加超时时间设置'
]

const STATE_LABELS: Record<string, string> = {
  idle: '空闲', running: '执行中', success: '已完成', failed: '失败'
}
const stateLabel = computed(() => STATE_LABELS[status.value.state] || status.value.state)
const stateCls = computed(() => ({
  'bg-slate-800 text-slate-400': status.value.state === 'idle',
  'bg-indigo-500/20 text-indigo-300': status.value.state === 'running',
  'bg-emerald-500/20 text-emerald-300': status.value.state === 'success',
  'bg-red-500/20 text-red-300': status.value.state === 'failed'
}))

onMounted(async () => {
  api.modelInfo().then(r => { activeModel.value = r.model }).catch(() => {})
  await refreshStatus()
  if (status.value.state === 'running') startPolling()
  if (status.value.state === 'success' && status.value.restarting) startOverlay()
})

onBeforeUnmount(stopPolling)

async function refreshStatus() {
  try {
    apply(await api.selfDevStatus())
  } catch {}
}

function apply(st: SelfDevStatus) {
  const prev = lastState
  lastState = st.state
  status.value = st
  nextTick(() => {
    if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight
  })
  if (prev === 'running' && st.state === 'success') {
    messages.value.push({ role: 'assistant', content: '✅ ' + (st.summary || '源码已更新并通过构建校验') })
    if (st.restarting) startOverlay()
  }
  if (prev === 'running' && st.state === 'failed') {
    const lastLog = [...st.logs].reverse().find(l => l.startsWith('❌')) || '修改失败'
    messages.value.push({ role: 'assistant', content: lastLog })
  }
  if (st.state === 'success' || st.state === 'failed') stopPolling()
}

function startPolling() {
  stopPolling()
  timer = window.setInterval(refreshStatus, 1500)
}

function stopPolling() {
  if (timer !== null) {
    window.clearInterval(timer)
    timer = null
  }
}

async function send() {
  const text = instruction.value.trim()
  if (!text || status.value.state === 'running' || sending.value) return
  messages.value.push({ role: 'user', content: text })
  instruction.value = ''
  sending.value = true
  const history = messages.value.slice(-8).map(m => `${m.role === 'user' ? '用户' : '助手'}：${m.content}`)
  try {
    apply(await api.selfDevStart(text, history))
    startPolling()
  } catch (e: any) {
    messages.value.push({ role: 'assistant', content: '❌ ' + e.message })
  } finally {
    sending.value = false
  }
}

function logCls(line: string) {
  const s = line.trimStart()
  // 1) 严格前缀匹配（最优先，防止后续 includes 截胡）
  if (s.startsWith('❌')) return 'text-red-400'
  if (s.startsWith('⚠️')) return 'text-amber-400'
  if (s.startsWith('🧭')) return 'text-indigo-300'
  if (s.startsWith('📦') || s.startsWith('📄')) return 'text-sky-400'
  if (s.startsWith('💬')) return 'text-slate-400 italic'
  // 2) 成功态（允许出现在行中，所以放在前缀之后）
  if (line.includes('✅') || line.includes('🚀')) return 'text-emerald-400'
  return 'text-slate-300'
}

function startOverlay() {
  if (upgrading.value) return
  upgrading.value = true
  waitForServer()
}

async function waitForServer() {
  for (let i = 0; i < 90; i++) {
    await new Promise(r => setTimeout(r, 1000))
    try {
      const resp = await fetch('/health', { cache: 'no-store' })
      if (resp.ok) {
        location.reload()
        return
      }
    } catch {}
  }
  upgrading.value = false
  overlayHint.value = '重启超时，请手动刷新页面'
}
</script>

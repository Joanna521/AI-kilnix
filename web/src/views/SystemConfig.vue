<template>
  <div class="min-h-full">
    <header class="border-b border-slate-800 bg-slate-950/80 backdrop-blur sticky top-0 z-10">
      <div class="max-w-4xl mx-auto px-6 py-4 flex items-center gap-4">
        <router-link to="/" class="text-slate-500 hover:text-slate-300"><ArrowLeft class="w-5 h-5" /></router-link>
        <div class="w-9 h-9 rounded-lg bg-fuchsia-500/15 border border-fuchsia-500/30 flex items-center justify-center">
          <Settings class="w-5 h-5 text-fuchsia-400" />
        </div>
        <div class="flex-1">
          <h1 class="text-lg font-semibold">系统配置</h1>
          <p class="text-xs text-slate-500">仅超级管理员可见</p>
        </div>
        <span class="tag bg-fuchsia-500/15 text-fuchsia-300 border border-fuchsia-500/30">{{ auth.roleLabel }}</span>
      </div>
    </header>

    <main class="max-w-4xl mx-auto px-6 py-8 space-y-6">
      <section class="card p-6">
        <div class="flex items-center justify-between mb-5">
          <div>
            <h2 class="text-base font-semibold flex items-center gap-2"><Bot class="w-4 h-4 text-indigo-400" /> 大模型配置</h2>
            <p class="text-xs text-slate-500 mt-1">用于项目生成、演进与系统升级；保存后需重启生效。</p>
          </div>
          <div class="text-right shrink-0">
            <span v-if="activeModel" class="text-[11px] text-slate-300 font-mono block">当前模型：{{ activeModel }}</span>
            <span v-if="pub?.key_source?.startsWith('env:')" class="text-[11px] text-slate-400 block">Key 来源：环境变量 {{ pub.key_source.slice(4) }}</span>
            <span v-else-if="pub?.has_key" class="text-[11px] text-emerald-400 block">当前 Key：{{ pub.key_hint }}</span>
          </div>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">Provider</label>
            <select v-model="form.provider" class="input">
              <option v-for="p in providers" :key="p.value" :value="p.value">{{ p.label }}</option>
            </select>
          </div>
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">模型</label>
            <input v-model="form.model" class="input" placeholder="qwen4-35b-a3b" />
          </div>
          <div class="md:col-span-2">
            <label class="text-xs font-medium text-slate-400 mb-1 block">Base URL</label>
            <input v-model="form.base_url" class="input" placeholder="https://dashscope.aliyuncs.com/compatible-mode/v1" />
          </div>
          <div class="md:col-span-2">
            <label class="text-xs font-medium text-slate-400 mb-1 block">API Key</label>
            <input v-model="form.api_key" type="password" class="input" :placeholder="pub?.has_key ? `${pub.key_hint}（留空保持不变）` : '输入 API Key'" />
            <p class="text-[11px] text-slate-600 mt-1">默认读取环境变量 <span class="font-mono text-slate-400">DASHSCOPE_API_KEY</span>，也可在此填写覆盖。</p>
          </div>
        </div>

        <div v-if="err" class="mt-4 p-2.5 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ err }}</div>
        <div v-if="msg" class="mt-4 p-2.5 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs">{{ msg }}</div>

        <div class="flex justify-end gap-2 mt-5">
          <button class="btn-secondary" :disabled="saving || restarting" @click="save">
            {{ saving ? '保存中...' : '保存配置' }}
          </button>
          <button class="btn-primary" :disabled="saving || restarting" @click="saveAndRestart">
            <Power class="w-4 h-4" /> 保存并重启生效
          </button>
        </div>
      </section>

      <section class="card p-6">
        <h2 class="text-base font-semibold flex items-center gap-2 mb-2"><RefreshCw class="w-4 h-4 text-indigo-400" /> 平滑重启</h2>
        <p class="text-xs text-slate-500 leading-relaxed">
          系统会编译当前源码并交给守护脚本启动新进程，当前进程退出后立即接管端口，页面自动重连，无需手动启动服务。
        </p>
        <div class="flex justify-end mt-4">
          <button class="btn-secondary" :disabled="restarting" @click="doRestart">
            <RefreshCw class="w-4 h-4" :class="{ 'animate-spin': restarting }" /> {{ restarting ? '重启中...' : '立即重启系统' }}
          </button>
        </div>
      </section>

      <section class="card p-6">
        <h2 class="text-base font-semibold mb-2">账号</h2>
        <p class="text-xs text-slate-500">当前登录：<span class="text-slate-300">{{ auth.user?.username }}</span>（{{ auth.roleLabel }}）</p>
        <p class="text-xs text-slate-500 mt-1">默认账号：admin / admin123（超管），user / user123（普通用户）</p>
      </section>
    </main>

    <!-- 升级重连遮罩 -->
    <div v-if="upgrading" class="fixed inset-0 z-50 bg-slate-950/90 backdrop-blur flex flex-col items-center justify-center text-center px-6">
      <Loader2 class="w-10 h-10 text-indigo-400 animate-spin mb-4" />
      <p class="text-sm text-slate-200">系统正在平滑重启</p>
      <p class="text-xs text-slate-500 mt-1">{{ overlayHint }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { ArrowLeft, Settings, Bot, Power, RefreshCw, Loader2 } from 'lucide-vue-next'
import { api, type SystemConfig } from '@/api'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()

const providers = [
  { value: 'auto', label: '自动识别' },
  { value: 'dashscope', label: 'DashScope 通义千问' },
  { value: 'openai', label: 'OpenAI' },
  { value: 'deepseek', label: 'DeepSeek' },
  { value: 'zhipu', label: '智谱 GLM' },
  { value: 'ollama', label: 'Ollama 本地' },
  { value: 'custom', label: '自定义兼容端点' }
]

const pub = ref<SystemConfig | null>(null)
const activeModel = ref('')
const form = ref({ provider: 'auto', base_url: '', model: '', api_key: '' })
const saving = ref(false)
const restarting = ref(false)
const upgrading = ref(false)
const overlayHint = ref('正在编译并启动新版本，请稍候...')
const err = ref('')
const msg = ref('')

onMounted(load)

async function load() {
  api.modelInfo().then(r => { activeModel.value = r.model }).catch(() => {})
  try {
    const r = await api.getSystemConfig()
    pub.value = r.config
    form.value = {
      provider: r.config.provider || 'auto',
      base_url: r.config.base_url,
      model: r.config.model,
      api_key: ''
    }
  } catch (e: any) {
    err.value = e.message
  }
}

async function save() {
  saving.value = true
  err.value = ''
  msg.value = ''
  try {
    const r = await api.saveSystemConfig(form.value)
    pub.value = r.config
    form.value.api_key = ''
    msg.value = '配置已保存，重启后生效'
  } catch (e: any) {
    err.value = e.message
  } finally {
    saving.value = false
  }
}

async function saveAndRestart() {
  await save()
  if (err.value) return
  await doRestart()
}

async function doRestart() {
  if (restarting.value) return
  restarting.value = true
  err.value = ''
  try {
    await api.restartSystem()
    startOverlay()
  } catch (e: any) {
    err.value = e.message
  } finally {
    restarting.value = false
  }
}

function startOverlay() {
  upgrading.value = true
  overlayHint.value = '正在编译并启动新版本，页面会自动重连...'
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

<template>
  <div class="min-h-full">
    <header class="border-b border-slate-800 bg-slate-950/80 backdrop-blur sticky top-0 z-10">
      <div class="max-w-6xl mx-auto px-6 py-4 flex items-center justify-between">
        <div class="flex items-center gap-3">
          <div class="w-9 h-9 rounded-lg bg-gradient-to-br from-indigo-500 via-fuchsia-500 to-cyan-400 flex items-center justify-center">
            <Zap class="w-5 h-5 text-white" />
          </div>
          <div>
            <h1 class="text-lg font-bold bg-gradient-to-r from-indigo-400 to-fuchsia-400 bg-clip-text text-transparent">Kilnix</h1>
            <p class="text-xs text-slate-500">把想法烧制成可上线的软件产品</p>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <button @click="openImport" class="btn-secondary">
            <GitBranch class="w-4 h-4" /> 导入 Git 仓库
          </button>
          <router-link to="/new" class="btn-primary">
            <Plus class="w-4 h-4" /> 新建应用
          </router-link>
        </div>
      </div>
    </header>

    <main class="max-w-6xl mx-auto px-6 py-10">
      <div v-if="!store.loading && store.projects.length === 0" class="card p-14 text-center">
        <div class="w-16 h-16 mx-auto rounded-2xl bg-slate-800 flex items-center justify-center mb-6">
          <Sparkles class="w-8 h-8 text-indigo-400" />
        </div>
        <h2 class="text-xl font-semibold mb-2">还没有项目</h2>
        <p class="text-slate-500 text-sm mb-6">说一句话从零生成网站、小程序、安卓或桌面应用，也可以导入 Git 仓库做持续演进。</p>
        <div class="flex items-center justify-center gap-3">
          <router-link to="/new" class="btn-primary">
            <Plus class="w-4 h-4" /> 创建第一个项目
          </router-link>
          <button @click="openImport" class="btn-secondary">
            <GitBranch class="w-4 h-4" /> 导入 Git 仓库
          </button>
        </div>
      </div>

      <div v-else>
        <div class="flex items-center justify-between mb-6">
          <h2 class="text-xl font-semibold">我的应用 <span class="text-slate-500 text-sm font-normal">({{ store.projects.length }})</span></h2>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <div
            v-for="p in store.projects" :key="p.id"
            class="card p-5 cursor-pointer hover:border-indigo-500/60 hover:shadow-lg hover:shadow-indigo-500/10 transition-all group"
            @click="router.push({ name: 'project', params: { id: p.id } })"
          >
            <div class="flex items-start justify-between mb-3">
              <div class="w-10 h-10 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
                <Globe class="w-5 h-5 text-indigo-400" />
              </div>
              <span class="px-2 py-0.5 rounded text-xs font-medium" :class="statusCls(p.status)">{{ statusLabel(p.status) }}</span>
            </div>
            <h3 class="font-semibold text-slate-100 mb-1 group-hover:text-indigo-300 transition">{{ p.name }}</h3>
            <p class="text-sm text-slate-500 mb-4 line-clamp-2">{{ p.description || '暂无描述' }}</p>
            <div class="flex items-center justify-between text-xs text-slate-500 pt-3 border-t border-slate-800">
              <span class="font-mono truncate max-w-[72%]" :title="stackSummary(p)">{{ typeLabel(p.app_type) }} · {{ stackSummary(p) }}</span>
              <span>{{ timeAgo(p.updated_at) }}</span>
            </div>
          </div>
        </div>
      </div>
    </main>

    <!-- 导入对话框 -->
    <div v-if="showImport" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="showImport = false">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-lg p-6 shadow-2xl">
        <div class="flex items-center justify-between mb-5">
          <h3 class="text-lg font-semibold flex items-center gap-2">
            <GitBranch class="w-5 h-5 text-indigo-400" /> 导入 Git 仓库
          </h3>
          <button @click="showImport = false" class="text-slate-500 hover:text-slate-200">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="space-y-4">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">仓库 URL <span class="text-red-400">*</span></label>
            <input v-model="importForm.url" placeholder="https://gitee.com/user/repo.git / https://github.com/user/repo.git / git@gitlab.com:user/repo.git" class="input" />
          </div>
          <div v-if="importEnvCred" class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center gap-2">
            <ShieldCheck class="w-4 h-4 shrink-0" />
            已检测到 {{ platformLabel }} 环境变量凭据，用户名 / Token 可留空
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">本地名称（可空）</label>
              <input v-model="importForm.name" placeholder="自动推断" class="input" />
            </div>
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">分支（可空）</label>
              <input v-model="importForm.branch" placeholder="默认分支" class="input" />
            </div>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">用户名（HTTPS 认证）</label>
              <input v-model="importForm.username" :placeholder="importEnvCred ? '使用环境变量凭据' : '可空（公开仓库）'" class="input" />
            </div>
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">Access Token / PAT</label>
              <input v-model="importForm.token" type="password" :placeholder="importEnvCred ? '使用环境变量凭据' : '私有仓库需要'" class="input" />
            </div>
          </div>
        </div>

        <div v-if="importErr" class="mt-3 p-3 rounded bg-red-500/10 border border-red-500/30 text-red-300 text-sm">{{ importErr }}</div>
        <div v-if="importing" class="mt-3 text-indigo-300 text-sm flex items-center gap-2">
          <Loader2 class="w-4 h-4 animate-spin" /> 正在 Clone 仓库，请稍候...
        </div>

        <div class="flex justify-end gap-2 mt-6">
          <button @click="showImport = false" class="btn-secondary" :disabled="importing">取消</button>
          <button @click="doImport" class="btn-primary" :disabled="importing || !importForm.url">
            {{ importing ? '导入中...' : '开始导入' }}
          </button>
        </div>

        <div class="mt-4 text-xs text-slate-500 space-y-1">
          <p>💡 支持 <span class="text-slate-300">Gitee / GitHub / GitLab / GitCode</span> 等所有 Git 托管平台。</p>
          <p>公开仓库填 URL 即可；私有仓库需要在对应平台生成 PAT（Personal Access Token）。支持 HTTPS 和 SSH 两种 URL 格式。</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Zap, Plus, Sparkles, Globe, GitBranch, X, Loader2, ShieldCheck } from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'
import { api, type CredentialStatus, type Project } from '@/api'

const store = useAppStore()
const router = useRouter()
onMounted(() => {
  store.loadProjects()
  store.loadStacks().catch(() => {})
})

const showImport = ref(false)
const importing = ref(false)
const importErr = ref('')
const importForm = reactive({ url: '', name: '', branch: '', username: '', token: '' })
const credStatus = ref<CredentialStatus | null>(null)

// 从 URL 推断平台
function platformOfURL(url: string): string {
  const u = url.toLowerCase()
  if (u.includes('gitee.com')) return 'gitee'
  if (u.includes('github.com')) return 'github'
  if (u.includes('gitcode.com')) return 'gitcode'
  if (u.includes('gitlab')) return 'gitlab'
  return ''
}

const platformLabel = computed(() => {
  const p = platformOfURL(importForm.url)
  const labels: Record<string, string> = { gitee: 'Gitee', github: 'GitHub', gitlab: 'GitLab', gitcode: 'GitCode' }
  return labels[p] || 'Git'
})

const importEnvCred = computed(() => {
  const s = credStatus.value
  if (!s) return false
  const p = platformOfURL(importForm.url)
  if (p) return !!(s as any)[p]
  return s.generic
})

function openImport() {
  showImport.value = true
  if (!credStatus.value) {
    api.credentialStatus()
      .then(s => { credStatus.value = s })
      .catch(() => {})
  }
}

async function doImport() {
  importErr.value = ''
  if (!importForm.url) { importErr.value = '请填写仓库 URL'; return }
  importing.value = true
  try {
    const p = await api.importFromGit({
      url: importForm.url,
      name: importForm.name || undefined,
      branch: importForm.branch || undefined,
      username: importForm.username || undefined,
      token: importForm.token || undefined,
      user_id: 1
    })
    showImport.value = false
    router.push({ name: 'project', params: { id: p.id } })
  } catch (e: any) {
    importErr.value = e.message || '导入失败'
  } finally {
    importing.value = false
  }
}

const STATUS_LABELS: Record<string, string> = {
  init: '初始化', generating: '生成中', ready: '就绪', broken: '异常'
}
const STATUS_CLASSES: Record<string, string> = {
  init: 'bg-slate-700 text-slate-300',
  generating: 'bg-indigo-500/20 text-indigo-300',
  ready: 'bg-emerald-500/20 text-emerald-300',
  broken: 'bg-red-500/20 text-red-300'
}
const statusLabel = (s: string) => STATUS_LABELS[s] || s
const statusCls = (s: string) => STATUS_CLASSES[s] || 'bg-slate-700 text-slate-300'

const APP_TYPE_LABELS: Record<string, string> = {
  web: 'Web', wechat: '小程序', android: '安卓', windows: '桌面'
}
const typeLabel = (t?: string) => APP_TYPE_LABELS[t || 'web'] || 'Web'

const STACK_LABELS: Record<string, string> = {
  'go-vue3': 'Go + Vue3',
  'go-vue3-sqlite': 'Go + Vue3 + SQLite',
  'go-vue3-postgres': 'Go + Vue3 + PG',
  'wechat-native': '原生小程序',
  'android-kotlin-compose': 'Kotlin + Compose',
  'wails-vue3': 'Wails + Vue3',
  'java-springboot-mp': 'Spring Boot + MP',
  'java-springcloud-alibaba': 'Spring Cloud Alibaba',
  'java-spring-ai': 'Spring AI'
}
const stackLabel = (s: string) => STACK_LABELS[s] || s

function stackSummary(p: Project) {
  const base = store.stackById(p.tech_stack)?.summary || stackLabel(p.tech_stack)
  if (p.app_type !== 'web' || !p.frontend) return base
  const fe = store.frontendById(p.frontend)
  const ui = fe?.uis.find(u => u.id === p.ui)
  const feText = fe ? `${fe.name} ${fe.version}` : p.frontend
  return ui ? `${feText} + ${ui.name}` : feText
}

function timeAgo(iso: string) {
  const diff = (Date.now() - new Date(iso).getTime()) / 1000
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  return `${Math.floor(diff / 86400)} 天前`
}
</script>

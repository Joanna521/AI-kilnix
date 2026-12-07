<template>
  <div class="min-h-full">
    <header class="relative sticky top-0 z-20 border-b border-white/[0.06] bg-slate-950/80 backdrop-blur-xl">
      <div class="w-full px-6 lg:px-8 h-16 flex items-center justify-between gap-6">
        <!-- 品牌 -->
        <div class="flex items-center gap-3 shrink-0">
          <div class="w-9 h-9 rounded-xl bg-gradient-to-br from-indigo-500 via-fuchsia-500 to-cyan-400 flex items-center justify-center shadow-lg shadow-indigo-500/25 ring-1 ring-white/10">
            <Zap class="w-5 h-5 text-white" />
          </div>
          <div class="leading-tight">
            <h1 class="text-lg font-bold tracking-tight bg-gradient-to-r from-indigo-300 via-fuchsia-300 to-cyan-300 bg-clip-text text-transparent">Kilnix</h1>
            <p class="text-[11px] text-slate-500">把想法烧制成可上线的软件产品</p>
          </div>
        </div>

        <!-- 操作区 -->
        <div class="flex items-center gap-1.5">
          <span
            class="hidden lg:inline-flex items-center gap-1.5 h-8 px-2.5 mr-1 rounded-full border text-[11px] font-medium cursor-pointer select-none transition hover:brightness-125"
            :class="[sysMeta.ring, sysMeta.text]"
            :title="sysTitle"
            @click="onSysBadgeClick"
          >
            <span class="relative flex w-1.5 h-1.5">
              <span v-if="sysState === 'running'" class="absolute inline-flex w-full h-full rounded-full opacity-70 animate-ping" :class="sysMeta.dot"></span>
              <span class="relative inline-flex w-1.5 h-1.5 rounded-full" :class="sysMeta.dot"></span>
            </span>
            系统 {{ sysMeta.label }}
          </span>
          <span v-if="modelName" class="hidden lg:inline-flex items-center gap-1.5 h-8 px-2.5 mr-1 rounded-full bg-white/5 border border-white/10 text-[11px] font-mono text-slate-300" title="当前使用的 AI 模型">
            <span class="w-1.5 h-1.5 rounded-full bg-emerald-400"></span>
            {{ modelName }}
          </span>
          <button @click="openImport" class="nav-action" title="导入 Git 仓库">
            <GitBranch class="w-4 h-4" /><span class="hidden lg:inline">导入 Git 仓库</span>
          </button>
          <router-link to="/accounts" class="nav-action" title="Git 账号与应用仓库目录">
            <Users class="w-4 h-4" /><span class="hidden xl:inline">账号管理</span>
          </router-link>
          <template v-if="auth.isSuperAdmin">
            <router-link to="/system/config" class="nav-action" title="系统配置">
              <Settings class="w-4 h-4" /><span class="hidden 2xl:inline">系统配置</span>
            </router-link>
            <router-link to="/system/upgrade" class="nav-action" title="通过对话修改系统源码">
              <Wrench class="w-4 h-4" /><span class="hidden 2xl:inline">系统升级</span>
            </router-link>
          </template>
          <router-link to="/new" class="btn-primary ml-1" title="新建应用">
            <Plus class="w-4 h-4" /><span class="hidden lg:inline">新建应用</span>
          </router-link>
          <div class="flex items-center gap-2 pl-3 ml-1 border-l border-slate-800">
            <span class="w-7 h-7 rounded-full bg-slate-800 border border-slate-700 flex items-center justify-center text-[11px] font-semibold text-slate-300">{{ avatarText }}</span>
            <div class="hidden sm:flex flex-col leading-tight">
              <span class="text-xs font-medium text-slate-300 max-w-[8rem] truncate">{{ auth.user?.username }}</span>
              <span class="text-[10px]" :class="auth.isSuperAdmin ? 'text-fuchsia-400' : 'text-slate-500'">{{ auth.roleLabel }}</span>
            </div>
            <button class="p-1.5 rounded-md text-slate-500 hover:text-slate-200 hover:bg-white/5 transition-colors" title="退出登录" @click="doLogout">
              <LogOut class="w-4 h-4" />
            </button>
          </div>
        </div>
      </div>
      <div class="pointer-events-none absolute inset-x-0 bottom-0 h-px bg-gradient-to-r from-transparent via-indigo-500/40 to-transparent"></div>
    </header>

    <main class="w-full px-6 lg:px-8 py-10">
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
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
          <div
            v-for="p in store.projects" :key="p.id"
            class="card p-5 cursor-pointer hover:border-indigo-500/60 hover:shadow-lg hover:shadow-indigo-500/10 transition-all group"
            @click="router.push({ name: 'project', params: { id: p.id } })"
          >
            <div class="flex items-start justify-between mb-3">
              <div class="w-10 h-10 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
                <Globe class="w-5 h-5 text-indigo-400" />
              </div>
              <div class="flex flex-col items-end gap-1.5">
                <!-- 系统运行状态标识（悬浮查看详情，点击跳转系统配置） -->
                <div class="relative" @mouseenter="sysTipId = p.id" @mouseleave="sysTipId = null">
                  <button
                    type="button"
                    class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full border text-[11px] font-medium cursor-pointer select-none transition hover:brightness-125"
                    :class="[sysMeta.ring, sysMeta.text]"
                    :title="sysTitle"
                    @click.stop="onSysBadgeClick"
                  >
                    <span class="relative flex w-1.5 h-1.5">
                      <span v-if="sysState === 'running'" class="absolute inline-flex w-full h-full rounded-full opacity-70 animate-ping" :class="sysMeta.dot"></span>
                      <span class="relative inline-flex w-1.5 h-1.5 rounded-full" :class="sysMeta.dot"></span>
                    </span>
                    {{ sysMeta.label }}
                  </button>

                  <div
                    v-if="sysTipId === p.id"
                    class="absolute right-0 top-full mt-2 z-30 w-60 rounded-lg border border-slate-700 bg-slate-900/95 backdrop-blur-md p-3 shadow-2xl text-[11px] space-y-1.5"
                    @click.stop
                  >
                    <div class="flex items-center justify-between pb-1.5 mb-1 border-b border-slate-800">
                      <span class="text-slate-500">系统运行状态</span>
                      <span class="font-medium" :class="sysMeta.text">{{ sysMeta.label }}</span>
                    </div>
                    <div v-for="row in sysDetails" :key="row.k" class="flex items-center justify-between gap-2">
                      <span class="text-slate-500 shrink-0">{{ row.k }}</span>
                      <span class="font-mono text-slate-200 truncate" :title="row.v">{{ row.v }}</span>
                    </div>
                    <div v-if="sysServices.length" class="pt-1.5 mt-1 border-t border-slate-800 space-y-1">
                      <div v-for="svc in sysServices" :key="svc.name" class="flex items-center justify-between gap-2">
                        <span class="text-slate-500">{{ serviceName(svc.name) }}</span>
                        <span class="inline-flex items-center gap-1" :class="svc.ok ? 'text-emerald-300' : 'text-red-300'">
                          <span class="w-1.5 h-1.5 rounded-full" :class="svc.ok ? 'bg-emerald-400' : 'bg-red-400'"></span>
                          {{ svc.ok ? '可用' : '不可用' }}
                        </span>
                      </div>
                    </div>
                    <p v-if="sysError" class="text-red-300/90 leading-relaxed pt-1 border-t border-slate-800">状态获取失败，将自动重试</p>
                    <p v-else-if="!sysStatus" class="text-slate-500 leading-relaxed pt-1 border-t border-slate-800">暂无状态数据</p>
                    <div class="pt-1.5 mt-1 border-t border-slate-800 flex items-center justify-between">
                      <button
                        type="button"
                        class="inline-flex items-center gap-1 text-slate-400 hover:text-slate-200 transition"
                        @click.stop="refreshSystemStatus"
                      >
                        <RefreshCw class="w-3 h-3" :class="sysLoading ? 'animate-spin' : ''" /> 刷新
                      </button>
                      <span v-if="auth.isSuperAdmin" class="text-slate-500">点击查看详情 →</span>
                    </div>
                  </div>
                </div>
                <span class="px-2 py-0.5 rounded text-xs font-medium" :class="statusCls(p.status)">{{ statusLabel(p.status) }}</span>
              </div>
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
          <div class="flex p-1 rounded-lg bg-slate-950/60 border border-slate-800">
            <button
              class="flex-1 px-3 py-1.5 rounded-md text-xs font-medium transition"
              :class="importTab === 'repos' ? 'bg-indigo-500/20 text-indigo-300' : 'text-slate-500 hover:text-slate-300'"
              @click="importTab = 'repos'"
            >从我的仓库选择</button>
            <button
              class="flex-1 px-3 py-1.5 rounded-md text-xs font-medium transition"
              :class="importTab === 'url' ? 'bg-indigo-500/20 text-indigo-300' : 'text-slate-500 hover:text-slate-300'"
              @click="importTab = 'url'"
            >手动输入 URL</button>
          </div>

          <div v-if="importTab === 'repos'" class="space-y-3">
            <div v-if="repoPlatforms.length === 0" class="p-3 rounded-lg bg-amber-500/10 border border-amber-500/30 text-amber-300 text-xs leading-relaxed">
              未检测到已配置凭据的 Git 账号。请先在服务器环境变量中配置 Token（GITHUB_TOKEN / GITEE_TOKEN 等），或切换到「手动输入 URL」。
            </div>
            <template v-else>
              <div class="flex items-center justify-between gap-2">
                <div class="flex gap-1.5 flex-wrap">
                  <button
                    v-for="acc in repoPlatforms"
                    :key="acc.platform"
                    class="px-2.5 py-1 rounded-md text-[11px] border transition"
                    :class="repoPlatform === acc.platform
                      ? 'bg-indigo-500/15 border-indigo-500/50 text-indigo-300'
                      : 'border-slate-800 text-slate-400 hover:border-slate-700 hover:text-slate-300'"
                    @click="switchRepoPlatform(acc.platform)"
                  >{{ platformName(acc.platform) }}</button>
                </div>
                <button
                  class="btn-secondary py-1 px-2.5 text-xs shrink-0"
                  :disabled="batchImporting || !repoPlatform"
                  title="导入该平台账号下的全部仓库，同名项目会自动跳过"
                  @click="importAllRepos"
                >
                  <Loader2 v-if="batchImporting" class="w-3.5 h-3.5 animate-spin" />
                  <Download v-else class="w-3.5 h-3.5" />
                  {{ batchImporting ? '批量导入中...' : '导入全部' }}
                </button>
              </div>
              <div v-if="batchErr" class="p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ batchErr }}</div>
              <div v-if="batchResult" class="p-3 rounded-lg bg-slate-900/80 border border-slate-800 text-xs space-y-1">
                <p class="text-slate-300">
                  {{ platformName(batchResult.platform) }} 共 {{ batchResult.total }} 个仓库：成功导入 {{ batchResult.imported.length }}，跳过 {{ batchResult.skipped.length }}，失败 {{ batchResult.failed.length }}
                </p>
                <p v-if="batchResult.skipped.length" class="text-slate-500 break-all">已跳过：{{ batchResult.skipped.map(s => s.name).join('、') }}</p>
                <p v-if="batchResult.failed.length" class="text-red-400 break-all">失败：{{ batchResult.failed.map(f => `${f.name}（${f.error}）`).join('；') }}</p>
              </div>
              <div class="relative">
                <Search class="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
                <input v-model="repoSearch" class="input pl-9" placeholder="搜索仓库名称" />
              </div>
              <div v-if="repoLoading" class="py-6 text-xs text-slate-500 flex items-center justify-center gap-2">
                <Loader2 class="w-4 h-4 animate-spin" /> 正在加载仓库...
              </div>
              <div v-else-if="repoErr" class="p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ repoErr }}</div>
              <div v-else-if="filteredRepos.length === 0" class="py-6 text-center text-xs text-slate-600">没有匹配的仓库</div>
              <div v-else class="max-h-56 overflow-y-auto rounded-lg border border-slate-800 divide-y divide-slate-800/60">
                <button
                  v-for="r in filteredRepos"
                  :key="r.full_name"
                  class="w-full text-left px-3 py-2.5 transition"
                  :class="importForm.url === repoURL(r) ? 'bg-indigo-500/10' : 'hover:bg-slate-800/60'"
                  @click="pickRepo(r)"
                >
                  <div class="flex items-center gap-2 min-w-0">
                    <span class="text-sm text-slate-200 truncate">{{ r.full_name }}</span>
                    <span v-if="r.private" class="shrink-0 px-1.5 py-0.5 rounded text-[10px] bg-amber-500/15 text-amber-300">私有</span>
                    <Check v-if="importForm.url === repoURL(r)" class="w-4 h-4 shrink-0 text-indigo-400 ml-auto" />
                  </div>
                  <p v-if="r.description" class="mt-0.5 text-[11px] text-slate-500 truncate">{{ r.description }}</p>
                </button>
              </div>
              <button v-if="repoHasMore && !repoLoading" class="w-full btn-secondary py-1.5 text-xs" @click="loadMoreRepos">
                加载更多
              </button>
              <p v-if="importForm.url" class="text-[11px] text-slate-500 break-all">
                已选择：<span class="font-mono text-slate-300">{{ importForm.url }}</span>
              </p>
            </template>
          </div>

          <div v-else class="space-y-3">
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">仓库 URL <span class="text-red-400">*</span></label>
              <input v-model="importForm.url" placeholder="https://gitee.com/user/repo.git / https://github.com/user/repo.git / git@gitlab.com:user/repo.git" class="input" />
            </div>
            <div v-if="importEnvCred" class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center gap-2">
              <ShieldCheck class="w-4 h-4 shrink-0" />
              已检测到 {{ platformLabel }} 环境变量凭据，用户名 / Token 可留空
            </div>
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
          <div v-if="importTab === 'url'" class="grid grid-cols-2 gap-3">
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
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { Zap, Plus, Sparkles, Globe, GitBranch, X, Loader2, ShieldCheck, Settings, Wrench, LogOut, Users, Search, Check, Download, RefreshCw } from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { api, type AppStatus, type CredentialStatus, type GitAccountInfo, type ImportAllResult, type Project, type RemoteRepo } from '@/api'

const store = useAppStore()
const auth = useAuthStore()
const router = useRouter()
const modelName = ref('')
const avatarText = computed(() => (auth.user?.username || '?').slice(0, 1).toUpperCase())

onMounted(() => {
  store.loadProjects()
  store.loadStacks().catch(() => {})
  api.modelInfo().then(r => { modelName.value = r.model }).catch(() => {})
  // 系统运行状态：首次拉取 + 定时轮询
  refreshSystemStatus()
  startStatusPolling()
})

onUnmounted(() => {
  stopStatusPolling()
})

function doLogout() {
  auth.logout()
  router.replace('/login')
}

// ---------- 系统运行状态标识 ----------
const SYS_POLL_MS = 30_000
const sysStatus = ref<AppStatus | null>(null)
const sysLoading = ref(false)
const sysError = ref(false)
const sysTipId = ref<string | number | null>(null)
let sysTimer: ReturnType<typeof setInterval> | null = null

// 后端字段可能存在多种命名，统一以宽松结构读取，避免类型不匹配
const sysRaw = computed<Record<string, any>>(() => (sysStatus.value || {}) as Record<string, any>)

async function loadAppStatus(): Promise<AppStatus | null> {
  // 优先使用新增的 getAppStatus；兼容旧命名，避免接口未同步时页面报错
  const client = api as unknown as {
    getAppStatus?: () => Promise<AppStatus>
    getSystemStatus?: () => Promise<AppStatus>
  }
  if (typeof client.getAppStatus === 'function') return await client.getAppStatus()
  if (typeof client.getSystemStatus === 'function') return await client.getSystemStatus()
  return null
}

async function refreshSystemStatus() {
  if (sysLoading.value) return
  sysLoading.value = true
  try {
    const res = await loadAppStatus()
    sysStatus.value = res || null
    sysError.value = false
  } catch {
    // 拉取失败时保留上一次数据并降级提示，不阻断应用卡片渲染
    sysError.value = true
  } finally {
    sysLoading.value = false
  }
}

function startStatusPolling() {
  if (sysTimer) return
  sysTimer = setInterval(refreshSystemStatus, SYS_POLL_MS)
}

function stopStatusPolling() {
  if (sysTimer) {
    clearInterval(sysTimer)
    sysTimer = null
  }
}

// 点击状态标识：立即刷新，超管可跳转到系统配置查看详情
function onSysBadgeClick() {
  refreshSystemStatus()
  if (auth.isSuperAdmin) {
    router.push('/system/config').catch(() => {})
  }
}

type SysState = 'running' | 'degraded' | 'stopped' | 'unknown'

const SYS_META: Record<SysState, { label: string; dot: string; text: string; ring: string }> = {
  running: { label: '运行中', dot: 'bg-emerald-400', text: 'text-emerald-300', ring: 'border-emerald-500/30 bg-emerald-500/10' },
  degraded: { label: '异常', dot: 'bg-amber-400', text: 'text-amber-300', ring: 'border-amber-500/30 bg-amber-500/10' },
  stopped: { label: '离线', dot: 'bg-red-400', text: 'text-red-300', ring: 'border-red-500/30 bg-red-500/10' },
  unknown: { label: '未知', dot: 'bg-slate-500', text: 'text-slate-400', ring: 'border-slate-700 bg-slate-800/60' }
}

const sysState = computed<SysState>(() => {
  const raw = String(sysRaw.value.status || '').toLowerCase()
  if (!raw) return 'unknown'
  if (raw === 'running' || raw === 'ok' || raw === 'up' || raw === 'healthy') return 'running'
  if (raw === 'degraded' || raw === 'warn' || raw === 'warning' || raw === 'partial') return 'degraded'
  if (raw === 'stopped' || raw === 'down' || raw === 'offline' || raw === 'error') return 'stopped'
  return 'unknown'
})

const sysMeta = computed(() => SYS_META[sysState.value])

const SERVICE_LABELS: Record<string, string> = {
  runner: 'Runner', debugger: 'Debugger', generator: 'Generator', api: 'API', db: '数据库'
}
const serviceName = (k: string) => SERVICE_LABELS[k] || k

const sysDetails = computed(() => {
  const s = sysRaw.value
  const rows: { k: string; v: string }[] = []
  if (!s || !Object.keys(s).length) return rows
  const add = (k: string, v: unknown, fmt?: (x: any) => string) => {
    if (v === undefined || v === null || v === '') return
    rows.push({ k, v: fmt ? fmt(v) : String(v) })
  }
  add('运行时长', s.uptime, fmtUptime)
  add('进程 PID', s.pid)
  add('监听端口', s.port)
  add('版本', s.version)
  add('Go 版本', s.go_version ?? s.goVersion)
  add('内存占用', s.memory_mb ?? s.memoryMB ?? s.memory, fmtMemory)
  add('协程数', s.goroutines ?? s.goroutine_count)
  add('已加载项目', s.projects ?? s.project_count ?? s.projects_count)
  add('检测时间', s.checked_at ?? s.checkedAt, fmtTime)
  return rows
})

const sysServices = computed(() => {
  const raw = sysRaw.value.services
  if (!raw) return [] as { name: string; ok: boolean }[]
  if (Array.isArray(raw)) {
    return raw
      .map((it: any) => {
        const name = String(it?.name ?? it?.key ?? '')
        const ok = it?.ok ?? it?.alive ?? it?.up ?? (it?.status ? String(it.status).toLowerCase() === 'ok' : false)
        return { name, ok: !!ok }
      })
      .filter(it => !!it.name)
  }
  if (typeof raw === 'object') {
    return Object.entries(raw).map(([k, v]) => ({
      name: k,
      ok: v && typeof v === 'object' ? !!((v as any).ok ?? (v as any).alive ?? (v as any).up) : !!v
    }))
  }
  return [] as { name: string; ok: boolean }[]
})

const sysTitle = computed(() => {
  const rows = sysDetails.value.map(d => `${d.k}：${d.v}`)
  return [`系统状态：${sysMeta.value.label}`, ...rows].join('\n')
})

function fmtUptime(v: unknown): string {
  if (v === undefined || v === null || v === '') return ''
  if (typeof v === 'number') return humanDuration(v)
  const s = String(v)
  if (/^\d+(\.\d+)?$/.test(s)) return humanDuration(Number(s))
  return s
}

function humanDuration(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d) return `${d} 天 ${h} 小时`
  if (h) return `${h} 小时 ${m} 分`
  if (m) return `${m} 分 ${s % 60} 秒`
  return `${s} 秒`
}

function fmtMemory(v: any): string {
  const n = Number(v)
  if (isNaN(n)) return String(v)
  return `${n} MB`
}

function fmtTime(v?: string) {
  if (!v) return ''
  const d = new Date(v)
  if (isNaN(d.getTime())) return String(v)
  return d.toLocaleString('zh-CN', { hour12: false })
}

const showImport = ref(false)
const importing = ref(false)
const importErr = ref('')
const importForm = reactive({ url: '', name: '', branch: '', username: '', token: '' })
const credStatus = ref<CredentialStatus | null>(null)

// ---------- 从已配置的 Git 仓库中选择 ----------
const importTab = ref<'repos' | 'url'>('repos')
const repoAccounts = ref<GitAccountInfo[]>([])
const repoPlatform = ref('')
const repoSearch = ref('')
const repoItems = ref<RemoteRepo[]>([])
const repoLoading = ref(false)
const repoErr = ref('')
const repoPage = ref(1)
const repoHasMore = ref(false)
const batchImporting = ref(false)
const batchResult = ref<ImportAllResult | null>(null)
const batchErr = ref('')

const PLATFORM_LABELS: Record<string, string> = {
  gitee: 'Gitee', github: 'GitHub', gitlab: 'GitLab', gitcode: 'GitCode'
}
const platformName = (p: string) => PLATFORM_LABELS[p] || p

const repoPlatforms = computed(() => repoAccounts.value.filter(a => a.has_token))

const filteredRepos = computed(() => {
  const q = repoSearch.value.trim().toLowerCase()
  if (!q) return repoItems.value
  return repoItems.value.filter(r =>
    (r.full_name || '').toLowerCase().includes(q) || (r.name || '').toLowerCase().includes(q)
  )
})

const repoURL = (r: RemoteRepo) => r.clone_url || r.html_url

async function loadRepos(append = false) {
  if (!repoPlatform.value) return
  repoLoading.value = true
  repoErr.value = ''
  try {
    const res = await api.gitRepos({ platform: repoPlatform.value, page: repoPage.value, per_page: 50 })
    const list = res.repos || []
    repoItems.value = append ? [...repoItems.value, ...list] : list
    repoHasMore.value = !!res.has_more
  } catch (e: any) {
    if (!append) repoItems.value = []
    repoHasMore.value = false
    repoErr.value = e?.message || '加载仓库列表失败'
  } finally {
    repoLoading.value = false
  }
}

async function switchRepoPlatform(platform: string) {
  if (repoPlatform.value === platform && repoItems.value.length > 0) return
  repoPlatform.value = platform
  repoSearch.value = ''
  repoItems.value = []
  repoHasMore.value = false
  repoPage.value = 1
  batchResult.value = null
  batchErr.value = ''
  await loadRepos()
}

function loadMoreRepos() {
  if (repoLoading.value) return
  repoPage.value += 1
  loadRepos(true)
}

// 按平台批量导入全部仓库，同名项目由后端略过
async function importAllRepos() {
  if (!repoPlatform.value || batchImporting.value) return
  repoPlatform.value = repoPlatform.value
  batchImporting.value = true
  batchErr.value = ''
  batchResult.value = null
  try {
    batchResult.value = await api.importAllFromGit({ platform: repoPlatform.value })
    await store.loadProjects()
  } catch (e: any) {
    batchErr.value = e?.message || '批量导入失败'
  } finally {
    batchImporting.value = false
  }
}

function pickRepo(r: RemoteRepo) {
  importForm.url = repoURL(r)
  importForm.name = r.name || ''
  importForm.branch = r.default_branch || ''
  importErr.value = ''
}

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
  importErr.value = ''
  importForm.url = ''
  importForm.name = ''
  importForm.branch = ''
  importForm.username = ''
  importForm.token = ''
  importTab.value = 'repos'
  repoSearch.value = ''
  repoItems.value = []
  repoHasMore.value = false
  repoPage.value = 1
  repoErr.value = ''
  batchResult.value = null
  batchErr.value = ''
  if (!credStatus.value) {
    api.credentialStatus()
      .then(s => { credStatus.value = s })
      .catch(() => {})
  }
  initRepoPicker()
}

async function initRepoPicker() {
  if (!repoAccounts.value.length) {
    try {
      const acc = await api.gitAccounts()
      repoAccounts.value = acc.accounts || []
    } catch {
      // 读取账号失败时回退到手动输入
    }
  }
  const platforms = repoPlatforms.value
  if (platforms.length === 0) {
    importTab.value = 'url'
    return
  }
  const target = platforms.find(p => p.platform === repoPlatform.value) || platforms[0]
  repoPlatform.value = target.platform
  await loadRepos()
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

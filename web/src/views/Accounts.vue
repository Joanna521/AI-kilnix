<template>
  <div class="min-h-full">
    <header class="border-b border-slate-800 bg-slate-950/80 backdrop-blur sticky top-0 z-10">
      <div class="max-w-6xl mx-auto px-6 py-4 flex items-center gap-4">
        <router-link to="/" class="text-slate-500 hover:text-slate-300"><ArrowLeft class="w-5 h-5" /></router-link>
        <div class="w-9 h-9 rounded-lg bg-cyan-500/15 border border-cyan-500/30 flex items-center justify-center">
          <Users class="w-5 h-5 text-cyan-400" />
        </div>
        <div class="flex-1">
          <h1 class="text-lg font-semibold">账号管理</h1>
          <p class="text-xs text-slate-500">Git 账号（来自服务器环境变量）与应用仓库目录</p>
        </div>
        <span class="tag bg-slate-800 text-slate-400">{{ auth.roleLabel }}</span>
      </div>
    </header>

    <main class="max-w-6xl mx-auto px-6 py-8 space-y-6">
      <div v-if="msg" class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-sm">{{ msg }}</div>
      <div v-if="error" class="p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-sm">{{ error }}</div>

      <!-- Git 账号 -->
      <section class="card p-6">
        <div class="flex items-start justify-between gap-4 mb-5">
          <div>
            <h2 class="text-base font-semibold flex items-center gap-2"><KeyRound class="w-4 h-4 text-cyan-400" /> Git 账号</h2>
            <p class="text-xs text-slate-500 mt-1">
              账号名与凭据读取自服务器环境变量，Token 不会在页面展示。
              <span class="text-slate-600">修改环境变量后需重启 Kilnix 服务才会生效。</span>
            </p>
          </div>
          <button class="btn-secondary shrink-0" :disabled="loading" @click="refreshAll">
            <RefreshCw class="w-4 h-4" :class="{ 'animate-spin': loading }" /> 刷新
          </button>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3">
          <div
            v-for="acc in accounts?.accounts || []"
            :key="acc.platform"
            class="rounded-lg border p-4"
            :class="acc.has_token ? 'border-emerald-500/30 bg-emerald-500/5' : 'border-slate-800 bg-slate-900/40'"
          >
            <div class="flex items-center justify-between mb-2">
              <span class="text-sm font-semibold text-slate-200">{{ platformLabel(acc.platform) }}</span>
              <span
                class="px-2 py-0.5 rounded text-[11px] font-medium"
                :class="acc.has_token ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-500'"
              >{{ acc.has_token ? '已配置凭据' : '未配置' }}</span>
            </div>
            <p class="text-xs text-slate-500 mb-1">账号名</p>
            <p class="text-sm font-mono truncate" :class="displayUsername(acc) ? 'text-slate-200' : 'text-slate-600'" :title="displayUsername(acc)">
              {{ displayUsername(acc) || '未设置' }}
            </p>
            <p v-if="acc.token_env" class="text-[11px] text-slate-600 mt-2 font-mono">凭据来源：{{ acc.token_env }}</p>
            <button
              class="mt-3 w-full px-2 py-1.5 rounded-md text-[11px] border transition"
              :class="acc.has_token
                ? 'border-slate-700 text-slate-300 hover:border-cyan-500/60 hover:text-cyan-300'
                : 'border-slate-800 text-slate-600 cursor-not-allowed'"
              :disabled="!acc.has_token || testingPlatform !== ''"
              @click="testAccount(acc)"
            >
              {{ testingPlatform === acc.platform ? '检测中...' : '测试 Token 有效性' }}
            </button>
            <p
              v-if="testResults[acc.platform]"
              class="mt-2 text-[11px] leading-relaxed"
              :class="testResults[acc.platform]?.ok ? 'text-emerald-300' : 'text-red-300'"
            >
              {{ testResults[acc.platform]?.message }}
            </p>
          </div>
        </div>

        <p class="text-[11px] text-slate-500 mt-4">
          通用账号名（GIT_USERNAME）：
          <span class="font-mono text-slate-300">{{ accounts?.generic_username || '未设置' }}</span>
          <span class="text-slate-600"> · 各平台也支持 GITHUB_USERNAME / GITEE_USERNAME / GITLAB_USERNAME / GITCODE_USERNAME</span>
        </p>
      </section>

      <!-- 应用仓库目录 -->
      <section class="card p-6">
        <div class="flex items-start justify-between gap-4 mb-5">
          <div>
            <h2 class="text-base font-semibold flex items-center gap-2"><FolderGit2 class="w-4 h-4 text-indigo-400" /> 应用仓库目录</h2>
            <p class="text-xs text-slate-500 mt-1">
              共 {{ overview.length }} 个应用，未绑定远端仓库的应用可直接同步到 Git。
            </p>
          </div>
        </div>

        <div v-if="loading && overview.length === 0" class="text-center py-10 text-sm text-slate-500 flex items-center justify-center gap-2">
          <Loader2 class="w-4 h-4 animate-spin" /> 加载中...
        </div>

        <div v-else-if="overview.length === 0" class="text-center py-10 text-sm text-slate-600">
          还没有应用
        </div>

        <div v-else class="overflow-x-auto">
          <table class="w-full text-sm">
            <thead>
              <tr class="text-left text-xs text-slate-500 border-b border-slate-800">
                <th class="py-2 pr-4 font-medium">应用</th>
                <th class="py-2 pr-4 font-medium">仓库目录</th>
                <th class="py-2 pr-4 font-medium">分支</th>
                <th class="py-2 pr-4 font-medium">Git 状态</th>
                <th class="py-2 font-medium text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in overview" :key="p.id" class="border-b border-slate-800/60 last:border-0">
                <td class="py-3 pr-4">
                  <div class="font-medium text-slate-200">{{ p.name }}</div>
                  <div class="text-[11px] text-slate-500">{{ appTypeLabel(p.app_type) }}</div>
                </td>
                <td class="py-3 pr-4 max-w-[280px]">
                  <span class="font-mono text-xs text-slate-400 block truncate" :title="p.git_path">{{ p.git_path }}</span>
                </td>
                <td class="py-3 pr-4 text-xs text-slate-400 font-mono">{{ p.branch || '—' }}</td>
                <td class="py-3 pr-4">
                  <template v-if="p.bound">
                    <span class="px-2 py-0.5 rounded text-[11px] bg-emerald-500/15 text-emerald-300">已绑定</span>
                    <a
                      v-if="isHttpURL(p.remote_url)"
                      :href="p.remote_url"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="block mt-1 text-[11px] text-indigo-300 hover:text-indigo-200 truncate max-w-[240px]"
                      :title="p.remote_url"
                    >{{ p.remote_url }}</a>
                    <span v-else class="block mt-1 text-[11px] text-slate-500 font-mono truncate max-w-[240px]" :title="p.remote_url">{{ p.remote_url }}</span>
                  </template>
                  <span v-else class="px-2 py-0.5 rounded text-[11px] bg-amber-500/15 text-amber-300">未绑定仓库</span>
                </td>
                <td class="py-3 text-right">
                  <button v-if="!p.bound" class="btn-primary py-1 px-3 text-xs" @click="openSync(p)">
                    同步到 Git
                  </button>
                  <a v-else-if="isHttpURL(p.remote_url)" :href="p.remote_url" target="_blank" rel="noopener noreferrer" class="btn-secondary py-1 px-3 text-xs inline-flex items-center gap-1">
                    <ExternalLink class="w-3.5 h-3.5" /> 打开仓库
                  </a>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </main>

    <!-- 同步到 Git 对话框 -->
    <div
      v-if="syncTarget"
      class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4"
      @click.self="closeSync"
    >
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-lg p-6 shadow-2xl">
        <div class="flex items-center justify-between mb-4">
          <h3 class="text-lg font-semibold flex items-center gap-2">
            <GitBranch class="w-5 h-5 text-indigo-400" /> 同步到 Git
          </h3>
          <button class="text-slate-500 hover:text-slate-200" @click="closeSync">
            <X class="w-5 h-5" />
          </button>
        </div>

        <div class="mb-4 p-3 rounded-lg bg-slate-950/60 border border-slate-800">
          <p class="text-sm text-slate-200 font-medium">{{ syncTarget.name }}</p>
          <p class="text-[11px] text-slate-500 font-mono mt-1 break-all">{{ syncTarget.git_path }}</p>
        </div>

        <div v-if="!hasAnyCredential" class="mb-4 p-3 rounded-lg bg-amber-500/10 border border-amber-500/30 text-amber-300 text-xs">
          服务器环境变量中未检测到 Git 凭据。请先配置 GITHUB_TOKEN / GITEE_TOKEN / GITLAB_TOKEN / GITCODE_TOKEN 或 GIT_TOKEN。
        </div>

        <div class="space-y-4">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">新建远端仓库到</label>
            <select v-model="syncForm.platform" class="input">
              <option
                v-for="opt in platformOptions"
                :key="opt.value"
                :value="opt.value"
                :disabled="!opt.hasToken"
              >{{ opt.label }}{{ opt.hasToken ? '' : '（未配置凭据）' }}</option>
            </select>
            <p class="text-[11px] text-slate-600 mt-1">使用环境变量中的账号与凭据自动创建同名仓库。</p>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="text-xs font-medium text-slate-400 mb-1 block">组织 / 用户名（可空）</label>
              <input v-model="syncForm.owner" class="input" placeholder="默认当前账号" />
            </div>
            <label class="flex items-end gap-2 pb-2 text-xs text-slate-400 cursor-pointer">
              <input v-model="syncForm.private" type="checkbox" class="accent-indigo-500" />
              私有仓库
            </label>
          </div>

          <div class="flex items-center gap-2 text-[11px] text-slate-600">
            <span class="flex-1 border-t border-slate-800"></span>
            或绑定已有仓库
            <span class="flex-1 border-t border-slate-800"></span>
          </div>

          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">已有仓库地址（可空）</label>
            <input v-model="syncForm.remote_url" class="input font-mono" placeholder="https://gitee.com/user/repo.git" />
          </div>
        </div>

        <div v-if="syncErr" class="mt-4 p-2.5 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ syncErr }}</div>

        <div class="flex justify-end gap-2 mt-6">
          <button class="btn-secondary" :disabled="syncing" @click="closeSync">取消</button>
          <button class="btn-primary" :disabled="syncing" @click="doSync">
            {{ syncing ? '同步中...' : '开始同步' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import {
  ArrowLeft, Users, KeyRound, FolderGit2, RefreshCw, Loader2, ExternalLink, GitBranch, X
} from 'lucide-vue-next'
import { api, type GitAccounts, type GitAccountInfo, type ProjectGitInfo, type TokenTestResult } from '@/api'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()

const loading = ref(false)
const error = ref('')
const msg = ref('')
const accounts = ref<GitAccounts | null>(null)
const overview = ref<ProjectGitInfo[]>([])

const PLATFORM_LABELS: Record<string, string> = {
  gitee: 'Gitee', github: 'GitHub', gitlab: 'GitLab', gitcode: 'GitCode'
}
const platformLabel = (p: string) => PLATFORM_LABELS[p] || p

const APP_TYPE_LABELS: Record<string, string> = {
  web: 'Web 网站', wechat: '微信小程序', android: '安卓应用', windows: 'Windows 桌面'
}
const appTypeLabel = (t?: string) => APP_TYPE_LABELS[t || 'web'] || 'Web 网站'

const platformOptions = computed(() =>
  (accounts.value?.accounts || []).map(a => ({
    value: a.platform,
    label: platformLabel(a.platform),
    hasToken: a.has_token
  }))
)

const hasAnyCredential = computed(() =>
  (accounts.value?.accounts || []).some(a => a.has_token)
)

// ---------- Token 有效性检测 ----------
const testingPlatform = ref('')
const testResults = reactive<Record<string, TokenTestResult | null>>({})

/** PAT 认证使用的占位用户名，不作为真实账号名展示 */
const PLACEHOLDER_USERNAMES = new Set(['x-access-token', 'oauth2'])

/** 优先展示 Token 检测接口识别到的账号名 */
function displayUsername(acc: GitAccountInfo): string {
  const detected = testResults[acc.platform]?.username
  if (detected) return detected
  return PLACEHOLDER_USERNAMES.has(acc.username) ? '' : acc.username
}

async function testAccount(acc: GitAccountInfo) {
  if (!acc.has_token || testingPlatform.value) return
  testingPlatform.value = acc.platform
  testResults[acc.platform] = null
  try {
    testResults[acc.platform] = await api.testGitToken(acc.platform)
  } catch (e: any) {
    testResults[acc.platform] = {
      platform: acc.platform,
      ok: false,
      username: '',
      message: e?.message || '检测失败',
      source: 'env'
    }
  } finally {
    testingPlatform.value = ''
  }
}

function isHttpURL(url: string): boolean {
  return /^https?:\/\//i.test(url || '')
}

async function refreshAll() {
  loading.value = true
  error.value = ''
  try {
    const [acc, ov] = await Promise.all([api.gitAccounts(), api.gitOverview()])
    accounts.value = acc
    overview.value = ov.projects || []
  } catch (e: any) {
    error.value = e?.message || '加载账号信息失败'
  } finally {
    loading.value = false
  }
}

onMounted(refreshAll)

// ---------- 同步到 Git ----------
const syncTarget = ref<ProjectGitInfo | null>(null)
const syncing = ref(false)
const syncErr = ref('')
const syncForm = reactive({
  platform: 'gitee',
  owner: '',
  private: true,
  remote_url: ''
})

function openSync(p: ProjectGitInfo) {
  syncTarget.value = p
  syncErr.value = ''
  syncForm.platform = platformOptions.value.find(o => o.hasToken)?.value || 'gitee'
  syncForm.owner = ''
  syncForm.private = true
  syncForm.remote_url = ''
}

function closeSync() {
  if (syncing.value) return
  syncTarget.value = null
}

async function doSync() {
  if (!syncTarget.value || syncing.value) return
  syncErr.value = ''

  const remoteURL = syncForm.remote_url.trim()
  if (!remoteURL) {
    const opt = platformOptions.value.find(o => o.value === syncForm.platform)
    if (!opt || !opt.hasToken) {
      syncErr.value = `未配置 ${platformLabel(syncForm.platform)} 凭据，请先设置对应环境变量，或填写已有仓库地址`
      return
    }
  }

  const name = syncTarget.value.name
  syncing.value = true
  try {
    const res = await api.syncGit(syncTarget.value.id, {
      platform: syncForm.platform,
      owner: syncForm.owner.trim() || undefined,
      private: syncForm.private,
      remote_url: remoteURL || undefined
    })
    syncTarget.value = null
    msg.value = res.created
      ? `已为「${name}」创建远端仓库并推送：${res.remote_url}`
      : `已将「${name}」绑定远端仓库并推送：${res.remote_url}`
    window.setTimeout(() => { msg.value = '' }, 5000)
    await refreshAll()
  } catch (e: any) {
    syncErr.value = e?.message || '同步失败'
  } finally {
    syncing.value = false
  }
}
</script>

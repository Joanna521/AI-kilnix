<template>
  <div class="h-full flex flex-col">
    <!-- Top bar -->
    <header class="flex items-center gap-4 px-6 py-3 border-b border-slate-800 bg-slate-950/80 backdrop-blur shrink-0">
      <router-link to="/" class="text-slate-500 hover:text-slate-300">
        <ArrowLeft class="w-5 h-5" />
      </router-link>
      <div class="w-8 h-8 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
        <Globe class="w-4 h-4 text-indigo-400" />
      </div>
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2">
          <h1 class="font-semibold truncate">{{ store.current?.name }}</h1>
          <span class="px-2 py-0.5 rounded text-xs font-medium" :class="statusCls(store.current?.status || '')">{{ statusLabel(store.current?.status || '') }}</span>
          <span class="px-2 py-0.5 rounded text-xs bg-slate-800 text-slate-400">{{ appTypeLabel }}</span>
        </div>
        <div class="text-xs text-slate-500 font-mono truncate">{{ store.current?.git_path }}</div>
      </div>
      <span class="text-xs text-slate-500 font-mono">{{ branch }}</span>
      <span class="text-xs text-slate-500">PRD {{ store.current?.current_prd_version }}</span>

      <!-- Git 操作 -->
      <div class="relative">
        <button @click="showGitMenu = !showGitMenu" class="btn-secondary flex items-center gap-1.5 py-1.5 px-3">
          <GitBranch class="w-4 h-4" /> Git
          <ChevronDown class="w-3 h-3" />
        </button>
        <div v-if="showGitMenu" class="absolute right-0 mt-2 w-64 bg-slate-900 border border-slate-700 rounded-lg shadow-xl z-20 overflow-hidden" @click.stop>
          <button @click="openAddRemote()" class="w-full text-left px-4 py-2.5 text-sm hover:bg-slate-800 flex items-center gap-2">
            <Plus class="w-4 h-4 text-indigo-400" /> 添加 Remote
          </button>
          <div class="border-t border-slate-800"></div>
          <div class="px-4 py-2 text-xs text-slate-500 font-medium">当前 Remotes</div>
          <div v-if="remotes.length === 0" class="px-4 py-3 text-xs text-slate-600">还没有 remote</div>
          <div v-for="r in remotes" :key="r.name" class="px-4 py-2 text-xs font-mono border-t border-slate-800/50">
            <div class="text-slate-300 flex items-center justify-between">
              <span class="font-semibold">{{ r.name }}</span>
              <button @click="openPush(r.name)" class="text-indigo-400 hover:text-indigo-300 text-xs flex items-center gap-1">
                <Upload class="w-3 h-3" /> Push
              </button>
            </div>
            <div class="text-slate-600 truncate">{{ r.urls[0] }}</div>
          </div>
          <button v-if="remotes.length > 0" @click="openPush(remotes[0].name)" class="w-full text-left px-4 py-2.5 text-sm hover:bg-slate-800 flex items-center gap-2 border-t border-slate-800 text-indigo-400">
            <Upload class="w-4 h-4" /> Push 到 {{ remotes[0].name }}
          </button>
        </div>
      </div>
    </header>

    <!-- 添加 Remote 对话框 -->
    <div v-if="showAddRemote" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="showAddRemote = false">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-sm p-6">
        <h3 class="text-base font-semibold mb-4 flex items-center gap-2"><Plus class="w-4 h-4 text-indigo-400" /> 添加 Remote</h3>
        <div class="space-y-3">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">名称</label>
            <input v-model="remoteForm.name" class="input" placeholder="origin" />
          </div>
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">URL</label>
            <input v-model="remoteForm.url" class="input" placeholder="https://gitee.com/user/repo.git" />
          </div>
        </div>
        <div v-if="remoteErr" class="mt-3 p-2 rounded bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ remoteErr }}</div>
        <div class="flex justify-end gap-2 mt-5">
          <button @click="showAddRemote = false" class="btn-secondary">取消</button>
          <button @click="doAddRemote" class="btn-primary" :disabled="!remoteForm.name || !remoteForm.url">确定</button>
        </div>
      </div>
    </div>

    <!-- Push 对话框 -->
    <div v-if="showPush" class="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" @click.self="showPush = false">
      <div class="bg-slate-900 border border-slate-700 rounded-xl w-full max-w-sm p-6">
        <h3 class="text-base font-semibold mb-4 flex items-center gap-2"><Upload class="w-4 h-4 text-indigo-400" /> Push 到 {{ pushRemote }}</h3>
        <p class="text-xs text-slate-500 mb-4">推送到 <span class="font-mono text-slate-300">{{ currentRemoteURL }}</span></p>
        <div v-if="pushEnvCred" class="mb-3 p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center gap-2">
          <ShieldCheck class="w-4 h-4 shrink-0" />
          已检测到环境变量凭据，用户名 / Token 可留空
        </div>
        <div class="space-y-3">
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">用户名</label>
            <input v-model="pushForm.username" class="input" :placeholder="pushEnvCred ? '使用环境变量凭据' : 'Gitee 用户名'" />
          </div>
          <div>
            <label class="text-xs font-medium text-slate-400 mb-1 block">Access Token</label>
            <input v-model="pushForm.token" type="password" class="input" :placeholder="pushEnvCred ? '使用环境变量凭据' : 'Private 仓库需要 PAT'" />
          </div>
        </div>
        <div v-if="pushMsg" class="mt-3 p-2 rounded text-xs" :class="pushMsgOk ? 'bg-emerald-500/10 border border-emerald-500/30 text-emerald-300' : 'bg-red-500/10 border border-red-500/30 text-red-300'">{{ pushMsg }}</div>
        <div class="flex justify-end gap-2 mt-5">
          <button @click="showPush = false" class="btn-secondary" :disabled="pushing">取消</button>
          <button @click="doPush" class="btn-primary" :disabled="pushing">
            {{ pushing ? 'Pushing...' : '推送' }}
          </button>
        </div>
      </div>
    </div>

    <!-- Main 3 columns -->
    <div class="flex-1 flex min-h-0">
      <!-- Left: Evolutions timeline -->
      <aside class="w-72 border-r border-slate-800 flex flex-col min-h-0 shrink-0">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
          <h2 class="text-sm font-semibold text-slate-300 flex items-center gap-2">
            <History class="w-4 h-4 text-indigo-400" /> 演进历史
          </h2>
          <button class="text-slate-500 hover:text-slate-300 p-1 rounded hover:bg-slate-800" @click="store.refreshCurrent()">
            <RefreshCw class="w-3.5 h-3.5" />
          </button>
        </div>
        <div class="flex-1 overflow-y-auto p-3 space-y-2">
          <div
            v-for="e in store.evolutions" :key="e.id"
            class="p-3 rounded-lg border border-slate-800 hover:border-slate-700 cursor-pointer transition-all"
            :class="{ 'border-indigo-500/50 bg-indigo-500/5': selectedEvo?.id === e.id }"
            @click="selectedEvo = e"
          >
            <div class="flex items-center justify-between mb-1.5">
              <span :class="tagCls(e.trigger_type)">{{ triggerLabel(e.trigger_type) }}</span>
              <span class="text-[10px] text-slate-600">{{ timeAgo(e.created_at) }}</span>
            </div>
            <p class="text-xs text-slate-400 line-clamp-2 mb-2">{{ e.trigger_text }}</p>
            <div class="flex items-center gap-2 text-[10px] text-slate-600 font-mono">
              <span>{{ shortHash(e.commit_hash) }}</span>
              <span v-if="e.build_status === 'success'" class="text-emerald-500">✓</span>
              <span v-else-if="e.build_status === 'failed'" class="text-red-500">✗</span>
            </div>
          </div>
          <div v-if="store.evolutions.length === 0" class="text-center py-10 text-sm text-slate-600">
            还没有演进记录
          </div>
        </div>
      </aside>

      <!-- Middle: PRD + Code 预览 -->
      <section class="flex-1 flex flex-col min-w-0 min-h-0">
        <div class="flex items-center gap-1 px-4 py-2 border-b border-slate-800 shrink-0">
          <button
            v-for="t in tabs" :key="t.key" type="button"
            class="px-3 py-1.5 text-sm rounded-md transition"
            :class="activeTab === t.key ? 'bg-slate-800 text-slate-100' : 'text-slate-500 hover:text-slate-300'"
            @click="activeTab = t.key"
          >{{ t.label }}</button>
        </div>

        <!-- PRD -->
        <div v-if="activeTab === 'prd'" class="flex-1 overflow-auto p-6">
          <div class="max-w-2xl mx-auto">
            <pre class="text-sm font-mono text-slate-300 bg-slate-900/80 border border-slate-800 rounded-lg p-4 overflow-auto">{{ prdContent }}</pre>
          </div>
        </div>

        <!-- 系统详细设计图 -->
        <div v-else-if="activeTab === 'design'" class="flex-1 overflow-auto p-6">
          <div class="max-w-4xl mx-auto">
            <div class="flex items-start justify-between gap-4 mb-5">
              <div class="min-w-0">
                <h3 class="text-base font-semibold text-slate-200 flex items-center gap-2">
                  <Network class="w-4 h-4 text-indigo-400" /> 系统详细设计
                </h3>
                <p class="text-xs text-slate-500 mt-1">{{ design?.overview || '基于当前技术栈与需求，生成系统架构图、功能模块图、数据模型图与核心流程时序图。' }}</p>
                <p v-if="design" class="text-[11px] text-slate-600 mt-1">生成时间 {{ design.generated_at }} · 模型 {{ design.model }}</p>
              </div>
              <button class="btn-primary shrink-0" :disabled="designLoading" @click="generateDesign">
                <Loader2 v-if="designLoading" class="w-4 h-4 animate-spin" />
                <Sparkles v-else class="w-4 h-4" />
                {{ designLoading ? '生成中...' : design ? '重新生成' : '生成设计图' }}
              </button>
            </div>

            <div v-if="designErr" class="mb-4 p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-sm">{{ designErr }}</div>

            <div v-if="designLoading" class="card p-12 text-center">
              <Loader2 class="w-8 h-8 mx-auto mb-3 text-indigo-400 animate-spin" />
              <p class="text-sm text-slate-300">AI 正在生成系统详细设计图</p>
              <p class="text-xs text-slate-500 mt-1">通常需要 30-90 秒，请稍候...</p>
            </div>
            <div v-else-if="!design" class="card p-12 text-center">
              <Network class="w-10 h-10 mx-auto mb-3 text-slate-700" />
              <p class="text-sm text-slate-400 mb-1">还没有系统设计图</p>
              <p class="text-xs text-slate-500">根据当前技术栈与核心功能，自动生成架构、模块、数据模型与流程设计图。</p>
            </div>
            <div v-else class="space-y-4">
              <div v-for="(d, i) in design.diagrams" :key="d.title + i" class="card p-5">
                <div class="flex items-center justify-between gap-3 mb-1">
                  <h4 class="text-sm font-semibold text-slate-200">{{ d.title }}</h4>
                  <span class="text-[10px] px-2 py-0.5 rounded bg-slate-800 text-slate-400 shrink-0">{{ diagramTypeLabel(d.type) }}</span>
                </div>
                <p v-if="d.description" class="text-xs text-slate-500 mb-3">{{ d.description }}</p>
                <div :id="`design-diagram-${i}`" class="overflow-x-auto bg-slate-950/60 border border-slate-800 rounded-lg p-3 [&_svg]:max-w-full [&_svg]:h-auto"></div>
              </div>
            </div>
          </div>
        </div>

        <!-- Code diff -->
        <div v-else-if="activeTab === 'diff'" class="flex-1 overflow-auto">
          <div v-if="diffLoading" class="p-10 text-center text-slate-500">加载 diff...</div>
          <pre v-else-if="diffContent" class="text-xs font-mono leading-relaxed p-4 overflow-auto">{{ diffContent }}</pre>
          <div v-else class="p-10 text-center text-slate-500">
            <FileQuestion class="w-10 h-10 mx-auto mb-3 text-slate-700" />
            <p class="text-sm">点击左侧演进记录，查看对应的 Git Diff</p>
          </div>
        </div>

        <!-- Git log -->
        <div v-else-if="activeTab === 'git'" class="flex-1 overflow-auto p-4">
          <div v-if="store.evolutions.length === 0" class="text-center py-10 text-slate-500 text-sm">暂无记录</div>
          <div v-for="e in store.evolutions" :key="'git-' + e.id" class="flex items-center gap-3 py-2 border-b border-slate-800">
            <GitCommit class="w-4 h-4 text-slate-600 shrink-0" />
            <span class="font-mono text-xs text-indigo-400 shrink-0">{{ shortHash(e.commit_hash) }}</span>
            <span class="text-sm text-slate-300 truncate">{{ e.trigger_text }}</span>
            <span class="text-xs text-slate-600 ml-auto shrink-0">{{ e.created_at.slice(0, 16) }}</span>
          </div>
        </div>

        <!-- Tech stack -->
        <div v-else-if="activeTab === 'stack'" class="flex-1 overflow-auto p-6">
          <div class="max-w-2xl mx-auto space-y-6">
            <div v-if="!currentStack" class="text-sm text-slate-500">
              当前技术栈：<span class="font-mono">{{ store.current?.tech_stack }}</span>（暂无明细）
            </div>
            <template v-else>
              <div>
                <h3 class="text-base font-semibold text-slate-200">后端 · {{ currentStack.name }}</h3>
                <p class="text-xs text-slate-500 mt-1">{{ currentStack.summary }}</p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedComponents" :key="g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-slate-500 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="store.current?.app_type === 'web' && currentFrontend">
              <div class="pt-4 border-t border-slate-800">
                <h3 class="text-base font-semibold text-slate-200">前端 · {{ currentFrontend.name }} {{ currentFrontend.version }}</h3>
                <p class="text-xs text-slate-500 mt-1">{{ currentFrontend.summary }}<span v-if="currentUIName"> · UI：{{ currentUIName }}</span></p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedFrontendComponents" :key="g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-slate-800 text-slate-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-slate-500 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>

            <template v-if="customTechItems.length > 0">
              <div class="pt-4 border-t border-slate-800">
                <h3 class="text-base font-semibold text-slate-200">自定义技术选型</h3>
                <p class="text-xs text-slate-500 mt-1">创建项目时手动覆盖的技术名与版本</p>
              </div>
              <div class="space-y-2">
                <div v-for="g in groupedCustomTech" :key="'custom-' + g.category" class="flex gap-3">
                  <span class="w-20 shrink-0 text-xs text-slate-500">{{ g.label }}</span>
                  <div class="flex flex-wrap gap-1.5">
                    <span
                      v-for="c in g.items" :key="c.name + c.version"
                      class="px-2 py-0.5 rounded bg-indigo-500/15 text-indigo-300 text-xs"
                      :title="c.note || ''"
                    >
                      {{ c.name }}<span class="text-indigo-400/70 ml-1">{{ c.version }}</span>
                    </span>
                  </div>
                </div>
              </div>
            </template>
          </div>
        </div>
      </section>

      <!-- Right: Chat / Evolve -->
      <aside class="w-80 border-l border-slate-800 flex flex-col shrink-0 min-h-0">
        <div class="px-4 py-3 border-b border-slate-800 flex items-center gap-2">
          <MessageSquare class="w-4 h-4 text-fuchsia-400" />
          <h2 class="text-sm font-semibold text-slate-300">AI 演进</h2>
        </div>

        <!-- Messages -->
        <div class="flex-1 overflow-y-auto p-4 space-y-3">
          <div v-if="messages.length === 0" class="text-center py-8">
            <div class="w-12 h-12 mx-auto rounded-xl bg-gradient-to-br from-indigo-500/20 to-fuchsia-500/20 flex items-center justify-center mb-3">
              <Bot class="w-6 h-6 text-indigo-400" />
            </div>
            <p class="text-xs text-slate-500">告诉 Kilnix 你想怎么演进这个项目</p>
          </div>

          <div v-for="(m, i) in messages" :key="i" class="flex gap-2" :class="m.role === 'user' ? 'justify-end' : ''">
            <div
              class="max-w-[85%] px-3 py-2 rounded-lg text-sm whitespace-pre-wrap"
              :class="m.role === 'user'
                ? 'bg-indigo-500/20 text-indigo-100 border border-indigo-500/30'
                : 'bg-slate-800/80 text-slate-300 border border-slate-700'"
            >{{ m.content }}</div>
          </div>

          <div v-if="evolving" class="flex gap-2">
            <div class="px-3 py-2 rounded-lg text-sm bg-slate-800/80 border border-slate-700 flex items-center gap-2">
              <Loader2 class="w-3.5 h-3.5 animate-spin text-indigo-400" />
              <span class="text-slate-400">{{ elapsedText }}</span>
            </div>
          </div>
        </div>

        <!-- Input -->
        <div class="p-3 border-t border-slate-800 space-y-2">
          <select v-model="triggerType" class="input">
            <option value="maintain">🔧 维护（修改现有功能）</option>
            <option value="create">✨ 新增（全新功能）</option>
            <option value="fix">🐛 修复（报错/异常）</option>
            <option value="refactor">♻️ 重构（优化结构）</option>
          </select>
          <div class="flex gap-2">
            <textarea
              v-model="instruction"
              class="input min-h-[80px] resize-none flex-1"
              placeholder="例如：给博客加一个标签分类页面"
              @keydown.enter.exact.prevent="send"
            ></textarea>
            <button class="btn-primary self-end" :disabled="!instruction.trim() || evolving" @click="send">
              <Send class="w-4 h-4" />
            </button>
          </div>
          <div class="flex flex-wrap gap-1.5">
            <button
              v-for="q in quickPrompts" :key="q" type="button"
              class="text-[11px] px-2 py-1 rounded bg-slate-800 hover:bg-slate-700 text-slate-400 hover:text-slate-200 transition"
              @click="instruction = q"
            >{{ q }}</button>
          </div>
        </div>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, computed, ref, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import {
  ArrowLeft, Globe, History, RefreshCw, GitCommit, FileQuestion,
  MessageSquare, Bot, Send, Loader2, GitBranch, ChevronDown, Plus, Upload, X, ShieldCheck,
  Network, Sparkles
} from 'lucide-vue-next'
import mermaid from 'mermaid'
import { useAppStore } from '@/stores/app'
import { api, type Evolution, type CredentialStatus, type TechComponent, type DesignResult, type CustomTechItem } from '@/api'

const route = useRoute()
const store = useAppStore()
const projectId = computed(() => Number(route.params.id))

mermaid.initialize({ startOnLoad: false, theme: 'dark', securityLevel: 'loose' })

const APP_TYPE_LABELS: Record<string, string> = {
  web: 'Web 网站', wechat: '微信小程序', android: '安卓应用', windows: 'Windows 桌面'
}
const appTypeLabel = computed(() => APP_TYPE_LABELS[store.current?.app_type || 'web'] || 'Web 网站')

// ---------- Git (Remote + Push) ----------
const showGitMenu = ref(false)
const showAddRemote = ref(false)
const showPush = ref(false)
const remotes = ref<{ name: string; urls: string[] }[]>([])
const branch = ref('main')
const remoteForm = ref({ name: 'origin', url: '' })
const remoteErr = ref('')
const pushRemote = ref('')
const pushForm = ref({ username: '', token: '' })
const pushMsg = ref('')
const pushMsgOk = ref(true)
const pushing = ref(false)
const credStatus = ref<CredentialStatus | null>(null)

const currentRemoteURL = computed(() => {
  const r = remotes.value.find(x => x.name === pushRemote.value)
  return r?.urls?.[0] || ''
})

// 当前 remote 平台是否已配置环境变量凭据
const pushEnvCred = computed(() => {
  const s = credStatus.value
  if (!s) return false
  const u = currentRemoteURL.value.toLowerCase()
  let p = ''
  if (u.includes('gitee.com')) p = 'gitee'
  else if (u.includes('github.com')) p = 'github'
  else if (u.includes('gitcode.com')) p = 'gitcode'
  else if (u.includes('gitlab')) p = 'gitlab'
  if (p) return !!(s as any)[p]
  return s.generic
})

async function loadGit() {
  try {
    remotes.value = await api.listRemotes(projectId.value)
  } catch {}
  try {
    const b = await api.currentBranch(projectId.value)
    branch.value = b.branch
  } catch {}
}

function openAddRemote() { showGitMenu.value = false; remoteErr.value = ''; remoteForm.value = { name: 'origin', url: '' }; showAddRemote.value = true }

async function doAddRemote() {
  remoteErr.value = ''
  try {
    await api.addRemote(projectId.value, remoteForm.value.name, remoteForm.value.url)
    showAddRemote.value = false
    await loadGit()
  } catch (e: any) {
    remoteErr.value = e.message
  }
}

function openPush(name: string) {
  showGitMenu.value = false
  pushMsg.value = ''
  pushForm.value = { username: '', token: '' }
  pushRemote.value = name
  showPush.value = true
  if (!credStatus.value) {
    api.credentialStatus()
      .then(s => { credStatus.value = s })
      .catch(() => {})
  }
}

async function doPush() {
  pushMsg.value = ''
  pushing.value = true
  try {
    const r = await api.push(projectId.value, pushRemote.value, pushForm.value.username, pushForm.value.token)
    pushMsg.value = `✅ 推送成功! commit: ${(r.commit || '').slice(0, 8)}`
    pushMsgOk.value = true
    await store.refreshCurrent()
  } catch (e: any) {
    pushMsg.value = '❌ ' + e.message
    pushMsgOk.value = false
  } finally {
    pushing.value = false
  }
}

onMounted(async () => {
  store.loadStacks().catch(() => {})
  await store.openProject(projectId.value)
  if (store.evolutions.length > 0) selectedEvo.value = store.evolutions[0]
  await loadGit()
})

watch(() => route.params.id, async () => {
  design.value = null
  designErr.value = ''
  await store.openProject(projectId.value)
  selectedEvo.value = store.evolutions[0] || null
  await loadGit()
  if (activeTab.value === 'design') await loadDesign()
})

// ---------- Tabs ----------
const tabs = [
  { key: 'prd', label: '📄 PRD' },
  { key: 'design', label: '🧭 设计图' },
  { key: 'diff', label: '🔀 Diff' },
  { key: 'git', label: '📜 Git Log' },
  { key: 'stack', label: '技术栈' }
]
const activeTab = ref('prd')

// ---------- 技术选型明细 ----------
const CATEGORY_LABELS: Record<string, string> = {
  language: '语言', framework: '框架', orm: 'ORM / 持久层',
  frontend: '前端', backend: '后端', database: '数据库', storage: '文件存储',
  cache: '缓存', registry: '注册中心', config: '配置中心', gateway: '网关',
  mq: '消息队列', ai: '大模型', vector: '向量库',
  build: '构建工具', state: '状态管理', network: '网络请求', ui: 'UI 组件库'
}

const currentStack = computed(() => store.stackById(store.current?.tech_stack || ''))
const currentFrontend = computed(() => store.frontendById(store.current?.frontend || ''))
const currentUIName = computed(() => {
  const ui = currentFrontend.value?.uis.find(u => u.id === store.current?.ui)
  return ui ? `${ui.name} ${ui.version}` : (store.current?.ui || '')
})

function groupByCategory(components: TechComponent[]) {
  const map: Record<string, TechComponent[]> = {}
  for (const c of components) {
    ;(map[c.category] ||= []).push(c)
  }
  return Object.entries(map).map(([category, items]) => ({
    category,
    label: CATEGORY_LABELS[category] || category,
    items
  }))
}

const groupedComponents = computed(() => groupByCategory(currentStack.value?.components || []))

const groupedFrontendComponents = computed(() => {
  const components = [...(currentFrontend.value?.components || [])]
  const ui = currentFrontend.value?.uis.find(u => u.id === store.current?.ui)
  if (ui) {
    components.push({ category: 'ui', name: ui.name, version: ui.version })
  }
  return groupByCategory(components)
})

// 新建时用户手动覆盖的技术选型
const customTechItems = computed<CustomTechItem[]>(() => {
  try {
    const list = JSON.parse(store.current?.custom_tech || '[]')
    return Array.isArray(list) ? list : []
  } catch {
    return []
  }
})

const groupedCustomTech = computed(() =>
  groupByCategory(customTechItems.value.map(c => ({
    category: c.category,
    name: c.name,
    version: c.version,
    note: c.note
  })))
)

// ---------- Evolution selection + Diff ----------
const selectedEvo = ref<Evolution | null>(null)
const diffContent = ref('')
const diffLoading = ref(false)

async function loadDiff() {
  if (!selectedEvo.value) { diffContent.value = ''; return }
  diffLoading.value = true
  try {
    // HEAD 相对于 parent 的 diff
    const p = await api.gitDiff(projectId.value)
    diffContent.value = p.diff || '(无 diff — 可能是初始 commit)'
  } catch (e: any) {
    diffContent.value = '加载失败: ' + e.message
  } finally {
    diffLoading.value = false
  }
}

watch(selectedEvo, () => { if (activeTab.value === 'diff') loadDiff() })
watch(activeTab, (v) => {
  if (v === 'diff') loadDiff()
  if (v === 'design' && !design.value && !designLoading.value) loadDesign()
})

// ---------- 系统详细设计图 ----------
const design = ref<DesignResult | null>(null)
const designLoading = ref(false)
const designErr = ref('')
let designRenderSeq = 0

async function loadDesign() {
  try {
    const r = await api.getDesign(projectId.value)
    design.value = r.design || null
    if (design.value) await renderDesignDiagrams()
  } catch {
    // 未生成或后端不可用时静默忽略
  }
}

async function generateDesign() {
  designLoading.value = true
  designErr.value = ''
  try {
    design.value = await api.generateDesign(projectId.value)
    await renderDesignDiagrams()
  } catch (e: any) {
    designErr.value = e.message || '生成设计图失败'
  } finally {
    designLoading.value = false
  }
}

async function renderDesignDiagrams() {
  await nextTick()
  const list = design.value?.diagrams || []
  for (let i = 0; i < list.length; i++) {
    const el = document.getElementById(`design-diagram-${i}`)
    if (!el) continue
    el.innerHTML = ''
    try {
      const id = `design-svg-${Date.now()}-${designRenderSeq++}`
      const { svg } = await mermaid.render(id, list[i].mermaid)
      el.innerHTML = svg
    } catch {
      const pre = document.createElement('pre')
      pre.className = 'text-xs text-amber-300 whitespace-pre-wrap p-2'
      pre.textContent = '图表渲染失败，Mermaid 源码：\n' + list[i].mermaid
      el.appendChild(pre)
    }
  }
}

function diagramTypeLabel(t: string) {
  const labels: Record<string, string> = {
    architecture: '架构图',
    module: '模块图',
    er: '数据模型 ER 图',
    sequence: '时序图'
  }
  return labels[t] || t
}

// ---------- PRD ----------
const prdContent = computed(() => {
  // 简单实现：读最新 evolutions 里 trigger_text 附近信息
  // 实际应该调后端 get_prd 接口
  const lines: string[] = ['# Kilnix PRD', '']
  if (store.current) {
    lines.push(`name: ${store.current.name}`)
    lines.push(`tech_stack: ${store.current.tech_stack}`)
    if (store.current.app_type === 'web') {
      lines.push(`frontend: ${store.current.frontend}`)
      lines.push(`ui: ${store.current.ui}`)
    }
    lines.push(`description: ${store.current.description}`)
    lines.push(`prd_version: ${store.current.current_prd_version}`)
    lines.push(`status: ${store.current.status}`)
    lines.push('')
    lines.push('# 演进历史（最近 10 条）')
    const recent = store.evolutions.slice(0, 10)
    recent.forEach((e, i) => {
      lines.push(`\n## [${recent.length - i}] ${e.created_at} · ${e.trigger_type}`)
      lines.push(`> ${e.trigger_text}`)
      if (e.changed_files) {
        try {
          const files = JSON.parse(e.changed_files) as string[]
          files.forEach(f => lines.push(`  - ${f}`))
        } catch {}
      }
    })
  }
  return lines.join('\n')
})

// ---------- Chat ----------
interface Msg { role: 'user' | 'assistant'; content: string }
const messages = ref<Msg[]>([])
const instruction = ref('')
const triggerType = ref('maintain')
const evolving = ref(false)
const elapsed = ref(0)
let elapsedTimer: number | undefined

const elapsedText = computed(() => {
  const total = elapsed.value
  const time = total < 60 ? `${total}s` : `${Math.floor(total / 60)}m${total % 60}s`
  return `Kilnix 演进中... ${time}（复杂需求可能需要几分钟）`
})

function startElapsed() {
  elapsed.value = 0
  stopElapsed()
  elapsedTimer = window.setInterval(() => { elapsed.value += 1 }, 1000)
}

function stopElapsed() {
  if (elapsedTimer !== undefined) {
    window.clearInterval(elapsedTimer)
    elapsedTimer = undefined
  }
}

onUnmounted(stopElapsed)

const quickPrompts = [
  '给博客加评论功能',
  '增加用户登录注册',
  '把所有接口加参数校验',
  '给前端加个深色模式切换'
]

async function send() {
  const text = instruction.value.trim()
  if (!text || evolving.value) return
  messages.value.push({ role: 'user', content: text })
  instruction.value = ''
  evolving.value = true
  startElapsed()
  try {
    const evo = await store.evolve(text, triggerType.value)
    messages.value.push({
      role: 'assistant',
      content: `✅ 演进完成！\n• Commit: ${shortHash(evo.commit_hash)}\n• 类型: ${evo.trigger_type}\n• 变更文件: ${evo.changed_files || '(无)'}`
    })
    selectedEvo.value = store.evolutions[0] || null
  } catch (e: any) {
    messages.value.push({ role: 'assistant', content: '❌ 演进失败: ' + e.message })
  } finally {
    evolving.value = false
    stopElapsed()
  }
}

// ---------- helpers ----------
const TRIGGER_LABELS: Record<string, string> = {
  create: '✨ 新增', maintain: '🔧 维护', fix: '🐛 修复', refactor: '♻️ 重构'
}
const TAG_CLASSES: Record<string, string> = {
  create: 'tag-create', maintain: 'tag-maintain', fix: 'tag-fix', refactor: 'tag-refactor'
}
const STATUS_LABELS: Record<string, string> = { init: '初始化', generating: '生成中', ready: '就绪', broken: '异常' }
const STATUS_CLASSES: Record<string, string> = {
  init: 'bg-slate-700 text-slate-300',
  generating: 'bg-indigo-500/20 text-indigo-300',
  ready: 'bg-emerald-500/20 text-emerald-300',
  broken: 'bg-red-500/20 text-red-300'
}
const triggerLabel = (s: string) => TRIGGER_LABELS[s] || s
const tagCls = (s: string) => TAG_CLASSES[s] || 'tag-maintain'
const statusLabel = (s: string) => STATUS_LABELS[s] || s
const statusCls = (s: string) => STATUS_CLASSES[s] || 'bg-slate-700 text-slate-300'

function shortHash(h: string) { return h.slice(0, 8) }
function timeAgo(iso: string) {
  const diff = (Date.now() - new Date(iso).getTime()) / 1000
  if (diff < 60) return '刚刚'
  if (diff < 3600) return `${Math.floor(diff / 60)}m`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h`
  return `${Math.floor(diff / 86400)}d`
}
</script>

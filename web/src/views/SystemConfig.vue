<template>
  <div class="min-h-full">
    <header class="border-b border-slate-800 bg-slate-950/80 backdrop-blur sticky top-0 z-10">
      <div class="max-w-5xl mx-auto px-6 py-4 flex items-center gap-4">
        <router-link to="/" class="text-slate-500 hover:text-slate-300">
          <ArrowLeft class="w-5 h-5" />
        </router-link>
        <div class="w-9 h-9 rounded-lg bg-fuchsia-500/15 border border-fuchsia-500/30 flex items-center justify-center">
          <Settings class="w-5 h-5 text-fuchsia-400" />
        </div>
        <div class="flex-1">
          <h1 class="text-lg font-semibold">系统配置</h1>
          <p class="text-xs text-slate-500">大模型多供应商管理 · 按优先级自动回退</p>
        </div>
        <span class="tag bg-fuchsia-500/15 text-fuchsia-300 border border-fuchsia-500/30">{{ auth.roleLabel }}</span>
      </div>
    </header>

    <main class="max-w-5xl mx-auto px-6 py-8 space-y-6">
      <!-- 顶部：主用状态概览 + 添加按钮 -->
      <section class="card p-5">
        <div class="flex items-center justify-between flex-wrap gap-3">
          <div class="flex items-center gap-3">
            <div
              class="w-10 h-10 rounded-lg bg-indigo-500/15 border border-indigo-500/30 flex items-center justify-center">
              <Bot class="w-5 h-5 text-indigo-400" />
            </div>
            <div>
              <h2 class="text-base font-semibold">大模型供应商</h2>
              <div class="text-xs text-slate-500 mt-0.5 flex items-center gap-3 flex-wrap">
                <span v-if="mainProvider" class="text-emerald-400">● 主用 {{ mainProvider.name }} · {{ mainProvider.model
                  }}</span>
                <span v-else class="text-amber-400">⚠ 暂无启用的供应商</span>
                <span v-if="enabledCount > 1" class="text-slate-400">共 {{ enabledCount }} 个可用</span>
                <span v-if="pub?.key_source" class="text-slate-500">Key 来源：{{ pub.key_source }}</span>
              </div>
            </div>
          </div>
          <button class="btn-primary" @click="addProvider">
            <Plus class="w-4 h-4" /> 添加供应商
          </button>
        </div>
      </section>

      <!-- 供应商卡片列表 -->
      <section class="space-y-4">
        <div v-for="(card, idx) in cards" :key="idx" class="card overflow-hidden transition"
          :class="card.enabled ? '' : 'opacity-60'">
          <!-- 卡片 header -->
          <div class="flex items-center gap-3 px-5 py-3 border-b border-slate-800/60">
            <div class="w-2 h-2 rounded-full shrink-0"
              :class="card.enabled ? (card.main ? 'bg-emerald-400' : 'bg-sky-400') : 'bg-slate-600'"></div>
            <div class="flex-1 flex items-center gap-3 min-w-0">
              <input v-model="card.name" class="input !py-1 !px-2 text-sm font-medium max-w-[200px]"
                placeholder="显示名" />
              <span class="tag text-[10px]" :class="providerTagClass(card.provider)">{{ providerLabel(card.provider)
                }}</span>
              <a v-if="consoleUrl(card.provider)"
                :href="consoleUrl(card.provider)" target="_blank" rel="noopener"
                class="inline-flex items-center gap-1 text-[10px] text-slate-500 hover:text-indigo-300 transition"
                title="打开官网控制台查看 API Key / 账单 / 余量">
                <ExternalLink class="w-3 h-3" /> 控制台
              </a>
              <span v-if="card.main"
                class="tag bg-amber-500/15 text-amber-300 border-amber-500/30 text-[10px]">主用</span>
              <span class="text-[11px] text-slate-500 font-mono">优先级 P{{ card.priority }}</span>
            </div>
            <!-- 排序上移下移 -->
            <div class="flex items-center gap-1">
              <button class="p-1 rounded hover:bg-slate-800 text-slate-500 hover:text-slate-200 disabled:opacity-30"
                :disabled="idx === 0" title="上移" @click="moveUp(idx)">
                <ChevronUp class="w-4 h-4" />
              </button>
              <button class="p-1 rounded hover:bg-slate-800 text-slate-500 hover:text-slate-200 disabled:opacity-30"
                :disabled="idx === cards.length - 1" title="下移" @click="moveDown(idx)">
                <ChevronDown class="w-4 h-4" />
              </button>
              <button class="p-1 rounded hover:bg-red-500/15 text-slate-500 hover:text-red-400" title="删除"
                @click="removeProvider(idx)">
                <Trash2 class="w-4 h-4" />
              </button>
            </div>
          </div>

          <!-- 卡片 body -->
          <div class="px-5 py-4 grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label class="text-[11px] text-slate-500 mb-1 block">供应商名称</label>
              <input :list="'providerList_' + idx" v-model="card.provider" @change="onProviderChange(card)" class="input !py-1.5 text-sm" placeholder="选择或自定义" />
              <datalist :id="'providerList_' + idx">
                <option v-for="p in availableProviderOptions(idx)" :key="p.value" :value="p.value">{{ p.label }}</option>
              </datalist>
            </div>
            <div>
              <label class="text-[11px] text-slate-500 mb-1 block">Base URL</label>
              <input v-model="card.base_url" class="input !py-1.5 text-sm font-mono"
                :placeholder="defaultBaseUrl(card.provider)" />
            </div>
            <div>
              <label class="text-[11px] text-slate-500 mb-1 block">API Key</label>
              <!-- 已有 key: 显示掩码 + 已保存 badge -->
              <template v-if="card._storedMask && !card._editingKey">
                <div class="flex items-center gap-2">
                  <code
                    class="input !py-1.5 text-sm font-mono text-slate-300 bg-slate-900/80">{{ card._storedMask }}</code>
                  <span
                    class="tag bg-emerald-500/15 text-emerald-300 border-emerald-500/30 !py-0.5 !px-2 text-[10px]">已保存</span>
                  <button class="text-[11px] text-indigo-400 hover:text-indigo-300 underline"
                    @click="card._editingKey = true">重新输入</button>
                </div>
              </template>
              <!-- 没存过 / 正在编辑: 显示输入框 -->
              <template v-else>
                <input v-model="card.api_key" type="password" class="input !py-1.5 text-sm font-mono"
                  :placeholder="card._storedMask ? '输入新 API Key 覆盖' : keyPlaceholder(card)" />
                <div v-if="card._storedMask" class="flex gap-2 mt-1">
                  <button class="text-[11px] text-slate-500 hover:text-slate-300" @click="cancelKeyEdit(card)">取消（保留原
                    key）</button>
                </div>
              </template>
            </div>
            <div class="flex items-end gap-2">
              <button class="btn-secondary !py-1.5 text-xs" :disabled="!card.base_url || !card.model || card._testing"
                @click="testCard(card)">
                <Zap class="w-3.5 h-3.5" :class="{ 'animate-pulse': card._testing }" /> 测试连通
              </button>
              <span v-if="card._testOk" class="text-xs text-emerald-400 flex items-center gap-1">
                <Check class="w-3.5 h-3.5" /> {{ card._testLatency }}ms
              </span>
              <span v-if="card._testErr" class="text-xs text-red-400">✗ {{ card._testErr }}</span>
            </div>
            <div class="md:col-span-2">
              <label class="text-[11px] text-slate-500 mb-1 block">当前主用模型</label>
              <div class="flex items-center gap-2 flex-wrap">
                <select v-if="card.models?.length" v-model="card.model" class="input !py-1.5 text-sm font-mono !w-auto">
                  <option v-for="m in card.models" :key="m" :value="m">{{ m }}</option>
                </select>
                <input v-else v-model="card.model" class="input !py-1.5 text-sm font-mono !max-w-[260px]"
                  placeholder="输入当前主用模型 ID" />
              </div>
            </div>
            <div class="md:col-span-2">
              <label class="text-[11px] text-slate-500 mb-1 block flex items-center justify-between">
                <span>可用模型列表（管理员手动维护）</span>
                <span class="text-[10px] text-slate-600">共 {{ card.models?.length || 0 }} 个</span>
              </label>
              <div class="flex items-center gap-2 mb-2">
                <input v-model="card._newModel" class="input !py-1 text-xs font-mono !max-w-[260px]"
                  placeholder="输入模型 ID 后回车或点 +" @keydown.enter.prevent="addModel(card)" />
                <button class="btn-secondary !py-1 !px-2 text-xs" :disabled="!card._newModel" @click="addModel(card)">
                  <Plus class="w-3.5 h-3.5" /> 添加
                </button>
              </div>
              <div v-if="card.models?.length" class="flex flex-wrap gap-1">
                <template v-for="(m, mi) in card.models" :key="m">
                  <button
                    class="group px-2 py-0.5 rounded text-[11px] font-mono border transition inline-flex items-center gap-1"
                    :class="card.model === m
                      ? 'bg-indigo-500/20 border-indigo-500/50 text-indigo-200'
                      : 'bg-slate-800/60 border-slate-700 text-slate-400 hover:text-slate-200 hover:border-slate-500'"
                    @click="card.model = m" :title="'设为主用模型 · 点击 × 删除'">
                    {{ m }}
                    <X class="w-3 h-3 opacity-0 group-hover:opacity-70 hover:!opacity-100 hover:text-red-400"
                      @click.stop="removeModel(card, mi)" />
                  </button>
                  <a v-if="modelDetailUrl(card.provider, m)"
                    :href="modelDetailUrl(card.provider, m)" target="_blank" rel="noopener"
                    class="px-1.5 py-0.5 rounded text-[10px] text-slate-600 hover:text-indigo-300 hover:bg-indigo-500/10 transition inline-flex items-center gap-0.5"
                    :title="`${m} 官网详情页`">
                    <ExternalLink class="w-3 h-3" />
                  </a>
                </template>
              </div>
              <div v-else class="text-[11px] text-slate-600">暂无模型，请手动添加（管理员负责维护可用的模型 ID）</div>
            </div>
          </div>

          <!-- 卡片 footer：开关 + 主用 -->
          <div class="flex items-center gap-6 px-5 py-3 border-t border-slate-800/40 bg-slate-900/30">
            <label class="inline-flex items-center gap-2 cursor-pointer select-none relative">
              <input type="checkbox" v-model="card.enabled" class="sr-only peer" />
              <!-- 背景条 + 圆圈 都是 peer 的直接兄弟, peer-checked 才能穿透 -->
              <span class="w-8 h-4 rounded-full bg-slate-700 peer-checked:bg-emerald-500/70 transition"></span>
              <span class="absolute top-0 left-0.5 w-3 h-3 mt-0.5 rounded-full bg-white shadow transition-transform peer-checked:translate-x-4 pointer-events-none"></span>
              <span class="text-xs text-slate-400 ml-1">有效</span>
            </label>
            <label class="inline-flex items-center gap-2 cursor-pointer select-none relative">
              <input type="checkbox" :checked="card.main" :disabled="!card.enabled" class="sr-only peer"
                @change="setMain(idx)" />
              <span class="w-8 h-4 rounded-full bg-slate-700 peer-checked:bg-amber-500/70 transition" :class="{ 'opacity-40 pointer-events-none': !card.enabled }"></span>
              <span class="absolute top-0 left-0.5 w-3 h-3 mt-0.5 rounded-full bg-white shadow transition-transform peer-checked:translate-x-4 pointer-events-none" :class="{ 'opacity-40': !card.enabled }"></span>
              <span class="text-xs text-slate-400 ml-1" :class="{ 'opacity-40': !card.enabled }">主用（失败时回退到后续供应商）</span>
            </label>
          </div>
        </div>
      </section>
    </main>

    <!-- 提示 -->
    <div v-if="err"
      class="fixed bottom-6 right-6 max-w-md p-3 rounded-lg bg-red-500/15 border border-red-500/40 text-red-300 text-xs z-30 shadow-lg">
      {{ err }}</div>
    <div v-if="msg"
      class="fixed bottom-6 right-6 max-w-md p-3 rounded-lg bg-emerald-500/15 border border-emerald-500/40 text-emerald-300 text-xs z-30 shadow-lg">
      {{ msg }}</div>
  </div>
</template>

<script setup lang="ts">
  import { ref, computed, onMounted } from 'vue'
  import { ArrowLeft, Settings, Bot, RefreshCw, Plus, ChevronUp, ChevronDown, Trash2, Zap, Check, X, ExternalLink } from 'lucide-vue-next'
  import { api, type SystemConfig, type ProviderCard } from '@/api'
  import { useAuthStore } from '@/stores/auth'

  const auth = useAuthStore()

  const providerOptions = [
    { value: 'dashscope', label: 'DashScope 阿里-通义千问' },
    { value: 'openai', label: 'OpenAI' },
    { value: 'deepseek', label: 'DeepSeek' },
    { value: 'zhipu', label: '智谱 GLM' },
    { value: 'tencent', label: '腾讯云混元' },
    { value: 'tokenhub', label: '腾讯云 TokenHub' },
    { value: 'volcengine', label: '字节跳动-火山方舟豆包' },
    { value: 'ollama', label: 'Ollama 本地' },
    { value: 'anthropic', label: 'Anthropic' },
    { value: 'custom', label: '自定义兼容端点' }
  ]

  const defaultBaseUrlMap: Record<string, string> = {
    dashscope: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    openai: 'https://api.openai.com/v1',
    deepseek: 'https://api.deepseek.com/v1',
    zhipu: 'https://open.bigmodel.cn/api/paas/v4',
    tencent: 'https://hunyuan.tencentcloudapi.com/v1',
    tokenhub: 'https://tokenhub.tencentmaas.com/v1',
    volcengine: 'https://ark.cn-beijing.volces.com/api/v3',
    ollama: 'http://localhost:11434/v1',
    anthropic: 'https://api.anthropic.com/v1',
    custom: ''
  }

  // 供应商官网控制台 / 账单页面（查看 API Key 余量、计费额度、模型列表）
  const consoleUrlMap: Record<string, string> = {
    dashscope: 'https://bailian.console.aliyun.com/?tab=model&p=1',
    openai: 'https://platform.openai.com/api-keys',
    deepseek: 'https://platform.deepseek.com/api_keys',
    zhipu: 'https://console.bigmodel.cn/apiKeys',
    tencent: 'https://console.cloud.tencent.com/cam/capi',
    tokenhub: 'https://console.cloud.tencent.com/llm/tokenhub',
    volcengine: 'https://console.volcengine.com/ark',
    ollama: '',
    anthropic: 'https://console.anthropic.com/settings/keys',
    custom: ''
  }

  function consoleUrl(provider: string): string {
    return consoleUrlMap[provider] || ''
  }

  // 模型详情页（per-provider, per-model）。无专属详情页的返回空。
  // dashscope 例: https://bailian.console.aliyun.com/cn-beijing/model/market/detail/qwen4-max?serviceSite=asia-pacific-china
  // openai 例:   https://platform.openai.com/docs/models/gpt-4o
  function modelDetailUrl(provider: string, modelId: string): string {
    if (!modelId) return ''
    switch (provider) {
      case 'dashscope':
        return `https://bailian.console.aliyun.com/cn-beijing/model/market/detail/${encodeURIComponent(modelId)}?serviceSite=asia-pacific-china`
      case 'openai':
        // GPT-4 系列短横线; o 系列短横线; 普通型号直接原样
        const slug = modelId.toLowerCase().replace(/\./g, '-')
        return `https://platform.openai.com/docs/models/${slug}`
      case 'deepseek':
        return `https://platform.deepseek.com/docs`
      case 'volcengine':
        return `https://console.volcengine.com/ark/region:ark+cn-beijing/model?keyword=${encodeURIComponent(modelId)}`
      case 'zhipu':
        return `https://open.bigmodel.cn/dev/howuse/glm`
      case 'anthropic':
        return `https://docs.anthropic.com/en/docs/about-claude/models`
      case 'tokenhub':
        return `https://console.cloud.tencent.com/llm/tokenhub/models`
      case 'tencent':
        return `https://console.cloud.tencent.com/hunyuan/model`
      default:
        return ''
    }
  }

  const pub = ref<SystemConfig | null>(null)
  const cards = ref<ProviderCard[]>([])
  const saving = ref(false)
  const err = ref('')
  const msg = ref('')
  let msgTimer: number | null = null

  const mainProvider = computed(() => cards.value.find(c => c.enabled && c.main) || cards.value.find(c => c.enabled))
  const enabledCount = computed(() => cards.value.filter(c => c.enabled).length)

  onMounted(load)

  function providerLabel(p: string) {
    return providerOptions.find(x => x.value === p)?.label || p
  }
  function providerTagClass(p: string) {
    const map: Record<string, string> = {
      dashscope: 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30',
      openai: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
      deepseek: 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30',
      zhipu: 'bg-violet-500/15 text-violet-300 border-violet-500/30',
      tencent: 'bg-sky-500/15 text-sky-300 border-sky-500/30',
      tokenhub: 'bg-sky-500/25 text-sky-200 border-sky-400/40',
      volcengine: 'bg-orange-500/15 text-orange-300 border-orange-500/30',
      ollama: 'bg-amber-500/15 text-amber-300 border-amber-500/30',
      anthropic: 'bg-rose-500/15 text-rose-300 border-rose-500/30',
      custom: 'bg-slate-700/40 text-slate-300 border-slate-600'
    }
    return map[p] || map.custom
  }
  // availableProviderOptions(i) — 排除其他卡片已经用了的 provider（当前卡片自己的保留）
  function availableProviderOptions(currentIdx: number) {
    const used = new Set<string>()
    cards.value.forEach((c, i) => {
      if (i !== currentIdx && c.provider && c.provider !== 'custom') used.add(c.provider)
    })
    return providerOptions.filter(p => !used.has(p.value))
  }
  function defaultBaseUrl(p: string) { return defaultBaseUrlMap[p] || 'https://.../v1' }
  function onProviderChange(card: ProviderCard) {
    const p = card.provider
    if (defaultBaseUrlMap[p]) card.base_url = defaultBaseUrlMap[p]
  }
  function keyPlaceholder(c: ProviderCard) {
    return `加密存 SQLite · 首次保存后重新录入`
  }

  // refreshModels 已移除：模型列表由管理员手动维护

  async function load() {
    try {
      const r = await api.getSystemConfig()
      pub.value = r.config
      const list: ProviderCard[] = (r.config.providers || []).map(p => ({
        name: p.name || providerLabel(p.provider),
        provider: p.provider,
        base_url: p.base_url,
        model: p.model,
        models: p.models?.length ? p.models : p.model ? [p.model] : [],
        priority: p.priority,
        main: p.main,
        enabled: p.enabled,
        api_key: '',
        _storedMask: p.has_key ? p.key_hint : '',
        _editingKey: false,
        _newModel: ''
      }))
      cards.value = list.length > 0 ? list : [{
        name: '阿里 DashScope', provider: 'dashscope',
        base_url: defaultBaseUrlMap.dashscope, model: 'qwen4-35b-a3b',
        models: ['qwen4-35b-a3b'],
        priority: 1, main: true, enabled: true, api_key: '', _newModel: ''
      }]
    } catch (e: any) {
      err.value = e.message || '加载失败'
    }
  }

  function addProvider() {
    const newCard: ProviderCard = {
      name: '新供应商',
      provider: 'custom',
      base_url: '',
      model: '',
      models: [],
      priority: 1,
      main: false,
      enabled: true,
      api_key: '',
      _storedMask: '',
      _editingKey: true,
      _newModel: ''
    }
    cards.value.unshift(newCard) // 插到最前
    renumberPriority()           // 全部重排
  }

  function removeProvider(idx: number) {
    cards.value.splice(idx, 1)
  }

  function addModel(card: ProviderCard) {
    const v = (card._newModel || '').trim()
    if (!v) return
    if (!card.models) card.models = []
    if (!card.models.includes(v)) {
      card.models.push(v)
      if (!card.model) card.model = v
    }
    card._newModel = ''
  }

  function removeModel(card: ProviderCard, mi: number) {
    if (!card.models) return
    const removed = card.models.splice(mi, 1)[0]
    if (removed === card.model) {
      card.model = card.models[0] || ''
    }
  }

  function cancelKeyEdit(card: ProviderCard) {
    card._editingKey = false
    card.api_key = '' // 清空输入，保留原 DB key
  }

  function moveUp(idx: number) {
    if (idx <= 0) return
    const a = cards.value[idx - 1], b = cards.value[idx]
    cards.value[idx - 1] = b; cards.value[idx] = a
    renumberPriority()
  }
  function moveDown(idx: number) {
    if (idx >= cards.value.length - 1) return
    const a = cards.value[idx], b = cards.value[idx + 1]
    cards.value[idx] = b; cards.value[idx + 1] = a
    renumberPriority()
  }
  function renumberPriority() {
    // 按数组顺序重排 priority（主用自动最前）
    cards.value.forEach((c, i) => { c.priority = i + 1 })
  }

  function setMain(idx: number) {
    // 互斥：只有一个 main
    cards.value.forEach((c, i) => { c.main = i === idx })
  }

  async function testCard(card: ProviderCard) {
    card._testing = true
    card._testOk = undefined
    card._testErr = undefined
    try {
      const r = await api.testProvider(card.provider, card.base_url, card.model, card.api_key || undefined)
      if (r.ok) {
        card._testOk = true
        card._testLatency = r.latency_ms
      } else {
        card._testOk = false
        card._testErr = r.error || '连接失败'
      }
    } catch (e: any) {
      card._testErr = e.message || '测试失败'
    } finally {
      card._testing = false
    }
  }

  async function save() {
    saving.value = true
    err.value = ''; msg.value = ''
    try {
      // 确保至少一个 main
      const anyMain = cards.value.some(c => c.main && c.enabled)
      if (!anyMain && cards.value.length > 0) {
        cards.value[0].main = true
        cards.value[0].enabled = true
      }
      renumberPriority()
      const r = await api.saveSystemConfig({ providers: cards.value })
      pub.value = r.config
      msg.value = '配置已保存'
      if (msgTimer) clearTimeout(msgTimer)
      msgTimer = setTimeout(() => msg.value = '', 2500)
    } catch (e: any) {
      err.value = e.message || '保存失败'
    } finally {
      saving.value = false
    }
  }
</script>

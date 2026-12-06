<template>
  <div class="min-h-full max-w-3xl mx-auto px-6 py-10">
    <!-- Back -->
    <router-link to="/" class="inline-flex items-center gap-2 text-slate-400 hover:text-slate-200 text-sm mb-8">
      <ArrowLeft class="w-4 h-4" /> 返回项目列表
    </router-link>

    <div class="text-center mb-10">
      <div class="w-16 h-16 mx-auto rounded-2xl bg-gradient-to-br from-indigo-500/20 to-fuchsia-500/20 border border-indigo-500/30 flex items-center justify-center mb-5">
        <Sparkles class="w-8 h-8 text-indigo-400" />
      </div>
      <h1 class="text-3xl font-bold mb-3">
        {{ step === 1 ? '先说想法，剩下的交给 AI' : '选择你的方案' }}
      </h1>
      <p class="text-slate-500">
        {{ step === 1
          ? '只描述你想做什么，AI 会推荐项目名称、技术栈和核心功能。'
          : '选一个推荐方案，或者直接修改下面的名称与技术栈。' }}
      </p>
    </div>

    <!-- 第一步：只输入想法 -->
    <div v-if="step === 1" class="card p-8 space-y-5">
      <div>
        <div class="flex items-center justify-between mb-2">
          <label class="block text-sm font-medium text-slate-300">你的想法</label>
          <button
            type="button"
            class="flex items-center gap-1.5 text-xs px-2.5 py-1 rounded-md border transition"
            :class="recognizing
              ? 'border-red-500/50 bg-red-500/10 text-red-300'
              : 'border-slate-700 text-slate-400 hover:text-slate-200 hover:border-slate-600'"
            :disabled="!speechSupported"
            @click="toggleSpeech"
          >
            <Square v-if="recognizing" class="w-3.5 h-3.5" />
            <Mic v-else class="w-3.5 h-3.5" />
            {{ recognizing ? '停止' : '语音输入' }}
          </button>
        </div>
        <textarea
          v-model="idea"
          class="input min-h-[180px] resize-none"
          placeholder="例如：我想做一个支持 Markdown 发布的个人博客，需要登录、文章列表、标签分类和评论功能，界面上希望简洁一点。"
          @keydown.enter.exact.prevent="getSuggestions"
        ></textarea>
        <p v-if="recognizing" class="text-xs text-red-400 mt-2 flex items-center gap-1.5">
          <span class="w-1.5 h-1.5 rounded-full bg-red-500 animate-pulse"></span>
          正在听... {{ interimText }}
        </p>
        <p v-if="speechErr" class="text-xs text-amber-400 mt-2">{{ speechErr }}</p>
        <p v-else-if="!speechSupported" class="text-xs text-slate-600 mt-2">
          当前浏览器不支持语音识别，建议使用 Edge 或 Chrome。
        </p>
        <p class="text-xs text-slate-500 mt-2">
          Enter 直接发送，Shift + Enter 换行。AI 会根据你的描述自动判断应用类型（网站 / 微信小程序 / 安卓应用 / Windows 桌面应用），并推荐名称、技术栈和核心功能。
        </p>
      </div>

      <button
        type="button"
        class="btn-primary w-full justify-center text-base py-3"
        :disabled="!idea.trim() || suggesting"
        @click="getSuggestions"
      >
        <Loader2 v-if="suggesting" class="w-4 h-4 animate-spin" />
        <Sparkles v-else class="w-4 h-4" />
        {{ suggesting ? 'AI 正在分析想法并推荐方案（最长约 2 分钟）...' : '让 AI 推荐项目名称与技术栈' }}
      </button>

      <p v-if="suggesting" class="text-xs text-slate-500 text-center">
        大模型正在阅读你的想法并规划方案，请稍候...
      </p>

      <div v-if="suggestErr" class="p-3 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-sm">
        {{ suggestErr }}
      </div>

      <div class="text-center text-xs text-slate-500">
        也可以
        <button type="button" class="text-indigo-400 hover:text-indigo-300" @click="skipSuggest">跳过推荐，手动填写</button>
      </div>
    </div>

    <!-- 第二步：确认方案 -->
    <form v-else @submit.prevent="submit" class="card p-8 space-y-6">
      <!-- 想法回显 -->
      <div class="flex items-start justify-between gap-3 p-4 rounded-lg bg-slate-900/60 border border-slate-800">
        <div class="min-w-0">
          <div class="text-xs text-slate-500 mb-1 flex items-center gap-1">
            <Lightbulb class="w-3.5 h-3.5 text-amber-400" /> 你的想法 · {{ appTypeLabel(form.app_type) }}
          </div>
          <p class="text-sm text-slate-300 whitespace-pre-wrap">{{ idea }}</p>
        </div>
        <button type="button" class="text-xs text-indigo-400 hover:text-indigo-300 shrink-0" @click="step = 1">修改</button>
      </div>

      <!-- AI 推荐方案 -->
      <div v-if="suggestions.length > 0">
        <label class="block text-sm font-medium text-slate-300 mb-2">
          AI 推荐方案 <span class="text-xs font-normal text-slate-500">（点击选择一个，可继续修改）</span>
        </label>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
          <button
            v-for="(s, i) in suggestions" :key="s.name + i" type="button"
            class="p-4 rounded-lg border text-left transition-all"
            :class="selectedSuggestion === i
              ? 'border-indigo-500 bg-indigo-500/10'
              : 'border-slate-700 hover:border-slate-600 bg-slate-900/40'"
            @click="applySuggestion(i)"
          >
            <div class="flex items-center justify-between mb-1">
              <span class="text-sm font-semibold text-slate-100">{{ s.title }}</span>
              <span v-if="selectedSuggestion === i" class="text-[10px] text-indigo-400">已选择</span>
            </div>
            <div class="font-mono text-xs text-indigo-300 mb-1.5">{{ s.name }}</div>
            <div class="flex items-center gap-1.5 mb-2">
              <span class="text-[10px] px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300">{{ appTypeLabel(s.app_type) }}</span>
              <span class="text-[11px] text-slate-400">{{ stackLabel(s.tech_stack, s.app_type) }}</span>
            </div>
            <div class="text-[10px] text-slate-500 mb-2 line-clamp-2 leading-relaxed">{{ stackSummary(s.tech_stack) }}</div>
            <div v-if="s.app_type === 'web'" class="flex flex-wrap gap-1 mb-2">
              <span class="text-[10px] px-1.5 py-0.5 rounded bg-cyan-500/15 text-cyan-300">{{ frontendLabel(s.frontend) }}</span>
              <span class="text-[10px] px-1.5 py-0.5 rounded bg-fuchsia-500/15 text-fuchsia-300">{{ uiLabel(s.ui) }}</span>
            </div>
            <p class="text-xs text-slate-500 mb-2 line-clamp-2">{{ s.reason }}</p>
            <div v-if="s.features?.length" class="space-y-1">
              <div class="text-[10px] text-slate-600">核心功能</div>
              <div class="flex flex-wrap gap-1">
                <span
                  v-for="f in s.features" :key="f"
                  class="text-[10px] px-1.5 py-0.5 rounded bg-slate-800 text-slate-400"
                >{{ f }}</span>
              </div>
            </div>
          </button>
        </div>
      </div>

      <!-- 项目名称 -->
      <div>
        <label class="block text-sm font-medium text-slate-300 mb-2">项目名称</label>
        <input v-model="form.name" class="input" placeholder="例如：my-blog" required />
        <p class="text-xs text-slate-500 mt-1">建议使用小写英文、数字和连字符，会作为本地目录名。</p>
      </div>

      <!-- 应用类型（AI 已推荐，可修改） -->
      <div>
        <label class="block text-sm font-medium text-slate-300 mb-2">
          应用类型
          <span v-if="selectedSuggestion >= 0" class="text-xs font-normal text-slate-500">（AI 推荐：{{ appTypeLabel(suggestions[selectedSuggestion]?.app_type) }}）</span>
        </label>
        <div class="grid grid-cols-2 md:grid-cols-4 gap-2">
          <button
            v-for="t in appTypes" :key="t.value" type="button"
            class="p-3 rounded-lg border text-left transition-all"
            :class="form.app_type === t.value
              ? 'border-indigo-500 bg-indigo-500/15'
              : 'border-slate-700 hover:border-slate-600 bg-slate-900/50'"
            @click="selectAppType(t.value)"
          >
            <component :is="t.icon" class="w-5 h-5 mb-2" :class="form.app_type === t.value ? 'text-indigo-400' : 'text-slate-400'" />
            <div class="text-sm font-medium">{{ t.label }}</div>
            <div class="text-[11px] text-slate-500 mt-0.5">{{ t.desc }}</div>
          </button>
        </div>
      </div>

      <!-- 后端技术栈 -->
      <div>
        <label class="block text-sm font-medium text-slate-300 mb-2">
          后端技术栈 <span class="text-xs font-normal text-slate-500">（可手动修改）</span>
        </label>
        <div class="grid gap-3" :class="stacks.length >= 3 ? 'grid-cols-3' : 'grid-cols-1'">
          <button
            v-for="s in stacks" :key="s.value" type="button"
            class="p-4 rounded-lg border text-sm text-left transition-all"
            :class="form.tech_stack === s.value
              ? 'border-indigo-500 bg-indigo-500/15'
              : 'border-slate-700 hover:border-slate-600 bg-slate-900/50'"
            @click="selectStack(s.value)"
          >
            <div class="font-medium">{{ s.label }}</div>
            <div class="text-xs text-slate-500 mt-0.5">{{ s.desc }}</div>
          </button>
        </div>
      </div>

      <!-- 前端主框架 + UI 组件库（仅 Web） -->
      <div v-if="form.app_type === 'web'" class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label class="block text-sm font-medium text-slate-300 mb-2">
            前端主框架 <span class="text-xs font-normal text-slate-500">（可手动修改）</span>
          </label>
          <div class="grid grid-cols-2 gap-2">
            <button
              v-for="f in store.frontends" :key="f.id" type="button"
              class="p-3 rounded-lg border text-left transition-all"
              :class="form.frontend === f.id
                ? 'border-indigo-500 bg-indigo-500/15'
                : 'border-slate-700 hover:border-slate-600 bg-slate-900/50'"
              @click="selectFrontend(f.id)"
            >
              <div class="text-sm font-medium">{{ f.name }} <span class="text-[11px] text-slate-500">{{ f.version }}</span></div>
              <div class="text-[11px] text-slate-500 mt-0.5">{{ f.summary }}</div>
            </button>
            <div v-if="store.frontends.length === 0" class="text-xs text-slate-600 p-3">加载中...</div>
          </div>
        </div>
        <div>
          <label class="block text-sm font-medium text-slate-300 mb-2">
            UI 组件库 <span class="text-xs font-normal text-slate-500">（可手动修改）</span>
          </label>
          <div class="grid gap-2" :class="(currentFrontend?.uis.length || 0) > 1 ? 'grid-cols-2' : 'grid-cols-1'">
            <button
              v-for="u in currentFrontend?.uis || []" :key="u.id" type="button"
              class="p-3 rounded-lg border text-left transition-all"
              :class="form.ui === u.id
                ? 'border-indigo-500 bg-indigo-500/15'
                : 'border-slate-700 hover:border-slate-600 bg-slate-900/50'"
              @click="form.ui = u.id"
            >
              <div class="text-sm font-medium">{{ u.name }}</div>
              <div class="text-[11px] text-slate-500 mt-0.5">v{{ u.version }}</div>
            </button>
          </div>
        </div>
      </div>

      <!-- 技术选型明细（默认收起，可自定义技术名与版本） -->
      <div v-if="currentStack" class="rounded-lg border border-slate-800 bg-slate-900/40">
        <button
          type="button"
          class="w-full flex items-center justify-between gap-3 px-4 py-3 text-left"
          @click="showTechDetail = !showTechDetail"
        >
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-sm font-medium text-slate-300">技术选型明细</span>
              <span class="text-[11px] text-slate-500">默认收起 · 展开可自定义技术名与版本</span>
              <span v-if="changedTechRows.length > 0" class="text-[10px] px-1.5 py-0.5 rounded bg-indigo-500/15 text-indigo-300">
                已自定义 {{ changedTechRows.length }} 项
              </span>
            </div>
            <div class="text-[11px] text-slate-500 mt-1 truncate">
              {{ changedTechRows.length > 0 ? '自定义选型已生效，展开可继续调整' : currentStack.summary }}
            </div>
          </div>
          <ChevronDown class="w-4 h-4 text-slate-500 shrink-0 transition-transform" :class="{ 'rotate-180': showTechDetail }" />
        </button>

        <div v-if="showTechDetail" class="border-t border-slate-800 px-4 py-4 space-y-5">
          <div>
            <div class="flex items-center justify-between gap-3 mb-3">
              <span class="text-sm font-medium text-slate-300">后端技术选型</span>
              <span class="text-[11px] text-slate-500 truncate">预设：{{ currentStack.summary }}</span>
            </div>
            <div class="space-y-3">
              <div v-for="g in groupedBackendRows" :key="g.category" class="flex gap-3 text-xs">
                <span class="w-20 shrink-0 pt-1.5 text-slate-500">{{ g.label }}</span>
                <div class="flex-1 space-y-1.5">
                  <div v-for="row in g.items" :key="row.key" class="flex items-center gap-2">
                    <select
                      class="input flex-1 py-1.5 text-xs"
                      :value="row.name"
                      :title="row.note || ''"
                      @change="onTechNameChange(row, ($event.target as HTMLSelectElement).value)"
                    >
                      <option v-for="n in techNameOptions(row)" :key="n" :value="n">{{ n }}</option>
                    </select>
                    <select
                      class="input w-28 py-1.5 text-xs"
                      :value="row.version"
                      @change="onTechVersionChange(row, ($event.target as HTMLSelectElement).value)"
                    >
                      <option v-for="v in techVersionOptions(row)" :key="v" :value="v">{{ v }}</option>
                    </select>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div v-if="form.app_type === 'web' && currentFrontend" class="border-t border-slate-800 pt-4">
            <div class="flex items-center justify-between gap-3 mb-3">
              <span class="text-sm font-medium text-slate-300">前端技术选型</span>
              <span class="text-[11px] text-slate-500 truncate">预设：{{ currentFrontend.summary }}</span>
            </div>
            <div class="space-y-3">
              <div v-for="g in groupedFrontendRows" :key="g.category" class="flex gap-3 text-xs">
                <span class="w-20 shrink-0 pt-1.5 text-slate-500">{{ g.label }}</span>
                <div class="flex-1 space-y-1.5">
                  <div v-for="row in g.items" :key="row.key" class="flex items-center gap-2">
                    <select
                      class="input flex-1 py-1.5 text-xs"
                      :value="row.name"
                      :title="row.note || ''"
                      @change="onTechNameChange(row, ($event.target as HTMLSelectElement).value)"
                    >
                      <option v-for="n in techNameOptions(row)" :key="n" :value="n">{{ n }}</option>
                    </select>
                    <select
                      class="input w-28 py-1.5 text-xs"
                      :value="row.version"
                      @change="onTechVersionChange(row, ($event.target as HTMLSelectElement).value)"
                    >
                      <option v-for="v in techVersionOptions(row)" :key="v" :value="v">{{ v }}</option>
                    </select>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="flex items-center justify-between gap-4">
            <span class="text-[11px] text-slate-500">修改后的技术名与版本会写入需求，供 AI 生成时遵循。</span>
            <button type="button" class="text-xs text-slate-400 hover:text-slate-200 shrink-0" @click="resetTechOverrides">恢复默认选型</button>
          </div>
        </div>
      </div>

      <!-- 核心功能（可修改） -->
      <div>
        <div class="flex items-center justify-between mb-2">
          <label class="block text-sm font-medium text-slate-300">
            核心功能 <span class="text-xs font-normal text-slate-500">（可手动修改）</span>
          </label>
          <button type="button" class="text-xs text-indigo-400 hover:text-indigo-300" @click="addFeature">
            + 添加功能
          </button>
        </div>
        <div v-if="form.features.length === 0" class="text-xs text-slate-600 border border-dashed border-slate-800 rounded-lg p-3">
          暂无核心功能，点击右上角「添加功能」补充。
        </div>
        <div v-else class="space-y-2">
          <div v-for="(f, i) in form.features" :key="i" class="flex items-center gap-2">
            <span class="w-5 shrink-0 text-right text-xs text-slate-600">{{ i + 1 }}</span>
            <input
              v-model="form.features[i]"
              class="input flex-1"
              placeholder="例如：文章发布与编辑"
            />
            <button type="button" class="p-2 rounded text-slate-500 hover:text-red-400 hover:bg-slate-800 transition" @click="removeFeature(i)">
              <X class="w-4 h-4" />
            </button>
          </div>
        </div>
        <p class="text-xs text-slate-500 mt-1">核心功能会写入需求描述，供 AI 生成页面与接口。</p>
      </div>

      <!-- 需求细节 -->
      <div>
        <label class="block text-sm font-medium text-slate-300 mb-2">需求细节（可修改）</label>
        <textarea
          v-model="form.description"
          class="input min-h-[120px] resize-none"
          placeholder="补充或调整需求细节..."
          required
        ></textarea>
      </div>

      <!-- 远端 Git 仓库 -->
      <div class="border-t border-slate-800 pt-6">
        <label class="flex items-start gap-3 cursor-pointer select-none">
          <input v-model="form.create_remote" type="checkbox" class="mt-1 w-4 h-4 accent-indigo-500" />
          <div>
            <div class="text-sm font-medium text-slate-200 flex items-center gap-2">
              <GitBranch class="w-4 h-4 text-indigo-400" /> 同步创建远端 Git 仓库
            </div>
            <p class="text-xs text-slate-500 mt-0.5">创建项目后自动在所选平台建仓，并推送初始代码。</p>
          </div>
        </label>

        <div v-if="form.create_remote" class="mt-4 space-y-4">
          <div class="grid grid-cols-4 gap-2">
            <button
              v-for="p in platforms" :key="p.value" type="button"
              class="p-3 rounded-lg border text-sm transition-all text-left"
              :class="form.remote_platform === p.value
                ? 'border-indigo-500 bg-indigo-500/15'
                : 'border-slate-700 hover:border-slate-600 bg-slate-900/50'"
              @click="form.remote_platform = p.value"
            >
              <div class="font-medium">{{ p.label }}</div>
              <div class="text-[11px] text-slate-500 mt-0.5">{{ p.desc }}</div>
            </button>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-medium text-slate-400 mb-1">组织 / 命名空间（可空）</label>
              <input v-model="form.remote_owner" class="input" placeholder="默认创建到当前账号下" />
            </div>
            <div class="flex items-end pb-2">
              <label class="flex items-center gap-2 text-sm text-slate-300 select-none cursor-pointer">
                <input v-model="form.remote_private" type="checkbox" class="w-4 h-4 accent-indigo-500" />
                私有仓库
              </label>
            </div>
          </div>

          <div
            v-if="envCredentialReady"
            class="p-3 rounded-lg bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 text-xs flex items-center gap-2"
          >
            <ShieldCheck class="w-4 h-4 shrink-0" />
            已检测到 {{ form.remote_platform }} 环境变量凭据，下方用户名 / Token 可留空
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-medium text-slate-400 mb-1">用户名</label>
              <input
                v-model="form.remote_username"
                class="input"
                :placeholder="envCredentialReady ? '使用环境变量凭据' : 'Gitee 必填，其它平台可空'"
              />
            </div>
            <div>
              <label class="block text-xs font-medium text-slate-400 mb-1">Access Token / PAT</label>
              <input
                v-model="form.remote_token"
                type="password"
                class="input"
                :placeholder="envCredentialReady ? '使用环境变量凭据' : '平台生成的私人令牌'"
              />
            </div>
          </div>

          <p class="text-xs text-slate-500">
            也可以在用户环境变量中预配置，例如
            <code class="text-slate-400">KILNIX_GITEE_TOKEN</code> /
            <code class="text-slate-400">KILNIX_GITHUB_TOKEN</code>，
            重启 Kilnix Server 后生效。
          </p>
        </div>
      </div>

      <div v-if="submitError" class="flex items-start gap-2 rounded-xl border border-red-500/40 bg-red-500/10 px-3 py-2 text-sm text-red-300">
        <span>⚠️</span>
        <span>{{ submitError }}</span>
      </div>

      <div class="flex gap-3">
        <button type="button" class="btn-secondary" @click="step = 1">上一步</button>
        <button type="submit" class="btn-primary flex-1 justify-center text-base py-3" :disabled="submitting">
          <Loader2 v-if="submitting" class="w-4 h-4 animate-spin" />
          <Rocket v-else class="w-4 h-4" />
          {{ submitting ? '锻造中...' : '🔥 开始锻造' }}
        </button>
      </div>
    </form>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import {
  ArrowLeft, Sparkles, Rocket, Loader2, GitBranch, ShieldCheck, Lightbulb,
  Globe, MessageCircle, Smartphone, Monitor, Mic, Square, X, ChevronDown
} from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'
import {
  api,
  type CredentialStatus,
  type CreateProjectBody,
  type ProjectSuggestion,
  type TechComponent
} from '@/api'

const store = useAppStore()
const router = useRouter()

const appTypes = [
  { value: 'web', label: 'Web 网站', desc: '浏览器访问', icon: Globe },
  { value: 'wechat', label: '微信小程序', desc: '原生小程序', icon: MessageCircle },
  { value: 'android', label: '安卓应用', desc: 'Kotlin + Compose', icon: Smartphone },
  { value: 'windows', label: 'Windows 桌面', desc: 'Wails 桌面 exe', icon: Monitor }
]

const stacksByType: Record<string, { value: string; label: string; desc: string }[]> = {
  web: [
    { value: 'go-vue3', label: 'Go + Vue3', desc: 'Vue 3.5 · Go 1.22 · 内存' },
    { value: 'go-vue3-sqlite', label: 'Go + Vue3 + SQLite', desc: 'SQLite 3 · GORM 1.25' },
    { value: 'go-vue3-postgres', label: 'Go + Vue3 + Postgres', desc: 'PostgreSQL 16 · GORM 1.25' },
    { value: 'java-springboot-mp', label: 'Spring Boot + MyBatis-Plus', desc: 'Boot 3.3.5 · MP 3.5.7 · MySQL 8' },
    { value: 'java-springcloud-alibaba', label: 'Spring Cloud Alibaba', desc: 'Nacos 2.3 · Redis 7.2 · RocketMQ 5' },
    { value: 'java-spring-ai', label: 'Spring Boot + Spring AI', desc: 'Boot 3.4.5 · Spring AI 1.0' }
  ],
  wechat: [
    { value: 'wechat-native', label: '原生微信小程序', desc: '基础库 3.5 · WXML/WXSS' }
  ],
  android: [
    { value: 'android-kotlin-compose', label: 'Kotlin + Jetpack Compose', desc: 'Kotlin 2.0 · Compose 2024.09' }
  ],
  windows: [
    { value: 'wails-vue3', label: 'Wails v2（Go + Vue3）', desc: 'Wails 2.9.1 · Go 1.22' }
  ]
}

const DEFAULT_STACK: Record<string, string> = {
  web: 'go-vue3',
  wechat: 'wechat-native',
  android: 'android-kotlin-compose',
  windows: 'wails-vue3'
}

const stacks = computed(() => stacksByType[form.app_type] || stacksByType.web)

function appTypeLabel(t: string) {
  return appTypes.find(x => x.value === t)?.label || 'Web 网站'
}

const platforms = [
  { value: 'gitee', label: 'Gitee', desc: '国内码云' },
  { value: 'github', label: 'GitHub', desc: '国际主流' },
  { value: 'gitlab', label: 'GitLab', desc: 'GitLab.com' },
  { value: 'gitcode', label: 'GitCode', desc: '华为云' }
]

const step = ref<1 | 2>(1)
const idea = ref('')
const suggesting = ref(false)
const suggestErr = ref('')
const suggestions = ref<ProjectSuggestion[]>([])
const selectedSuggestion = ref(-1)
const submitting = ref(false)
const submitError = ref('')

const form = reactive({
  name: '',
  description: '',
  app_type: 'web',
  tech_stack: 'go-vue3',
  frontend: 'vue',
  ui: 'element-plus',
  features: [] as string[],
  create_remote: false,
  remote_platform: 'gitee',
  remote_owner: '',
  remote_private: false,
  remote_username: '',
  remote_token: ''
})

function addFeature() {
  form.features.push('')
}

function removeFeature(i: number) {
  form.features.splice(i, 1)
}

function selectAppType(t: string) {
  form.app_type = t
  form.tech_stack = DEFAULT_STACK[t] || 'go-vue3'
  // 手动改类型后，取消推荐方案的选中态（推荐方案仍然保留）
  selectedSuggestion.value = -1
  resetTechOverrides()
  showTechDetail.value = false
}

// ---------- 技术选型明细 ----------
const CATEGORY_LABELS: Record<string, string> = {
  language: '语言', framework: '框架', orm: 'ORM / 持久层',
  frontend: '前端', backend: '后端', database: '数据库', storage: '文件存储',
  cache: '缓存', registry: '注册中心', config: '配置中心', gateway: '网关',
  mq: '消息队列', ai: '大模型', vector: '向量库',
  build: '构建工具', state: '状态管理', network: '网络请求', ui: 'UI 组件库'
}

const currentStack = computed(() => store.stackById(form.tech_stack))
const currentFrontend = computed(() => store.frontendById(form.frontend))

// ---------- 技术选型明细（默认收起，可自定义技术名与版本）----------
const showTechDetail = ref(false)
const techOverrides = reactive<Record<string, { name: string; version: string }>>({})

interface EditableTech {
  key: string
  category: string
  defaultName: string
  defaultVersion: string
  name: string
  version: string
  note?: string
}

function buildTechRow(key: string, c: TechComponent): EditableTech {
  const ov = techOverrides[key]
  return {
    key,
    category: c.category,
    defaultName: c.name,
    defaultVersion: c.version,
    name: ov?.name || c.name,
    version: ov?.version || c.version,
    note: c.note
  }
}

const backendTechRows = computed(() =>
  (currentStack.value?.components || []).map((c, i) =>
    buildTechRow(`b:${form.tech_stack}:${c.category}:${i}`, c)
  )
)

const frontendTechRows = computed(() => {
  if (form.app_type !== 'web' || !currentFrontend.value) return [] as EditableTech[]
  const rows = currentFrontend.value.components.map((c, i) =>
    buildTechRow(`f:${form.frontend}:${c.category}:${i}`, c)
  )
  const ui = currentFrontend.value.uis.find(u => u.id === form.ui)
  if (ui) {
    rows.push(buildTechRow(`ui:${form.frontend}:${form.ui}`, { category: 'ui', name: ui.name, version: ui.version }))
  }
  return rows
})

function groupRows(rows: EditableTech[]) {
  const map: Record<string, EditableTech[]> = {}
  for (const r of rows) {
    ;(map[r.category] ||= []).push(r)
  }
  return Object.entries(map).map(([category, items]) => ({
    category,
    label: CATEGORY_LABELS[category] || category,
    items
  }))
}

const groupedBackendRows = computed(() => groupRows(backendTechRows.value))
const groupedFrontendRows = computed(() => groupRows(frontendTechRows.value))

// 所有技术栈中可选的「技术名 + 版本」集合
const techCatalog = computed<TechComponent[]>(() => {
  const list: TechComponent[] = []
  for (const s of store.stacks) list.push(...s.components)
  for (const f of store.frontends) {
    list.push(...f.components)
    for (const u of f.uis) list.push({ category: 'ui', name: u.name, version: u.version })
  }
  return list
})

function techNameOptions(row: EditableTech): string[] {
  const names = new Set<string>([row.defaultName, row.name])
  for (const c of techCatalog.value) {
    if (c.category === row.category) names.add(c.name)
  }
  return Array.from(names)
}

function techVersionOptions(row: EditableTech): string[] {
  const versions = new Set<string>([row.defaultVersion, row.version])
  for (const c of techCatalog.value) {
    if (c.category === row.category && c.name === row.name) versions.add(c.version)
  }
  return Array.from(versions)
}

function onTechNameChange(row: EditableTech, name: string) {
  // UI 组件库与前端框架联动
  if (row.category === 'ui') {
    for (const f of store.frontends) {
      const u = f.uis.find(x => x.name === name)
      if (u) {
        form.frontend = f.id
        form.ui = u.id
        return
      }
    }
  }
  const matches = techCatalog.value.filter(c => c.category === row.category && c.name === name)
  let version = row.version
  if (!matches.some(c => c.version === version)) {
    version = matches[0]?.version || row.defaultVersion
  }
  techOverrides[row.key] = { name, version }
}

function onTechVersionChange(row: EditableTech, version: string) {
  techOverrides[row.key] = { name: row.name, version }
}

function resetTechOverrides() {
  for (const key of Object.keys(techOverrides)) delete techOverrides[key]
}

const changedTechRows = computed(() =>
  [...backendTechRows.value, ...frontendTechRows.value].filter(
    r => r.name !== r.defaultName || r.version !== r.defaultVersion
  )
)

function selectStack(value: string) {
  form.tech_stack = value
  resetTechOverrides()
}

function selectFrontend(id: string) {
  form.frontend = id
  const f = store.frontendById(id)
  if (!f?.uis.some(u => u.id === form.ui)) {
    form.ui = f?.uis[0]?.id || (id === 'react' ? 'ant-design' : 'element-plus')
  }
}

function frontendLabel(id?: string) {
  const f = store.frontendById(id || '')
  if (f) return `${f.name} ${f.version}`
  return id === 'react' ? 'React' : 'Vue 3'
}

function uiLabel(id?: string) {
  for (const f of store.frontends) {
    const u = f.uis.find(x => x.id === id)
    if (u) return `${u.name} ${u.version}`
  }
  const fallback: Record<string, string> = {
    'element-plus': 'Element Plus',
    'ant-design-vue': 'Ant Design Vue',
    'ant-design': 'Ant Design'
  }
  return fallback[id || ''] || 'Element Plus'
}

function stackSummary(id: string) {
  return store.stackById(id)?.summary || stackLabel(id)
}

const credStatus = ref<CredentialStatus | null>(null)

const envCredentialReady = computed(() => {
  const s = credStatus.value
  if (!s) return false
  return !!(s as any)[form.remote_platform] || s.generic
})

function stackLabel(value: string, appType?: string) {
  const list = stacksByType[appType || form.app_type] || stacksByType.web
  return list.find(s => s.value === value)?.label || value
}

onMounted(async () => {
  store.loadStacks().catch(() => {})
  try {
    credStatus.value = await api.credentialStatus()
  } catch {
    // 后端不可用时静默忽略
  }
})

// ---------- 语音输入（浏览器 Web Speech API，零成本）----------
const recognizing = ref(false)
const speechSupported = ref(false)
const speechErr = ref('')
const interimText = ref('')
let recognition: any = null

function getSpeechCtor(): any {
  return (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition
}

onMounted(() => {
  speechSupported.value = !!getSpeechCtor()
})

onUnmounted(() => {
  try { recognition?.stop() } catch {}
})

function toggleSpeech() {
  if (recognizing.value) {
    try { recognition?.stop() } catch {}
    return
  }
  speechErr.value = ''
  const Ctor = getSpeechCtor()
  if (!Ctor) {
    speechErr.value = '当前浏览器不支持语音识别，建议使用 Edge 或 Chrome'
    return
  }

  const rec = new Ctor()
  rec.lang = 'zh-CN'
  rec.interimResults = true
  rec.continuous = false
  rec.maxAlternatives = 1

  rec.onstart = () => {
    recognizing.value = true
    interimText.value = ''
  }
  rec.onresult = (event: any) => {
    let interim = ''
    for (let i = event.resultIndex; i < event.results.length; i++) {
      const res = event.results[i]
      if (res.isFinal) {
        const text = String(res[0]?.transcript || '').trim()
        if (text) {
          idea.value = idea.value ? idea.value.trimEnd() + ' ' + text : text
        }
      } else {
        interim += res[0]?.transcript || ''
      }
    }
    interimText.value = interim
  }
  rec.onerror = (e: any) => {
    recognizing.value = false
    interimText.value = ''
    if (e.error === 'not-allowed' || e.error === 'service-not-allowed') {
      speechErr.value = '麦克风权限被拒绝，请在浏览器地址栏允许麦克风后重试'
    } else if (e.error === 'network') {
      speechErr.value = '语音识别服务不可用，建议改用 Edge 浏览器'
    } else if (e.error === 'no-speech') {
      speechErr.value = '没有识别到语音，请再试一次'
    } else {
      speechErr.value = '语音识别失败：' + e.error
    }
  }
  rec.onend = () => {
    recognizing.value = false
    interimText.value = ''
  }

  recognition = rec
  try {
    rec.start()
  } catch (e: any) {
    recognizing.value = false
    speechErr.value = '无法启动语音识别：' + (e?.message || e)
  }
}

async function getSuggestions() {
  if (recognizing.value) {
    try { recognition?.stop() } catch {}
  }
  const text = idea.value.trim()
  if (!text || suggesting.value) return
  suggestErr.value = ''
  suggesting.value = true
  try {
    const res = await api.suggest(text)
    suggestions.value = res.suggestions || []
    if (suggestions.value.length > 0) {
      applySuggestion(0)
    } else {
      selectedSuggestion.value = -1
      form.description = text
    }
    step.value = 2
  } catch (e: any) {
    suggestErr.value = e.message || 'AI 推荐失败，请稍后重试'
  } finally {
    suggesting.value = false
  }
}

function applySuggestion(i: number) {
  const s = suggestions.value[i]
  if (!s) return
  selectedSuggestion.value = i
  resetTechOverrides()
  showTechDetail.value = false
  form.name = s.name
  form.app_type = s.app_type || 'web'
  form.tech_stack = s.tech_stack || DEFAULT_STACK[form.app_type] || 'go-vue3'
  form.frontend = s.frontend === 'react' ? 'react' : 'vue'
  form.ui = s.ui || (form.frontend === 'react' ? 'ant-design' : 'element-plus')
  form.features = (s.features || []).map(f => f.trim()).filter(Boolean)
  form.description = idea.value.trim()
}

function skipSuggest() {
  suggestions.value = []
  selectedSuggestion.value = -1
  resetTechOverrides()
  showTechDetail.value = false
  form.name = ''
  form.app_type = 'web'
  form.tech_stack = DEFAULT_STACK.web
  form.frontend = 'vue'
  form.ui = 'element-plus'
  form.features = []
  form.description = idea.value.trim()
  step.value = 2
}

async function submit() {
  submitting.value = true
  try {
    submitError.value = ''
    const features = form.features.map(f => f.trim()).filter(Boolean)
    const description = features.length > 0
      ? `${form.description.trim()}\n\n核心功能：\n${features.map(f => `- ${f}`).join('\n')}`
      : form.description
    const body: CreateProjectBody = {
      name: form.name,
      description,
      app_type: form.app_type as any,
      tech_stack: form.tech_stack
    }
    if (form.app_type === 'web') {
      body.frontend = form.frontend as any
      body.ui = form.ui
    }
    if (changedTechRows.value.length > 0) {
      body.custom_tech = changedTechRows.value.map(r => ({
        category: r.category,
        name: r.name,
        version: r.version,
        note: r.note
      }))
    }
    if (form.create_remote) {
      body.create_remote = true
      body.remote_platform = form.remote_platform
      body.remote_owner = form.remote_owner || undefined
      body.remote_private = form.remote_private
      body.remote_username = form.remote_username || undefined
      body.remote_token = form.remote_token || undefined
    }
    const p = await store.createProject(body)
    router.push({ name: 'project', params: { id: p.id } })
  } catch (e: any) {
    submitError.value = '创建失败: ' + e.message
  } finally {
    submitting.value = false
  }
}
</script>

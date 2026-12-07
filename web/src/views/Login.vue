<template>
  <div class="min-h-full flex items-center justify-center px-4 py-12">
    <div class="w-full max-w-sm">
      <div class="flex flex-col items-center mb-8">
        <div class="w-14 h-14 rounded-2xl bg-gradient-to-br from-indigo-500 via-fuchsia-500 to-cyan-400 flex items-center justify-center shadow-lg shadow-indigo-500/20">
          <Zap class="w-7 h-7 text-white" />
        </div>
        <h1 class="mt-4 text-2xl font-bold bg-gradient-to-r from-indigo-400 to-fuchsia-400 bg-clip-text text-transparent">Kilnix</h1>
        <p class="text-xs text-slate-500 mt-1">登录后开始构建你的应用</p>
      </div>

      <form class="card p-6 space-y-4" @submit.prevent="submit">
        <div>
          <label class="text-xs font-medium text-slate-400 mb-1 block">用户名</label>
          <input v-model="username" class="input" autocomplete="username" placeholder="admin" />
        </div>
        <div>
          <label class="text-xs font-medium text-slate-400 mb-1 block">密码</label>
          <input v-model="password" type="password" class="input" autocomplete="current-password" placeholder="••••••••" />
        </div>
        <div v-if="err" class="p-2.5 rounded-lg bg-red-500/10 border border-red-500/30 text-red-300 text-xs">{{ err }}</div>
        <button class="btn-primary w-full justify-center" :disabled="loading || !username || !password">
          <Loader2 v-if="loading" class="w-4 h-4 animate-spin" />
          <LogIn v-else class="w-4 h-4" />
          {{ loading ? '登录中...' : '登录' }}
        </button>
      </form>

      <div class="mt-5 text-xs text-slate-500 space-y-1 text-center">
        <p>测试账号：<span class="text-slate-300 font-mono">admin / admin123</span>（超管）</p>
        <p><span class="text-slate-300 font-mono">user / user123</span>（普通用户）</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Zap, LogIn, Loader2 } from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()

const username = ref('')
const password = ref('')
const loading = ref(false)
const err = ref('')

async function submit() {
  if (!username.value || !password.value || loading.value) return
  loading.value = true
  err.value = ''
  try {
    await auth.login(username.value.trim(), password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    router.replace(redirect)
  } catch (e: any) {
    err.value = e.message || '登录失败'
  } finally {
    loading.value = false
  }
}
</script>

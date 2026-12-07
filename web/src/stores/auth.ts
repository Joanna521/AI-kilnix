import { defineStore } from 'pinia'
import { api, TOKEN_KEY, type AuthUser } from '@/api'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem(TOKEN_KEY) || '',
    user: null as AuthUser | null
  }),

  getters: {
    isSuperAdmin: (s) => s.user?.role === 'super_admin',
    roleLabel: (s) => (s.user?.role === 'super_admin' ? '超级管理员' : '普通用户')
  },

  actions: {
    async login(username: string, password: string) {
      const r = await api.login(username, password)
      this.token = r.token
      this.user = r.user
      localStorage.setItem(TOKEN_KEY, r.token)
      return r.user
    },

    async loadMe() {
      if (!this.token) return null
      try {
        const r = await api.me()
        this.user = r.user
        return r.user
      } catch {
        this.logout()
        return null
      }
    },

    logout() {
      this.token = ''
      this.user = null
      localStorage.removeItem(TOKEN_KEY)
    }
  }
})

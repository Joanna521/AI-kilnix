import { defineStore } from 'pinia'
import { api, type Project, type Evolution, type CreateProjectBody, type StackDetail, type FrontendDetail } from '@/api'

export const useAppStore = defineStore('app', {
  state: () => ({
    projects: [] as Project[],
    current: null as Project | null,
    evolutions: [] as Evolution[],
    stacks: [] as StackDetail[],
    frontends: [] as FrontendDetail[],
    loading: false
  }),

  actions: {
    async loadProjects() {
      this.loading = true
      try {
        this.projects = await api.listProjects()
      } finally {
        this.loading = false
      }
    },

    async loadStacks() {
      if (this.stacks.length > 0 && this.frontends.length > 0) return
      const res = await api.listStacks()
      this.stacks = res.stacks || []
      this.frontends = res.frontends || []
    },

    stackById(id: string) {
      return this.stacks.find(s => s.id === id)
    },

    frontendById(id: string) {
      return this.frontends.find(f => f.id === id)
    },

    async openProject(id: number) {
      // 并行拉取项目与演进历史，减少一次串行往返。
      const [project, evolutions] = await Promise.all([
        api.getProject(id),
        api.listEvolutions(id)
      ])
      this.current = project
      this.evolutions = evolutions
    },

    async refreshCurrent() {
      if (!this.current) return
      this.current = await api.getProject(this.current.id)
      this.evolutions = await api.listEvolutions(this.current.id)
    },

    async createProject(body: CreateProjectBody) {
      const p = await api.createProject(body)
      await this.loadProjects()
      return p
    },

    async deleteProject(id: number) {
      await api.deleteProject(id)
      await this.loadProjects()
      if (this.current?.id === id) {
        this.current = null
        this.evolutions = []
      }
    },

    async evolve(instruction: string, triggerType = 'maintain') {
      if (!this.current) throw new Error('未选择项目')
      const evo = await api.evolve(this.current.id, instruction, triggerType)
      await this.refreshCurrent()
      return evo
    }
  }
})

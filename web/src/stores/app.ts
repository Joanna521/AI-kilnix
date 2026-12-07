import { defineStore } from 'pinia'
import { api, fetchAppStatus, fetchAppStatusOf, fetchSystemStatus, type Project, type Evolution, type CreateProjectBody, type StackDetail, type FrontendDetail, type AppStatus, type SystemStatus } from '@/api'

// 应用运行状态轮询定时器：放在模块作用域，避免进入响应式 state 造成不必要的依赖追踪
let appStatusTimer: ReturnType<typeof setInterval> | null = null
// 系统运行状态轮询定时器（同样置于模块作用域）
let systemStatusTimer: ReturnType<typeof setInterval> | null = null
// 单实例（当前进程）应用状态轮询定时器，首页应用卡片头部状态标识使用
let appStatusInfoTimer: ReturnType<typeof setInterval> | null = null

// 默认轮询间隔（毫秒），与首页卡片状态徽标的刷新节奏保持一致
const DEFAULT_APP_STATUS_INTERVAL = 10000
// 系统运行状态默认轮询间隔（毫秒），节奏比单个应用状态更缓
const DEFAULT_SYSTEM_STATUS_INTERVAL = 30000
// 单实例应用状态默认轮询间隔（毫秒），与首页 Home.vue 的 30s 节奏对齐
const DEFAULT_APP_STATUS_INFO_INTERVAL = 30000

export const useAppStore = defineStore('app', {
  state: () => ({
    projects: [] as Project[],
    current: null as Project | null,
    evolutions: [] as Evolution[],
    stacks: [] as StackDetail[],
    frontends: [] as FrontendDetail[],
    loading: false,
    // 应用运行状态（首页卡片右上角状态徽标使用）
    appStatus: [] as AppStatus[],
    appStatusLoading: false,
    appStatusError: '',
    appStatusUpdatedAt: 0,
    appStatusInterval: DEFAULT_APP_STATUS_INTERVAL,
    // 系统整体运行状态（首页应用卡片右上角的系统状态标识使用）
    // null 表示尚未获取或获取失败，UI 侧据此渲染灰色「未知」状态
    systemStatus: null as SystemStatus | null,
    systemStatusLoading: false,
    systemStatusError: '',
    systemStatusUpdatedAt: 0,
    systemStatusInterval: DEFAULT_SYSTEM_STATUS_INTERVAL,
    // 单实例（当前 Kilnix 进程）运行状态：首页应用卡片头部状态圆点标识使用
    // null 表示尚未获取或获取失败，UI 侧据此渲染灰色「未知」状态
    appStatusInfo: null as AppStatus | null,
    appStatusInfoLoading: false,
    appStatusInfoError: '',
    appStatusInfoUpdatedAt: 0,
    appStatusInfoInterval: DEFAULT_APP_STATUS_INFO_INTERVAL
  }),

  getters: {
    /** 按应用名查找状态，未命中返回 null（UI 侧据此渲染“未知”徽标） */
    appStatusByName: (state) => (name: string) => state.appStatus.find(s => s.name === name) || null,
    /** 应用是否处于运行中 */
    isAppRunning: (state) => (name: string) => {
      const hit = state.appStatus.find(s => s.name === name)
      return !!hit && hit.state === 'running'
    },
    /** 运行中的应用数量 */
    runningAppCount: (state) => state.appStatus.filter(s => s.state === 'running').length,
    /** 系统运行状态标识：running / degraded / stopped，无数据时为 unknown */
    systemState: (state): string => state.systemStatus?.state || state.systemStatus?.status || 'unknown',
    /** 系统是否处于运行中 */
    isSystemRunning: (state) => !!state.systemStatus && (state.systemStatus.state || state.systemStatus.status) === 'running',
    /** 系统是否处于异常（降级）状态 */
    isSystemDegraded: (state) => !!state.systemStatus && (state.systemStatus.state || state.systemStatus.status) === 'degraded',
    /** 单实例状态标识：running / degraded / stopped，无数据时为 unknown */
    instanceState: (state): string => state.appStatusInfo?.state || state.appStatusInfo?.status || 'unknown',
    /** 单实例是否处于运行中（仅 running 才展示动效） */
    isInstanceRunning: (state): boolean => (state.appStatusInfo?.state || state.appStatusInfo?.status) === 'running',
    /** 单实例是否处于降级状态 */
    isInstanceDegraded: (state): boolean => (state.appStatusInfo?.state || state.appStatusInfo?.status) === 'degraded',
    /** 单实例是否已停止 */
    isInstanceStopped: (state): boolean => (state.appStatusInfo?.state || state.appStatusInfo?.status) === 'stopped',
    /** 单实例运行时长（秒），无数据时为 0 */
    instanceUptimeSeconds: (state): number => {
      const info = state.appStatusInfo
      if (!info) return 0
      if (typeof info.uptime_seconds === 'number' && !Number.isNaN(info.uptime_seconds)) return info.uptime_seconds
      return 0
    },
    /** 单实例进程 PID，无数据时为 0 */
    instancePid: (state): number => state.appStatusInfo?.pid || 0,
    /** 单实例版本号，无数据时为空串 */
    instanceVersion: (state): string => state.appStatusInfo?.version || '',
    /** 单实例监听端口，无数据时为 0 */
    instancePort: (state): number => state.appStatusInfo?.port || 0,
    /** 状态标识文案（中文），供首页应用卡片头部展示 */
    instanceStateLabel: (state): string => {
      const s = state.appStatusInfo?.state || state.appStatusInfo?.status || 'unknown'
      if (s === 'running') return '运行中'
      if (s === 'degraded') return '降级'
      if (s === 'stopped') return '已停止'
      return '未知'
    }
  },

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
    },

    /**
     * 拉取全部已注册应用的运行状态，供首页卡片徽标使用。
     * force=false 时若数据仍在轮询间隔内则复用缓存，避免重复请求。
     * 失败不抛出，保留上一次结果并记录错误信息，保证首页主流程可用。
     */
    async loadAppStatus(force = false) {
      if (this.appStatusLoading) return
      if (!force && this.appStatus.length > 0 && Date.now() - this.appStatusUpdatedAt < this.appStatusInterval) return
      this.appStatusLoading = true
      try {
        this.appStatus = await fetchAppStatus()
        this.appStatusError = ''
        this.appStatusUpdatedAt = Date.now()
      } catch (e) {
        this.appStatusError = e instanceof Error ? e.message : '获取应用运行状态失败'
      } finally {
        this.appStatusLoading = false
      }
    },

    /** 刷新单个应用状态（局部更新，不整体覆盖列表） */
    async refreshAppStatus(name: string) {
      if (!name) return null
      try {
        const status = await fetchAppStatusOf(name)
        if (!status) return null
        const idx = this.appStatus.findIndex(s => s.name === name)
        if (idx >= 0) this.appStatus.splice(idx, 1, status)
        else this.appStatus.push(status)
        this.appStatusError = ''
        this.appStatusUpdatedAt = Date.now()
        return status
      } catch (e) {
        this.appStatusError = e instanceof Error ? e.message : '获取应用运行状态失败'
        return null
      }
    },

    /** 启动应用状态轮询（默认 10s），页面卸载时务必调用 stopAppStatusPolling */
    startAppStatusPolling(interval?: number) {
      const ms = interval && interval > 0 ? interval : this.appStatusInterval
      this.appStatusInterval = ms
      this.stopAppStatusPolling()
      void this.loadAppStatus(true)
      appStatusTimer = setInterval(() => {
        void this.loadAppStatus(true)
      }, ms)
    },

    /** 停止应用状态轮询并清理定时器 */
    stopAppStatusPolling() {
      if (appStatusTimer !== null) {
        clearInterval(appStatusTimer)
        appStatusTimer = null
      }
    },

    /** 重置应用状态数据（离开首页等场景使用） */
    resetAppStatus() {
      this.stopAppStatusPolling()
      this.appStatus = []
      this.appStatusError = ''
      this.appStatusUpdatedAt = 0
      this.appStatusLoading = false
    },

    /**
     * 拉取单实例（当前进程）应用运行状态，供首页应用卡片头部状态标识使用。
     * 走 api.getAppStatus()（优先 /api/system/app-status，自动回退 /api/system/status），
     * 返回值已由 api 层归一化为 AppStatus。
     * force=false 时若数据仍在轮询间隔内则复用缓存，避免重复请求。
     * 失败不抛出：保留上一次数据（UI 提示自动重试），不阻断卡片渲染。
     */
    async loadAppStatusInfo(force = false) {
      if (this.appStatusInfoLoading) return
      if (!force && this.appStatusInfo && Date.now() - this.appStatusInfoUpdatedAt < this.appStatusInfoInterval) return
      this.appStatusInfoLoading = true
      try {
        const info = await api.getAppStatus()
        this.appStatusInfo = info || null
        this.appStatusInfoError = ''
        this.appStatusInfoUpdatedAt = Date.now()
      } catch (e) {
        // 拉取失败保留上次数据，仅记录错误信息，由 UI 提示「将自动重试」
        this.appStatusInfoError = e instanceof Error ? e.message : '获取应用运行状态失败'
      } finally {
        this.appStatusInfoLoading = false
      }
    },

    /** 兼容别名：等价于 loadAppStatusInfo，便于组件按 fetchAppStatusInfo 语义调用 */
    async fetchAppStatusInfo(force = false) {
      await this.loadAppStatusInfo(force)
      return this.appStatusInfo
    },

    /** 启动单实例应用状态轮询（默认 30s），页面卸载时务必调用 stopAppStatusInfoPolling */
    startAppStatusInfoPolling(interval?: number) {
      const ms = interval && interval > 0 ? interval : this.appStatusInfoInterval
      this.appStatusInfoInterval = ms
      this.stopAppStatusInfoPolling()
      void this.loadAppStatusInfo(true)
      appStatusInfoTimer = setInterval(() => {
        void this.loadAppStatusInfo(true)
      }, ms)
    },

    /** 停止单实例应用状态轮询并清理定时器 */
    stopAppStatusInfoPolling() {
      if (appStatusInfoTimer !== null) {
        clearInterval(appStatusInfoTimer)
        appStatusInfoTimer = null
      }
    },

    /** 重置单实例应用状态数据（离开首页等场景使用） */
    resetAppStatusInfo() {
      this.stopAppStatusInfoPolling()
      this.appStatusInfo = null
      this.appStatusInfoError = ''
      this.appStatusInfoUpdatedAt = 0
      this.appStatusInfoLoading = false
    },

    /**
     * 拉取系统整体运行状态，供首页应用卡片右上角的系统状态标识使用。
     * force=false 时若数据仍在轮询间隔内则复用缓存，避免重复请求。
     * 失败时置空（UI 渲染灰色「未知」）并记录错误信息，不抛出、不阻断卡片渲染。
     */
    async loadSystemStatus(force = false) {
      if (this.systemStatusLoading) return
      if (!force && this.systemStatus && Date.now() - this.systemStatusUpdatedAt < this.systemStatusInterval) return
      this.systemStatusLoading = true
      try {
        this.systemStatus = await fetchSystemStatus()
        this.systemStatusError = ''
        this.systemStatusUpdatedAt = Date.now()
      } catch (e) {
        // 异常降级为 unknown：清空数据，避免展示过期状态
        this.systemStatus = null
        this.systemStatusError = e instanceof Error ? e.message : '获取系统运行状态失败'
      } finally {
        this.systemStatusLoading = false
      }
    },

    /** 兼容别名：等价于 loadSystemStatus，便于组件按 fetchSystemStatus 语义调用 */
    async fetchSystemStatus(force = false) {
      await this.loadSystemStatus(force)
      return this.systemStatus
    },

    /** 启动系统状态轮询（默认 30s），页面卸载时务必调用 stopSystemStatusPolling */
    startSystemStatusPolling(interval?: number) {
      const ms = interval && interval > 0 ? interval : this.systemStatusInterval
      this.systemStatusInterval = ms
      this.stopSystemStatusPolling()
      void this.loadSystemStatus(true)
      systemStatusTimer = setInterval(() => {
        void this.loadSystemStatus(true)
      }, ms)
    },

    /** 停止系统状态轮询并清理定时器 */
    stopSystemStatusPolling() {
      if (systemStatusTimer !== null) {
        clearInterval(systemStatusTimer)
        systemStatusTimer = null
      }
    },

    /** 重置系统状态数据（离开首页等场景使用） */
    resetSystemStatus() {
      this.stopSystemStatusPolling()
      this.systemStatus = null
      this.systemStatusError = ''
      this.systemStatusUpdatedAt = 0
      this.systemStatusLoading = false
    },

    /** 一次性停止并重置应用列表、单实例与系统三类状态（路由离开首页时使用） */
    resetStatus() {
      this.resetAppStatus()
      this.resetAppStatusInfo()
      this.resetSystemStatus()
    }
  }
})

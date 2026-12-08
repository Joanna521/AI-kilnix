import axios from 'axios'

declare const __API_BASE__: string

// 实际使用的后端地址，空字符串表示与前端同源（由后端直接托管静态资源）
export const API_BASE: string = import.meta.env.VITE_API_BASE || __API_BASE__ || ''

export const http = axios.create({
  baseURL: API_BASE,
  timeout: 30000
})

const TOKEN_KEY = 'kilnix_token'

http.interceptors.request.use(config => {
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) {
    config.headers = config.headers || {}
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

http.interceptors.response.use(
  r => r.data,
  err => {
    const status = err?.response?.status
    if (status === 401) {
      localStorage.removeItem(TOKEN_KEY)
      if (!location.hash.startsWith('#/login')) {
        location.hash = '#/login'
      }
    }
    const msg = err?.response?.data?.error || err.message
    console.error('[API]', msg)
    return Promise.reject(new Error(msg))
  }
)

export { TOKEN_KEY }

// 判断错误是否为「路由未注册」类错误（响应拦截器会丢弃 err.response，这里同时兼容 message）
function isRouteMissing(err: any): boolean {
  const code = err?.response?.status
  if (code === 404 || code === 405 || code === 501) return true
  return /\b404\b|\b405\b|not found|method not allowed/i.test(String(err?.message || ''))
}

// ---------- 类型 ----------
export interface Project {
  id: number
  user_id: number
  name: string
  description: string
  app_type: 'web' | 'wechat' | 'android' | 'windows'
  tech_stack: string
  frontend: 'vue' | 'react'
  ui: string
  custom_tech: string
  git_path: string
  current_prd_version: string
  status: 'init' | 'generating' | 'ready' | 'broken'
  last_commit_hash: string
  created_at: string
  updated_at: string
}

export interface Evolution {
  id: number
  project_id: number
  trigger_type: 'create' | 'maintain' | 'fix' | 'refactor'
  trigger_text: string
  prd_version: string
  commit_hash: string
  parent_commit_hash: string
  changed_files: string // JSON string
  build_status: string
  test_result: string
  ai_model: string
  created_at: string
}

// 新建项目时可选的远端仓库参数
export interface RemoteRepoOptions {
  create_remote?: boolean
  remote_platform?: string
  remote_owner?: string
  remote_private?: boolean
  remote_username?: string
  remote_token?: string
}

// 用户自定义技术选型项
export interface CustomTechItem {
  category: string
  name: string
  version: string
  note?: string
}

export type CreateProjectBody = Omit<Partial<Project>, 'custom_tech'> & RemoteRepoOptions & {
  custom_tech?: CustomTechItem[]
}

// 各平台环境变量凭据是否已配置（只有布尔值）
export interface CredentialStatus {
  gitee: boolean
  github: boolean
  gitlab: boolean
  gitcode: boolean
  generic: boolean
}

// 单个平台的 Git 账号信息（不含 token）
export interface GitAccountInfo {
  platform: string
  username: string
  has_token: boolean
  token_env?: string
}

// 环境变量中的 Git 账号汇总
export interface GitAccounts {
  generic_username: string
  accounts: GitAccountInfo[]
}

// 已配置账号下的远端仓库（导入时选择）
export interface RemoteRepo {
  full_name: string
  name: string
  clone_url: string
  html_url: string
  default_branch: string
  private: boolean
  description: string
  updated_at: string
}

export interface RemoteRepoList {
  platform: string
  repos: RemoteRepo[]
  page: number
  per_page: number
  has_more: boolean
  credential_source: string
}

// 按平台批量导入结果
export interface ImportAllResult {
  platform: string
  total: number
  imported: { name: string; id: number }[]
  skipped: { name: string; reason: string }[]
  failed: { name: string; error: string }[]
}

// Git Token 有效性检测结果
export interface TokenTestResult {
  platform: string
  ok: boolean
  username: string
  message: string
  http_status?: number
  source: string
}

// 应用与 Git 仓库的绑定情况
export interface ProjectGitInfo {
  id: number
  name: string
  app_type: string
  git_path: string
  branch: string
  remote: string
  remote_url: string
  bound: boolean
  last_commit_hash: string
  updated_at: string
}

// 同步到 Git 的请求参数
export interface SyncGitBody {
  platform?: string
  owner?: string
  private?: boolean
  remote_url?: string
  username?: string
  token?: string
}

// 同步到 Git 的结果
export interface SyncGitResult {
  ok: boolean
  remote_url: string
  html_url?: string
  commit: string
  credential_source: string
  created: boolean
}

// AI 推荐的项目方案
export interface ProjectSuggestion {
  name: string
  title: string
  app_type: 'web' | 'wechat' | 'android' | 'windows'
  tech_stack: string
  frontend?: 'vue' | 'react'
  ui?: string
  reason: string
  features: string[]
}

// 技术栈明细
export interface TechComponent {
  category: string
  name: string
  version: string
  note?: string
}

export interface StackDetail {
  id: string
  name: string
  app_type: string
  summary: string
  components: TechComponent[]
}

// 前端 UI 组件库
export interface UIOption {
  id: string
  name: string
  version: string
}

// 前端主框架明细（仅 Web）
export interface FrontendDetail {
  id: string
  name: string
  version: string
  summary: string
  components: TechComponent[]
  uis: UIOption[]
}

// 系统详细设计图
export interface DesignDiagram {
  title: string
  type: 'architecture' | 'module' | 'er' | 'sequence' | string
  description: string
  mermaid: string
}

export interface DesignResult {
  overview: string
  diagrams: DesignDiagram[]
  generated_at: string
  model: string
}

// 项目运行状态
export interface RunStatus {
  project_id: number
  state: 'stopped' | 'starting' | 'running' | 'failed'
  urls: string[]
  logs: string[]
  entry?: string
  started_at: string
}

// 可启动的 Go 入口
export interface RunEntry {
  dir: string
  port: number
  has_http: boolean
}

// 测试 / 构建结果
export interface TestResult {
  ok: boolean
  output: string
}

// 打包状态
export interface PackageStatus {
  project_id: number
  state: 'idle' | 'building' | 'success' | 'failed'
  logs: string[]
  artifact: string
  size: number
  download_url: string
  started_at: string
}

// 可预览的功能页面
export interface PreviewPage {
  path: string
  label: string
}

// 登录用户
export interface AuthUser {
  id: number
  username: string
  role: 'super_admin' | 'user' | string
  email: string
}

export interface LoginResult {
  token: string
  user: AuthUser
}

// 系统配置（超管）
export interface ProviderCard {
  name: string
  provider: string
  base_url: string
  model: string
  models?: string[]
  api_key?: string          // 前端输入的新 key（改了才写）
  priority: number
  main: boolean
  enabled: boolean
  // 前端临时状态（不写盘）
  _storedMask?: string      // 后端返回的 key_hint (sk-xxxx****yyyy)
  _editingKey?: boolean     // 是否正在编辑 key
  _newModel?: string
  _testing?: boolean
  _testOk?: boolean
  _testLatency?: number
  _testErr?: string
}

export interface PublicProvider {
  name: string
  provider: string
  base_url: string
  model: string
  models: string[]
  has_key: boolean
  key_hint: string
  priority: number
  main: boolean
  enabled: boolean
}

export interface SystemConfig {
  providers: PublicProvider[]
  // 兼容老字段
  provider: string
  base_url: string
  model: string
  has_key: boolean
  key_hint: string
  key_source: string
}

// 对话改源码状态
export interface SelfDevStatus {
  state: 'idle' | 'running' | 'success' | 'failed'
  logs: string[]
  summary: string
  restarting: boolean
}

// 应用运行状态标识
// running=运行中 / degraded=异常（部分子服务不可用）/ stopped=已停止 / unknown=未知（探测失败或加载中）
export type AppStatusState = 'running' | 'degraded' | 'stopped' | 'unknown' | string

// 内置服务可用性（runner=应用运行 / debugger=调试 / generator=代码生成）
export interface SystemServices {
  runner?: boolean
  debugger?: boolean
  generator?: boolean
  [name: string]: boolean | undefined
}

// 应用 / 系统运行状态（首页应用卡片状态标识，定时轮询）
// 后端可能返回系统级单实例，也可能返回多应用条目，这里统一兼容：
// status=系统级字段名，state=应用级字段名，二者语义一致。
export interface AppStatus {
  name?: string
  status?: AppStatusState
  state?: AppStatusState
  running?: boolean
  pid?: number
  uptime?: string
  uptime_seconds?: number
  port?: number
  url?: string
  version?: string
  go_version?: string
  memory?: string
  memory_mb?: number
  goroutines?: number
  projects?: number
  project_count?: number
  services?: SystemServices
  started_at?: string
  checkedAt?: string
  checked_at?: string
  message?: string
}

// 系统整体运行状态（首页应用卡片右上角徽标，定时轮询）
export interface SystemStatus extends AppStatus {
  status: AppStatusState
  uptime: string
  pid: number
  port: number
  version: string
}

// 应用状态列表（后端可能返回 apps / status 字段，做兼容）
export interface AppStatusList {
  apps: AppStatus[]
  updated_at?: string
}

// ---------- 项目 ----------
export const api = {
  // ---------- 认证 ----------
  login: (username: string, password: string) =>
    http.post<any, LoginResult>('/api/v1/auth/login', { username, password }),

  me: () =>
    http.get<any, { user: AuthUser }>('/api/v1/auth/me'),

  // 当前使用的模型（所有登录用户可见）
  modelInfo: () =>
    http.get<any, { model: string; provider: string; enabled: boolean }>('/api/v1/system/model'),

  // ---------- 超管：系统配置 / 系统升级 ----------
  getSystemConfig: () =>
    http.get<any, { config: SystemConfig }>('/api/v1/system/config'),

  saveSystemConfig: (body: { providers?: ProviderCard[]; provider?: string; base_url?: string; model?: string; api_key?: string }) =>
    http.put<any, { config: SystemConfig }>('/api/v1/system/config', body),

  listModels: (provider: string, base_url: string, api_key?: string) =>
    http.get<any, { models: string[] }>('/api/v1/system/models', { params: { provider, base_url, api_key } }),

  testProvider: (provider: string, base_url: string, model: string, api_key?: string) =>
    http.post<any, { ok: boolean; latency_ms?: number; error?: string }>('/api/v1/system/test-provider', { provider, base_url, model, api_key }),

  restartSystem: () =>
    http.post<any, { restarting: boolean }>('/api/v1/system/restart', {}),

  selfDevStart: (instruction: string, history: string[] = []) =>
    http.post<any, SelfDevStatus>('/api/v1/system/selfdev', { instruction, history }, { timeout: 60000 }),

  selfDevStatus: () =>
    http.get<any, SelfDevStatus>('/api/v1/system/selfdev', { timeout: 15000 }),

  selfFiles: () =>
    http.get<any, { files: string[]; root: string }>('/api/v1/system/self-files', { timeout: 15000 }),

  selfRead: (path: string) =>
    http.get<any, { path: string; content: string; size: number }>('/api/v1/system/self-file', { params: { path } }),

  // 已注册应用的运行状态（多应用场景，首页列表使用）
  appStatus: () =>
    http.get<any, AppStatusList | AppStatus[]>('/api/system/apps/status', { timeout: 10000 }),

  // 单个应用的运行状态
  appStatusOf: (name: string) =>
    http.get<any, AppStatus>(`/api/system/apps/status/${encodeURIComponent(name)}`, { timeout: 10000 }),

  // 应用 / 系统整体运行状态（首页应用卡片状态标识，定时轮询）
  // 优先访问 /api/system/app-status，若后端未注册该路由则回退到 /api/system/status
  getAppStatus: () =>
    http.get<any, AppStatus>('/api/system/app-status', { timeout: 10000 }).catch((err: any) => {
      if (isRouteMissing(err)) {
        return http.get<any, AppStatus>('/api/system/status', { timeout: 10000 })
      }
      throw err
    }),

  // 兼容旧命名：等价于 getAppStatus()，走 /api/system/status
  getSystemStatus: () =>
    http.get<any, SystemStatus>('/api/system/status', { timeout: 10000 }),

  listProjects: (userId = 1) =>
    http.get<any, Project[]>('/api/v1/projects', { params: { user_id: userId } }),

  getProject: (id: number) =>
    http.get<any, Project>(`/api/v1/projects/${id}`),

  createProject: (body: CreateProjectBody) =>
    http.post<any, Project>('/api/v1/projects', body),

  deleteProject: (id: number) =>
    http.delete<any, any>(`/api/v1/projects/${id}`),

  // 技术栈明细（含版本号）
  listStacks: () =>
    http.get<any, { stacks: StackDetail[]; frontends: FrontendDetail[] }>('/api/v1/stacks'),

  // AI 推荐项目方案（appType 为空时由 AI 自动判断应用类型）
  suggest: (idea: string, appType = '') =>
    http.post<any, { suggestions: ProjectSuggestion[] }>(
      '/api/v1/projects/suggest',
      { idea, app_type: appType },
      { timeout: 180000 }
    ),

  // ---------- 演进 ----------
  // AI 演进是同步长请求（后端最长 10 分钟），不能用默认 30s 超时。
  evolve: (projectId: number, instruction: string, triggerType = 'maintain') =>
    http.post<any, Evolution>(`/api/v1/projects/${projectId}/evolve`, {
      instruction, trigger_type: triggerType
    }, { timeout: 900000 }),

  listEvolutions: (projectId: number) =>
    http.get<any, Evolution[]>(`/api/v1/projects/${projectId}/evolutions`),

  // 系统详细设计图
  getDesign: (projectId: number) =>
    http.get<any, { design: DesignResult | null }>(`/api/v1/projects/${projectId}/design`),

  generateDesign: (projectId: number) =>
    http.post<any, DesignResult>(`/api/v1/projects/${projectId}/design`, {}, { timeout: 300000 }),

  gitLog: (projectId: number) =>
    http.get<any, any[]>(`/api/v1/projects/${projectId}/git/log`),

  gitDiff: (projectId: number, from = '', to = '') =>
    http.get<any, { diff: string }>(`/api/v1/projects/${projectId}/git/diff`, {
      params: { from, to }
    }),

  // ---------- 项目文件（IDE 工作区） ----------
  listFiles: (projectId: number) =>
    http.get<any, { files: string[]; entry: string }>(`/api/v1/projects/${projectId}/files`),

  readFile: (projectId: number, path: string) =>
    http.get<any, { path: string; content: string }>(`/api/v1/projects/${projectId}/file`, {
      params: { path }
    }),

  saveFile: (projectId: number, path: string, content: string) =>
    http.put<any, { ok: boolean; path: string }>(`/api/v1/projects/${projectId}/file`, {
      path, content
    }),

  // ---------- 运行 / 测试 ----------
  runProject: (projectId: number, entry = '') =>
    http.post<any, RunStatus>(`/api/v1/projects/${projectId}/run`, { entry }, { timeout: 300000 }),

  runEntries: (projectId: number) =>
    http.get<any, { entries: RunEntry[] }>(`/api/v1/projects/${projectId}/entries`, { timeout: 15000 }),

  stopProject: (projectId: number) =>
    http.post<any, RunStatus>(`/api/v1/projects/${projectId}/stop`, {}, { timeout: 60000 }),

  runStatus: (projectId: number) =>
    http.get<any, RunStatus>(`/api/v1/projects/${projectId}/run`, { timeout: 15000 }),

  testProject: (projectId: number) =>
    http.post<any, TestResult>(`/api/v1/projects/${projectId}/test`, {}, { timeout: 300000 }),

  // ---------- 打包 / 下载 ----------
  packageProject: (projectId: number) =>
    http.post<any, PackageStatus>(`/api/v1/projects/${projectId}/package`, {}, { timeout: 300000 }),

  packageStatus: (projectId: number) =>
    http.get<any, PackageStatus>(`/api/v1/projects/${projectId}/package`, { timeout: 15000 }),

  // ---------- 预览页面 ----------
  listPages: (projectId: number) =>
    http.get<any, { pages: PreviewPage[] }>(`/api/v1/projects/${projectId}/pages`),

  // ---------- Gitee / Git 远端 ----------
  importFromGit: (body: { url: string; name?: string; username?: string; token?: string; branch?: string; user_id?: number }) =>
    http.post<any, Project>('/api/v1/projects/import', body),

  // 按平台批量导入全部仓库，同名项目由后端自动跳过（可能会 Clone 较久）
  importAllFromGit: (body: { platform: string; user_id?: number }) =>
    http.post<any, ImportAllResult>('/api/v1/projects/import-all', body, { timeout: 1800000 }),

  listRemotes: (projectId: number) =>
    http.get<any, { name: string; urls: string[] }[]>(`/api/v1/projects/${projectId}/remotes`),

  addRemote: (projectId: number, name: string, url: string) =>
    http.post<any, any>(`/api/v1/projects/${projectId}/remotes`, { name, url }),

  push: (projectId: number, remote = 'origin', username = '', token = '') =>
    http.post<any, { ok: boolean; commit: string }>(`/api/v1/projects/${projectId}/push`, {
      remote, username, token
    }),

  currentBranch: (projectId: number) =>
    http.get<any, { branch: string }>(`/api/v1/projects/${projectId}/branch`),

  // 环境变量凭据探测（只返回布尔值，不返回 token）
  credentialStatus: () =>
    http.get<any, CredentialStatus>('/api/v1/git/credentials'),

  // 环境变量中的 Git 账号信息（账号名 + 是否配置凭据）
  gitAccounts: () =>
    http.get<any, GitAccounts>('/api/v1/git/accounts'),

  // 已配置账号下的仓库列表（导入时选择）
  gitRepos: (params: { platform: string; page?: number; per_page?: number }) =>
    http.get<any, RemoteRepoList>('/api/v1/git/repos', { params, timeout: 30000 }),

  // 检测 Git Token 是否有效（username/token 留空时使用环境变量）
  testGitToken: (platform: string, username = '', token = '') =>
    http.post<any, TokenTestResult>(
      '/api/v1/git/token/test',
      { platform, username, token },
      { timeout: 20000 }
    ),

  // 应用仓库目录与远端绑定状态
  gitOverview: () =>
    http.get<any, { projects: ProjectGitInfo[] }>('/api/v1/git/overview'),

  // 为未绑定应用创建/绑定远端仓库并推送
  syncGit: (projectId: number, body: SyncGitBody) =>
    http.post<any, SyncGitResult>(`/api/v1/projects/${projectId}/sync-git`, body, { timeout: 120000 })
}

// ---------- 运行状态归一化 ----------

// 归一化应用 / 系统运行状态：兼容 { status: {...} } 包裹、字段别名（status/state、
// projects/project_count、checkedAt/checked_at、memory/memory_mb、goroutines/goroutine_count）
// 与缺省值，保证前端渲染时字段一定存在。
export function normalizeAppStatus(res: any): AppStatus | null {
  if (!res || typeof res !== 'object' || Array.isArray(res)) return null
  // 兼容 { status: { status: 'running', ... } } 的包裹形式
  const raw: any = res.status && typeof res.status === 'object' ? res.status : res
  if (!raw || typeof raw !== 'object') return null

  const services: SystemServices | undefined =
    raw.services && typeof raw.services === 'object' ? (raw.services as SystemServices) : undefined
  const projects =
    typeof raw.projects === 'number' ? raw.projects
      : typeof raw.project_count === 'number' ? raw.project_count
        : undefined
  const goroutines =
    typeof raw.goroutines === 'number' ? raw.goroutines
      : typeof raw.goroutine_count === 'number' ? raw.goroutine_count
        : undefined
  const checkedAt = raw.checkedAt ?? raw.checked_at ?? ''
  const memory =
    typeof raw.memory === 'string' ? raw.memory
      : typeof raw.memory_mb === 'number' ? `${raw.memory_mb} MB`
        : ''
  const state: AppStatusState =
    typeof raw.status === 'string' && raw.status ? raw.status
      : typeof raw.state === 'string' && raw.state ? raw.state
        : 'unknown'

  return {
    name: typeof raw.name === 'string' ? raw.name : '',
    status: state,
    state,
    running: typeof raw.running === 'boolean' ? raw.running : state === 'running',
    pid: typeof raw.pid === 'number' ? raw.pid : 0,
    uptime: typeof raw.uptime === 'string' ? raw.uptime : '',
    uptime_seconds: typeof raw.uptime_seconds === 'number' ? raw.uptime_seconds : undefined,
    port: typeof raw.port === 'number' ? raw.port : 0,
    url: typeof raw.url === 'string' ? raw.url : undefined,
    version: typeof raw.version === 'string' ? raw.version : '',
    go_version: typeof raw.go_version === 'string' ? raw.go_version : '',
    memory,
    memory_mb: typeof raw.memory_mb === 'number' ? raw.memory_mb : undefined,
    goroutines,
    projects,
    project_count: projects,
    services,
    started_at: typeof raw.started_at === 'string' ? raw.started_at : undefined,
    checkedAt,
    checked_at: checkedAt,
    message: typeof raw.message === 'string' ? raw.message : undefined
  }
}

// 拉取全部已注册应用的运行状态（多应用列表使用）
// 后端可能返回数组或 { apps: [] } / { status: [] }，这里统一归一化为数组。
export async function fetchAppStatus(): Promise<AppStatus[]> {
  const res: any = await api.appStatus()
  if (Array.isArray(res)) return res as AppStatus[]
  const list = res?.apps || res?.status || []
  return Array.isArray(list) ? (list as AppStatus[]) : []
}

// 按应用名取单个运行状态，未找到返回 null
export async function fetchAppStatusOf(name: string): Promise<AppStatus | null> {
  const list = await fetchAppStatus()
  return list.find(it => it && it.name === name) || null
}

// 拉取应用 / 系统整体运行状态（首页应用卡片状态标识使用，30s 轮询）
// 失败时抛出异常，由调用方决定是否保留上一次数据。
export async function getAppStatus(): Promise<AppStatus | null> {
  const res: any = await api.getAppStatus()
  return normalizeAppStatus(res)
}

// 兼容旧命名：等价于 getAppStatus()
export const fetchAppStatusInfo: () => Promise<AppStatus | null> = getAppStatus

// 拉取系统整体运行状态（保留旧签名，返回补齐必填字段的结构）
export async function fetchSystemStatus(): Promise<SystemStatus | null> {
  const res: any = await api.getSystemStatus()
  const base = normalizeAppStatus(res)
  if (!base) return null
  return {
    ...base,
    status: base.status || 'unknown',
    uptime: base.uptime || '',
    pid: base.pid || 0,
    port: base.port || 0,
    version: base.version || ''
  }
}

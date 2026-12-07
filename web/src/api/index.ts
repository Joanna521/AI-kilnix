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
export interface SystemConfig {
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

  saveSystemConfig: (body: { provider?: string; base_url?: string; model?: string; api_key?: string }) =>
    http.put<any, { config: SystemConfig }>('/api/v1/system/config', body),

  restartSystem: () =>
    http.post<any, { restarting: boolean }>('/api/v1/system/restart', {}),

  selfDevStart: (instruction: string, history: string[] = []) =>
    http.post<any, SelfDevStatus>('/api/v1/system/selfdev', { instruction, history }, { timeout: 60000 }),

  selfDevStatus: () =>
    http.get<any, SelfDevStatus>('/api/v1/system/selfdev', { timeout: 15000 }),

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

import axios from 'axios'

export const http = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '',
  timeout: 30000
})

http.interceptors.response.use(
  r => r.data,
  err => {
    const msg = err?.response?.data?.error || err.message
    console.error('[API]', msg)
    return Promise.reject(new Error(msg))
  }
)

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

// ---------- 项目 ----------
export const api = {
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
    http.get<any, CredentialStatus>('/api/v1/git/credentials')
}

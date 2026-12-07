import * as monaco from 'monaco-editor'
import editorWorker from 'monaco-editor/editor/editor.worker?worker'
import jsonWorker from 'monaco-editor/language/json/json.worker?worker'
import cssWorker from 'monaco-editor/language/css/css.worker?worker'
import htmlWorker from 'monaco-editor/language/html/html.worker?worker'
import tsWorker from 'monaco-editor/language/typescript/ts.worker?worker'
import { registerProviders, type DepFile } from './completions'

// 配置 Monaco 的 Web Worker，避免 Vite 打包后丢失语言服务。
;(self as any).MonacoEnvironment = {
  getWorker(_moduleId: string, label: string) {
    if (label === 'json') return new jsonWorker()
    if (label === 'css' || label === 'scss' || label === 'less') return new cssWorker()
    if (label === 'html' || label === 'handlebars' || label === 'razor') return new htmlWorker()
    if (label === 'typescript' || label === 'javascript') return new tsWorker()
    return new editorWorker()
  }
}

// 与项目深色主题保持一致
monaco.editor.defineTheme('kilnix-dark', {
  base: 'vs-dark',
  inherit: true,
  rules: [],
  colors: {
    'editor.background': '#020617',
    'editor.lineHighlightBackground': '#0f172a',
    'editorLineNumber.foreground': '#334155',
    'editorLineNumber.activeForeground': '#94a3b8',
    'editorGutter.background': '#020617',
    'editor.selectionBackground': '#33415580'
  }
})

// 根据文件扩展名推断 Monaco 语言
const LANG_MAP: Record<string, string> = {
  ts: 'typescript', tsx: 'typescript', mts: 'typescript',
  js: 'javascript', jsx: 'javascript', mjs: 'javascript', cjs: 'javascript',
  vue: 'html', html: 'html', htm: 'html',
  css: 'css', scss: 'scss', less: 'less',
  json: 'json', jsonc: 'json',
  go: 'go', java: 'java', kotlin: 'kotlin', kt: 'kotlin',
  py: 'python', rs: 'rust', rb: 'ruby', php: 'php',
  c: 'c', h: 'c', cpp: 'cpp', hpp: 'cpp', cs: 'csharp',
  md: 'markdown', markdown: 'markdown',
  yaml: 'yaml', yml: 'yaml', toml: 'ini', ini: 'ini',
  xml: 'xml', svg: 'xml',
  sql: 'sql', sh: 'shell', bash: 'shell', ps1: 'powershell',
  gradle: 'java', properties: 'ini'
}

export function languageOf(path: string): string {
  const ext = path.split('.').pop()?.toLowerCase() || ''
  return LANG_MAP[ext] || 'plaintext'
}

// ---------- 全局依赖文件缓存（语言服务会从这里拿包名） ----------
// Project.vue 在打开项目时把 go.mod / package.json / requirements.txt / pom.xml 内容塞进来
const depCache: DepFile = {}
export function updateDepFile(partial: Partial<DepFile>) {
  Object.assign(depCache, partial)
}
export function clearDepFile() {
  Object.assign(depCache, { goMod: undefined, packageJson: undefined, requirementsTxt: undefined, pomXml: undefined })
}

// ---------- 语言服务注册（只执行一次） ----------
let providersRegistered = false
export function ensureCompletionProviders() {
  if (providersRegistered) return
  providersRegistered = true
  registerProviders(() => depCache)
}

export default monaco

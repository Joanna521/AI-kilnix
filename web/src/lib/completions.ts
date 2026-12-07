/**
 * 轻量代码补全：零后端改动、零外部二进制依赖。
 * 基于 Monaco 的 CompletionItemProvider 注册一组补全源：
 *   1) 当前文件内的标识符（上下文相关）
 *   2) 已打开文件内声明的符号（跨文件）
 *   3) 项目依赖文件的包名（go.mod / package.json / requirements.txt / pom.xml）
 *   4) 语言关键字 + 常见内置 API（简表）
 * 后续接真 LSP（gopls / tsserver / pyright）时只需要把对应 provider 替换掉。
 */
import * as monaco from 'monaco-editor'

// ---------- 类型 ----------
export interface DepFile {
  goMod?: string
  packageJson?: string
  requirementsTxt?: string
  pomXml?: string
}

type Lang = 'go' | 'typescript' | 'javascript' | 'python' | 'java' | 'rust' | 'csharp' | string
type CI = monaco.languages.CompletionItem
type CISym = { label: string; kind: monaco.languages.CompletionItemKind; detail?: string }

// Monaco 注册函数签名
export function registerProviders(getDepFile: () => DepFile | undefined) {
  const register = (lang: Lang) => {
    monaco.languages.registerCompletionItemProvider(lang, completionFactory(lang, getDepFile))
    monaco.languages.registerHoverProvider(lang, hoverFactory(lang, getDepFile))
  }
  register('go')
  register('typescript')
  register('javascript')
  register('python')
  register('java')
  register('rust')
  register('csharp')
}

// ---------- CompletionItemProvider ----------
function completionFactory(lang: Lang, getDepFile: () => DepFile | undefined): monaco.languages.CompletionItemProvider {
  return {
    triggerCharacters: ['.', '/', ':', '>', '-', '('],
    provideCompletionItems(model, position) {
      const word = model.getWordUntilPosition(position)
      const range: monaco.IRange = {
        startLineNumber: position.lineNumber,
        endLineNumber: position.lineNumber,
        startColumn: word.startColumn,
        endColumn: position.column
      }

      const items: CI[] = []
      const seen = new Set<string>()
      const pushItem = (it: CISym) => {
        if (!it.label || seen.has(it.label)) return
        seen.add(it.label)
        items.push({ label: it.label, range, kind: it.kind, detail: it.detail, insertText: it.label })
      }

      // 1) 当前文件内标识符
      for (const sym of collectFileSymbols(model.getValue(), lang)) pushItem(sym)
      // 2) 已打开的其他 Monaco model 里的符号
      for (const other of monaco.editor.getModels()) {
        if (other === model) continue
        if (other.getLanguageId() !== lang) continue
        for (const sym of collectFileSymbols(other.getValue(), lang)) pushItem(sym)
      }
      // 3) 语言关键字
      for (const kw of KEYWORDS[lang] || []) pushItem({ label: kw, kind: monaco.languages.CompletionItemKind.Keyword, detail: 'keyword' })
      // 4) 依赖文件推导的包名 / 模块名
      const deps = getDepFile()
      for (const d of collectDepSymbols(lang, deps)) pushItem(d)
      // 5) 内置 API 补全（轻量简表）
      for (const b of BUILTINS[lang] || []) pushItem(b)

      return { suggestions: items }
    }
  }
}

// ---------- HoverProvider ----------
function hoverFactory(lang: Lang, getDepFile: () => DepFile | undefined): monaco.languages.HoverProvider {
  return {
    provideHover(model, position) {
      const word = model.getWordAtPosition(position)
      if (!word) return null
      const found = findDocForSymbol(model.getValue(), word.word, lang)
      if (found) return { contents: [{ value: found }] }
      const depDocs = DEP_DOCS[lang]?.[word.word]
      if (depDocs) return { contents: [{ value: depDocs }] }
      return null
    }
  }
}

// ---------- 符号抽取 ----------
function collectFileSymbols(source: string, lang: Lang): CISym[] {
  const out: CISym[] = []
  const push = (label: string, kind: monaco.languages.CompletionItemKind, detail?: string) => {
    out.push({ label, kind, detail })
  }

  switch (lang) {
    case 'go': {
      const funcRe = /func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)/g
      let m: RegExpExecArray | null
      while ((m = funcRe.exec(source))) {
        push(m[1], monaco.languages.CompletionItemKind.Function, 'func')
      }
      const varRe = /^\s*(?:var|const)\s+([A-Za-z_][A-Za-z0-9_]*)/gm
      while ((m = varRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Variable, 'var/const')
      const typeRe = /type\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:struct|interface|=)/g
      while ((m = typeRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Class, 'type')
      break
    }
    case 'typescript':
    case 'javascript': {
      const fnRe = /(?:function\s+([A-Za-z_$][A-Za-z0-9_$]*)|\b([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:async\s*)?\()/g
      let m: RegExpExecArray | null
      while ((m = fnRe.exec(source))) {
        const name = m[1] || m[2]
        if (name) push(name, monaco.languages.CompletionItemKind.Function, 'function')
      }
      const classRe = /class\s+([A-Za-z_$][A-Za-z0-9_$]*)/g
      while ((m = classRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Class, 'class')
      const constRe = /^\s*(?:const|let)\s+([A-Za-z_$][A-Za-z0-9_$]*)/gm
      while ((m = constRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Variable, 'const/let')
      break
    }
    case 'python': {
      const defRe = /^\s*def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(/gm
      let m: RegExpExecArray | null
      while ((m = defRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Function, 'def')
      const classRe = /^\s*class\s+([A-Za-z_][A-Za-z0-9_]*)/gm
      while ((m = classRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Class, 'class')
      const assignRe = /^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=/gm
      while ((m = assignRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Variable)
      break
    }
    case 'java': {
      const methodRe = /(?:public|private|protected|static|\s)+([A-Za-z_][A-Za-z0-9_<>]*)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(/g
      let m: RegExpExecArray | null
      while ((m = methodRe.exec(source))) push(m[2], monaco.languages.CompletionItemKind.Function, 'method')
      const classRe = /class\s+([A-Za-z_][A-Za-z0-9_]*)/g
      while ((m = classRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Class, 'class')
      break
    }
    case 'rust': {
      const fnRe = /fn\s+([A-Za-z_][A-Za-z0-9_]*)/g
      let m: RegExpExecArray | null
      while ((m = fnRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Function, 'fn')
      const structRe = /struct\s+([A-Za-z_][A-Za-z0-9_]*)/g
      while ((m = structRe.exec(source))) push(m[1], monaco.languages.CompletionItemKind.Class, 'struct')
      break
    }
    default: {
      const identRe = /\b([A-Za-z_][A-Za-z0-9_]{2,})\b/g
      let m: RegExpExecArray | null
      while ((m = identRe.exec(source))) {
        const name = m[1]
        if (!COMMON_NOISE.has(name.toLowerCase())) push(name, monaco.languages.CompletionItemKind.Text)
      }
    }
  }
  return out
}

const COMMON_NOISE = new Set(['the', 'and', 'for', 'this', 'that', 'with', 'from', 'import', 'export', 'return', 'if', 'else', 'const', 'let', 'var', 'function', 'class', 'def', 'func', 'package', 'namespace', 'using', 'public', 'private', 'static'])

// ---------- 依赖文件解析 ----------
function collectDepSymbols(lang: Lang, deps?: DepFile): CISym[] {
  const out: CISym[] = []

  if (lang === 'go' && deps?.goMod) {
    const modNames = new Set<string>()
    const modRe = new RegExp('^module\\s+(\\S+)', 'm')
    const m = deps.goMod.match(modRe)
    if (m) modNames.add(m[1].split('/').pop()!)
    const reqRe = /^\s*([A-Za-z0-9_./-]+)\s+v/gm
    let mm: RegExpExecArray | null
    while ((mm = reqRe.exec(deps.goMod))) {
      const pkg = mm[1]
      modNames.add(pkg.split('/').pop()!)
    }
    for (const n of modNames) out.push({ label: n, kind: monaco.languages.CompletionItemKind.Module, detail: 'go dep' })
  }

  if ((lang === 'typescript' || lang === 'javascript') && deps?.packageJson) {
    try {
      const p = JSON.parse(deps.packageJson)
      const names = new Set<string>()
      for (const key of ['dependencies', 'devDependencies', 'peerDependencies']) {
        const obj = p[key]
        if (!obj) continue
        for (const name of Object.keys(obj)) {
          names.add(name.startsWith('@') ? name.split('/')[1] : name)
        }
      }
      for (const n of names) out.push({ label: n, kind: monaco.languages.CompletionItemKind.Module, detail: 'npm dep' })
    } catch {}
  }

  if (lang === 'python' && deps?.requirementsTxt) {
    const lines = deps.requirementsTxt.split(/\r?\n/)
    for (const line of lines) {
      const clean = line.trim().replace(/==.*$/, '').replace(/-r\s+\S+/, '').replace(/#.*$/, '')
      if (/^[A-Za-z_][A-Za-z0-9_.-]*$/.test(clean)) {
        out.push({ label: clean, kind: monaco.languages.CompletionItemKind.Module, detail: 'pip dep' })
      }
    }
  }

  if (lang === 'java' && deps?.pomXml) {
    const depRe = /<artifactId>([^<]+)<\/artifactId>/g
    let mm: RegExpExecArray | null
    while ((mm = depRe.exec(deps.pomXml))) {
      const name = mm[1]
      if (!['project', 'modelVersion'].includes(name)) {
        out.push({ label: name, kind: monaco.languages.CompletionItemKind.Module, detail: 'maven dep' })
      }
    }
  }

  return out
}

// ---------- 当前文件内 Doc 查找 ----------
function findDocForSymbol(source: string, name: string, lang: Lang): string | null {
  const lines = source.split(/\r?\n/)
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (!line.includes(name)) continue
    const docLines: string[] = []
    const start = Math.max(0, i - 3)
    for (let j = start; j < i; j++) {
      const t = lines[j].trim()
      const doc = stripComment(t, lang)
      if (doc) docLines.push(doc)
      else if (t !== '') break
    }
    if (docLines.length > 0) return '**' + name + '**\n\n' + docLines.join('  \n')
  }
  return null
}

function stripComment(line: string, lang: Lang): string {
  if (lang === 'python') {
    const m = line.match(/^\s*#\s?(.*)$/)
    return m ? m[1] : ''
  }
  const m = line.match(/^\s*\/\/\/?\s?(.*)$/)
  return m ? m[1] : ''
}

// ---------- 关键字 / 内置（简表） ----------
export const KEYWORDS: Record<string, string[]> = {
  go: ['package', 'import', 'func', 'return', 'var', 'const', 'type', 'struct', 'interface', 'if', 'else', 'for', 'range', 'switch', 'case', 'default', 'break', 'continue', 'defer', 'go', 'chan', 'select', 'map', 'nil', 'true', 'false'],
  typescript: ['import', 'export', 'from', 'default', 'function', 'const', 'let', 'var', 'if', 'else', 'for', 'while', 'return', 'class', 'interface', 'type', 'extends', 'implements', 'new', 'async', 'await', 'try', 'catch', 'throw', 'null', 'undefined', 'true', 'false', 'public', 'private', 'protected', 'readonly', 'enum', 'as', 'keyof', 'in'],
  javascript: ['import', 'export', 'from', 'default', 'function', 'const', 'let', 'var', 'if', 'else', 'for', 'while', 'return', 'class', 'new', 'async', 'await', 'try', 'catch', 'throw', 'null', 'undefined', 'true', 'false'],
  python: ['def', 'class', 'import', 'from', 'as', 'return', 'if', 'elif', 'else', 'for', 'while', 'break', 'continue', 'pass', 'try', 'except', 'finally', 'raise', 'with', 'yield', 'lambda', 'global', 'nonlocal', 'True', 'False', 'None', 'and', 'or', 'not', 'in', 'is'],
  java: ['import', 'package', 'class', 'interface', 'extends', 'implements', 'public', 'private', 'protected', 'static', 'final', 'void', 'return', 'if', 'else', 'for', 'while', 'do', 'switch', 'case', 'break', 'continue', 'new', 'try', 'catch', 'finally', 'throw', 'null', 'true', 'false'],
  rust: ['fn', 'let', 'mut', 'const', 'static', 'struct', 'enum', 'trait', 'impl', 'for', 'if', 'else', 'match', 'return', 'loop', 'while', 'break', 'continue', 'use', 'mod', 'pub', 'crate', 'self', 'super', 'true', 'false', 'None', 'Some', 'Ok', 'Err'],
  csharp: ['using', 'namespace', 'class', 'interface', 'enum', 'struct', 'public', 'private', 'protected', 'internal', 'static', 'void', 'return', 'if', 'else', 'for', 'foreach', 'while', 'new', 'async', 'await', 'try', 'catch', 'finally', 'throw', 'var', 'null', 'true', 'false', 'get', 'set', 'readonly']
}

export const BUILTINS: Record<string, CISym[]> = {
  go: [
    { label: 'fmt.Println', kind: monaco.languages.CompletionItemKind.Function, detail: 'fmt.Println(...any)' },
    { label: 'fmt.Printf', kind: monaco.languages.CompletionItemKind.Function, detail: 'fmt.Printf(format, ...any)' },
    { label: 'os.Getenv', kind: monaco.languages.CompletionItemKind.Function, detail: 'os.Getenv(key string) string' },
    { label: 'os.Stat', kind: monaco.languages.CompletionItemKind.Function, detail: 'os.Stat(name string) (FileInfo, error)' },
    { label: 'errors.New', kind: monaco.languages.CompletionItemKind.Function, detail: 'errors.New(text string) error' },
    { label: 'context.Background', kind: monaco.languages.CompletionItemKind.Function, detail: 'context.Background() Context' },
    { label: 'gin.Default', kind: monaco.languages.CompletionItemKind.Function, detail: 'gin.Default() *Engine' },
    { label: 'json.Marshal', kind: monaco.languages.CompletionItemKind.Function, detail: 'json.Marshal(v any) ([]byte, error)' },
    { label: 'json.Unmarshal', kind: monaco.languages.CompletionItemKind.Function, detail: 'json.Unmarshal(data, v) error' }
  ],
  typescript: [
    { label: 'console.log', kind: monaco.languages.CompletionItemKind.Function, detail: 'console.log(...args)' },
    { label: 'console.error', kind: monaco.languages.CompletionItemKind.Function, detail: 'console.error(...args)' },
    { label: 'JSON.stringify', kind: monaco.languages.CompletionItemKind.Function, detail: 'JSON.stringify(value)' },
    { label: 'JSON.parse', kind: monaco.languages.CompletionItemKind.Function, detail: 'JSON.parse(text)' },
    { label: 'fetch', kind: monaco.languages.CompletionItemKind.Function, detail: 'fetch(input, init?)' },
    { label: 'Promise.all', kind: monaco.languages.CompletionItemKind.Function, detail: 'Promise.all(iterable)' },
    { label: 'useState', kind: monaco.languages.CompletionItemKind.Function, detail: 'useState<T>(initial)' },
    { label: 'useEffect', kind: monaco.languages.CompletionItemKind.Function, detail: 'useEffect(fn, deps?)' },
    { label: 'axios.get', kind: monaco.languages.CompletionItemKind.Function, detail: 'axios.get(url, config?)' }
  ],
  python: [
    { label: 'print', kind: monaco.languages.CompletionItemKind.Function, detail: 'print(*objects, sep, end)' },
    { label: 'len', kind: monaco.languages.CompletionItemKind.Function, detail: 'len(obj)' },
    { label: 'str', kind: monaco.languages.CompletionItemKind.Function, detail: 'str(obj)' },
    { label: 'int', kind: monaco.languages.CompletionItemKind.Function, detail: 'int(x)' },
    { label: 'list', kind: monaco.languages.CompletionItemKind.Function, detail: 'list(iterable)' },
    { label: 'dict', kind: monaco.languages.CompletionItemKind.Function, detail: 'dict(mapping)' },
    { label: 'open', kind: monaco.languages.CompletionItemKind.Function, detail: 'open(file, mode, encoding)' },
    { label: 'import os', kind: monaco.languages.CompletionItemKind.Module, detail: 'import os' },
    { label: 'import sys', kind: monaco.languages.CompletionItemKind.Module, detail: 'import sys' }
  ]
}

const DEP_DOCS: Record<string, Record<string, string>> = {
  go: { gin: 'github.com/gin-gonic/gin — HTTP Web 框架', sqlite3: 'modernc.org/sqlite — 纯 Go SQLite 驱动（CGO_ENABLED=0）', viper: 'github.com/spf13/viper — 配置管理', zap: 'go.uber.org/zap — 结构化日志' },
  typescript: { axios: 'Promise 基于的 HTTP 客户端', vue: '渐进式前端框架', 'element-plus': 'Vue 3 组件库', monaco: 'VS Code 同系编辑器内核' },
  javascript: { axios: 'Promise 基于的 HTTP 客户端', vue: '渐进式前端框架', 'element-plus': 'Vue 3 组件库' }
}

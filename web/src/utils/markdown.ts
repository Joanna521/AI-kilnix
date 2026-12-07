/**
 * 轻量 Markdown 渲染器（无第三方依赖）。
 *
 * 仅用于文件编辑区中对 .md 文件的预览展示：
 * 先把原文中的 HTML 全部转义，再按 Markdown 语法生成受控的 HTML，
 * 因此可以安全地交给 v-html 渲染。
 */

function escapeHtml(input: string): string {
  return (input || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

/** 过滤 javascript: 等危险链接协议 */
function sanitizeUrl(raw: string): string {
  const url = (raw || '').trim()
  if (/^(javascript|vbscript|data)\s*:/i.test(url)) return '#'
  return url
}

function renderInline(text: string): string {
  let out = escapeHtml(text)

  // 行内代码先占位，避免其中的符号被后续规则改写
  const codes: string[] = []
  out = out.replace(/`([^`]+)`/g, (_m, code: string) => {
    codes.push(code)
    return `\u0000C${codes.length - 1}\u0000`
  })

  // 图片
  out = out.replace(
    /!\[([^\]]*)\]\(([^)\s]+)\)/g,
    (_m, alt: string, url: string) =>
      `<img src="${sanitizeUrl(url)}" alt="${alt}" loading="lazy" />`
  )

  // 链接
  out = out.replace(
    /\[([^\]]+)\]\(([^)\s]+)\)/g,
    (_m, label: string, url: string) =>
      `<a href="${sanitizeUrl(url)}" target="_blank" rel="noopener noreferrer">${label}</a>`
  )

  // 强调
  out = out.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  out = out.replace(/__([^_]+)__/g, '<strong>$1</strong>')
  out = out.replace(/~~([^~]+)~~/g, '<del>$1</del>')
  out = out.replace(/(^|[^*])\*([^*\n]+)\*/g, '$1<em>$2</em>')
  out = out.replace(/(^|[^_\w])_([^_\n]+)_/g, '$1<em>$2</em>')

  // 还原行内代码
  out = out.replace(/\u0000C(\d+)\u0000/g, (_m, idx: string) => {
    return `<code>${escapeHtml(codes[Number(idx)] || '')}</code>`
  })

  return out
}

function splitTableRow(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((cell) => cell.trim())
}

function isTableSeparator(line: string): boolean {
  const trimmed = (line || '').trim()
  if (!trimmed.includes('|')) return false
  const cells = splitTableRow(trimmed)
  return cells.length > 0 && cells.every((cell) => /^:?-{2,}:?$/.test(cell))
}

function isBlockStart(lines: string[], index: number): boolean {
  const line = lines[index] || ''
  const trimmed = line.trim()
  if (!trimmed) return true
  if (/^```/.test(trimmed)) return true
  if (/^#{1,6}\s+/.test(trimmed)) return true
  if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) return true
  if (/^>\s?/.test(trimmed)) return true
  if (/^\s*[-*+]\s+/.test(line) || /^\s*\d+[.)]\s+/.test(line)) return true
  if (trimmed.includes('|') && index + 1 < lines.length && isTableSeparator(lines[index + 1])) {
    return true
  }
  return false
}

/** 把 Markdown 原文渲染为 HTML 字符串 */
export function renderMarkdown(source: string): string {
  const lines = (source || '').replace(/\r\n?/g, '\n').split('\n')
  const out: string[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.trim()

    if (trimmed === '') {
      i += 1
      continue
    }

    // 围栏代码块
    const fence = trimmed.match(/^```([\w+-]*)\s*$/)
    if (fence) {
      const lang = fence[1]
      i += 1
      const buffer: string[] = []
      while (i < lines.length && !/^```/.test(lines[i].trim())) {
        buffer.push(lines[i])
        i += 1
      }
      if (i < lines.length) i += 1 // 跳过结束围栏
      const cls = lang ? ` class="language-${escapeHtml(lang)}"` : ''
      out.push(`<pre class="md-pre"><code${cls}>${escapeHtml(buffer.join('\n'))}</code></pre>`)
      continue
    }

    // 标题
    const heading = trimmed.match(/^(#{1,6})\s+(.*)$/)
    if (heading) {
      const level = heading[1].length
      out.push(`<h${level}>${renderInline(heading[2])}</h${level}>`)
      i += 1
      continue
    }

    // 分割线
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      out.push('<hr />')
      i += 1
      continue
    }

    // 表格
    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const header = splitTableRow(trimmed)
      i += 2
      const rows: string[][] = []
      while (i < lines.length && lines[i].trim().includes('|')) {
        rows.push(splitTableRow(lines[i]))
        i += 1
      }
      const thead = header.map((cell) => `<th>${renderInline(cell)}</th>`).join('')
      const tbody = rows
        .map((row) => {
          const cells = header.map((_h, idx) => `<td>${renderInline(row[idx] || '')}</td>`).join('')
          return `<tr>${cells}</tr>`
        })
        .join('')
      out.push(`<table><thead><tr>${thead}</tr></thead><tbody>${tbody}</tbody></table>`)
      continue
    }

    // 引用
    if (/^>\s?/.test(trimmed)) {
      const buffer: string[] = []
      while (i < lines.length && /^>\s?/.test(lines[i].trim())) {
        buffer.push(lines[i].trim().replace(/^>\s?/, ''))
        i += 1
      }
      out.push(`<blockquote>${renderInline(buffer.join(' '))}</blockquote>`)
      continue
    }

    // 列表
    const unordered = /^\s*[-*+]\s+(.*)$/
    const ordered = /^\s*\d+[.)]\s+(.*)$/
    if (unordered.test(line) || ordered.test(line)) {
      const isOrdered = ordered.test(line)
      const pattern = isOrdered ? ordered : unordered
      const items: string[] = []
      while (i < lines.length) {
        const match = lines[i].match(pattern)
        if (!match) break
        items.push(match[1])
        i += 1
      }
      const tag = isOrdered ? 'ol' : 'ul'
      const lis = items.map((item) => `<li>${renderInline(item)}</li>`).join('')
      out.push(`<${tag}>${lis}</${tag}>`)
      continue
    }

    // 段落
    const paragraph: string[] = []
    while (i < lines.length) {
      if (isBlockStart(lines, i)) break
      paragraph.push(lines[i].trim())
      i += 1
    }
    if (paragraph.length > 0) {
      out.push(`<p>${renderInline(paragraph.join(' '))}</p>`)
    } else {
      // 兜底：避免死循环
      i += 1
    }
  }

  return out.join('\n')
}

export default renderMarkdown

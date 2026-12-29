/* eslint-disable @typescript-eslint/no-explicit-any */
/**
 * Markdown 渲染：marked + highlight.js（代码块带复制/下载按钮）
 */
import 'highlight.js/styles/github.css'
import hljs from 'highlight.js'
import { Marked, type Renderer } from 'marked'

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

const EXT_MAP: Record<string, string> = {
  bash: 'sh', c: 'c', cpp: 'cpp', css: 'css', diff: 'diff', go: 'go',
  html: 'html', java: 'java', javascript: 'js', json: 'json', jsx: 'jsx',
  markdown: 'md', php: 'php', python: 'py', rust: 'rs', shell: 'sh',
  sql: 'sql', tsx: 'tsx', typescript: 'ts', vue: 'vue', xml: 'xml', yaml: 'yml',
  csv: 'csv',
}

export function extFromLang(lang: string): string {
  return EXT_MAP[(lang || '').toLowerCase()] ?? 'txt'
}

const marked = new Marked({
  gfm: true,
  breaks: true,
} as any)

const renderer: Partial<Renderer> = {
  code(...args: any[]) {
    const token: any = typeof args[0] === 'object' && args[0] !== null ? args[0] : { text: args[0], lang: args[1] }
    const text: string = token.text ?? ''
    const language = String(token.lang || '').split(/\s+/)[0]
    let highlighted: string
    try {
      highlighted =
        language && hljs.getLanguage(language)
          ? hljs.highlight(text, { language }).value
          : hljs.highlightAuto(text).value
    } catch {
      highlighted = escapeHtml(text)
    }
    const encoded = encodeURIComponent(text)
    const label = language || 'code'
    return (
      `<div class="lk-code-block">` +
      `<div class="lk-code-head"><span class="lk-code-lang">${escapeHtml(label)}</span>` +
      `<button type="button" class="lk-code-dl" data-code="${encoded}" data-lang="${escapeHtml(label)}">下载文件</button></div>` +
      `<pre><code class="hljs">${highlighted}</code></pre></div>`
    )
  },
  link(href: any, title: any, text: any) {
    const url = String(href || '')
    const safe = /^(https?:|mailto:|#|\/)/i.test(url) ? url : '#'
    return `<a href="${escapeHtml(safe)}" target="_blank" rel="noopener noreferrer"${title ? ` title="${escapeHtml(String(title))}"` : ''}>${text ?? ''}</a>`
  },
}

marked.use({ renderer: renderer as any })

function sanitizeHtml(html: string): string {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<iframe[\s\S]*?<\/iframe>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/\son[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)/gi, '')
    .replace(/javascript:/gi, '')
}

export function renderMarkdown(text: null | string): string {
  if (!text) return ''
  try {
    return sanitizeHtml(marked.parse(text) as string)
  } catch {
    return escapeHtml(text)
  }
}

export function downloadCode(target: HTMLElement): void {
  const encoded = target.dataset.code
  if (!encoded) return
  const code = decodeURIComponent(encoded)
  const lang = target.dataset.lang || 'txt'
  const blob = new Blob([code], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `ai-code-${Date.now()}.${extFromLang(lang)}`
  a.click()
  URL.revokeObjectURL(url)
}

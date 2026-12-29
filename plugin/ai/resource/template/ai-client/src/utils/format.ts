import { locale, t } from '../composables/use-i18n'

function toMillis(value?: null | number | string): number {
  if (value === undefined || value === null || value === '') return NaN
  let ms = Number(value)
  if (!Number.isFinite(ms)) {
    const parsed = Date.parse(String(value))
    if (!Number.isFinite(parsed)) return NaN
    ms = parsed
  }
  if (ms < 1e12) ms *= 1000
  return ms
}

export function formatTime(value?: null | number | string): string {
  const ms = toMillis(value)
  if (!Number.isFinite(ms)) return value === undefined || value === null || value === '' ? '-' : String(value)
  const d = new Date(ms)
  if (Number.isNaN(d.getTime())) return String(value)
  const now = new Date()
  const sameDay = now.getFullYear() === d.getFullYear() && now.getMonth() === d.getMonth() && now.getDate() === d.getDate()
  return new Intl.DateTimeFormat(locale.value, {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
    ...(sameDay ? {} : { year: 'numeric', month: '2-digit', day: '2-digit' }),
  }).format(d)
}

export function formatDateTime(value?: null | number | string): string {
  const ms = toMillis(value)
  if (!Number.isFinite(ms)) return value === undefined || value === null || value === '' ? '-' : String(value)
  const d = new Date(ms)
  if (Number.isNaN(d.getTime())) return String(value)
  return new Intl.DateTimeFormat(locale.value, {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
  }).format(d)
}

export function formatRelativeTime(ts?: number | null | string): string {
  const ms = toMillis(ts)
  if (!Number.isFinite(ms)) return ''
  const rtf = new Intl.RelativeTimeFormat(locale.value, { numeric: 'auto' })
  const seconds = Math.floor((Date.now() - ms) / 1000)
  if (seconds < 60) return t('common.just_now')
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return rtf.format(-minutes, 'minute')
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return rtf.format(-hours, 'hour')
  const days = Math.floor(hours / 24)
  if (days < 30) return rtf.format(-days, 'day')
  return new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: 'short', day: 'numeric' }).format(new Date(ms))
}

export function formatSize(bytes?: number): string {
  const size = Number(bytes || 0)
  if (size <= 0) return '0 B'
  const nf = new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 })
  if (size < 1024) return `${nf.format(size)} B`
  if (size < 1024 * 1024) return `${nf.format(size / 1024)} KB`
  return `${nf.format(size / 1024 / 1024)} MB`
}

export function extensionOf(name: string): string {
  const idx = String(name || '').lastIndexOf('.')
  return idx >= 0 ? String(name).slice(idx + 1).toLowerCase() : ''
}

export function isImageFile(file: { ext?: string; mime?: string; name?: string }): boolean {
  const ext = (file.ext || extensionOf(file.name || '')).toLowerCase()
  if (['png', 'jpg', 'jpeg', 'webp', 'gif', 'bmp', 'svg'].includes(ext)) return true
  return String(file.mime || '').startsWith('image/')
}

export function extLabel(ext?: string): string {
  const e = String(ext || '').toLowerCase()
  const map: Record<string, string> = {
    md: 'Markdown',
    html: 'HTML',
    htm: 'HTML',
    docx: 'Word',
    doc: 'Word',
    xlsx: 'Excel',
    xls: 'Excel',
    csv: 'CSV',
    tsv: 'TSV',
    json: 'JSON',
    txt: t('common.ext_text'),
    pdf: 'PDF',
    png: t('common.ext_image'),
    jpg: t('common.ext_image'),
    jpeg: t('common.ext_image'),
    gif: t('common.ext_image'),
    webp: t('common.ext_image'),
    pptx: 'PPT',
  }
  return map[e] || (e ? e.toUpperCase() : t('common.ext_file'))
}

export function parseStatusText(status?: string): string {
  switch (status) {
    case 'ready': return t('file.parse_ready')
    case 'pending': return t('file.parse_pending')
    case 'failed': return t('file.parse_failed')
    case 'unsupported': return t('file.parse_unsupported')
    default: return status || '-'
  }
}

export function taskStatusText(status?: string): string {
  switch (status) {
    case 'queued': return t('task.queued')
    case 'planning': return t('task.planning')
    case 'running': return t('task.running')
    case 'waiting_confirm': return t('task.waiting_confirm')
    case 'succeeded': return t('task.success')
    case 'failed': return t('task.failed')
    case 'cancelled': return t('task.cancelled')
    case 'pending': return t('task.pending')
    case 'waiting': return t('task.waiting')
    case 'skipped': return t('task.skipped')
    default: return status || '-'
  }
}

export function taskStatusType(status?: string): 'danger' | 'info' | 'primary' | 'success' | 'warning' {
  switch (status) {
    case 'succeeded': return 'success'
    case 'failed': return 'danger'
    case 'running':
    case 'planning': return 'primary'
    case 'queued': return 'info'
    case 'waiting':
    case 'waiting_confirm': return 'warning'
    default: return 'info'
  }
}

export function escapeHtml(text: string): string {
  return String(text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

export function csvEscape(value: string): string {
  const text = String(value ?? '')
  return /[",\r\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text
}

export function tableToCsv(headers: string[], rows: string[][]): string {
  const lines = [headers.map(csvEscape).join(',')]
  for (const row of rows) {
    lines.push(row.map(csvEscape).join(','))
  }
  return lines.join('\n')
}

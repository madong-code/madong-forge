/* eslint-disable @typescript-eslint/no-explicit-any */
export interface AiDesktopBridge {
  isDesktop?: boolean
  version?: string
  platform?: string
  notify?: (opts: { title: string; body: string; route?: string }) => void
  setBadge?: (count: number) => void
  openExternal?: (url: string) => void
  onNavigate?: (cb: (route: string) => void) => () => void
  getConfig?: () => Promise<{ serverUrl?: string; version?: string }>
  toggleFloat?: () => void
  retry?: () => void
  setServerUrl?: (url: string) => Promise<boolean>
}

export function getDesktop(): AiDesktopBridge | null {
  if (typeof window === 'undefined') return null
  try {
    return (window as any).aiDesktop || null
  } catch {
    return null
  }
}

export function desktopNotify(opts: { title: string; body: string; route?: string }): void {
  const desktop = getDesktop()
  if (desktop?.notify) {
    try {
      desktop.notify(opts)
      return
    } catch {
      // fall through to browser notification
    }
  }
  if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
    try {
      new Notification(opts.title, { body: opts.body })
    } catch {
      // ignore
    }
  }
}

export function openExternalUrl(url: string): void {
  if (!url) return
  const desktop = getDesktop()
  if (desktop?.openExternal) {
    try {
      desktop.openExternal(url)
      return
    } catch {
      // fall through
    }
  }
  if (typeof window !== 'undefined') {
    window.open(url, '_blank', 'noopener,noreferrer')
  }
}

export function compareVersion(a: string, b: string): number {
  const pa = String(a || '0').split('.').map((n) => parseInt(n, 10) || 0)
  const pb = String(b || '0').split('.').map((n) => parseInt(n, 10) || 0)
  const len = Math.max(pa.length, pb.length)
  for (let i = 0; i < len; i++) {
    const diff = (pa[i] || 0) - (pb[i] || 0)
    if (diff !== 0) return diff > 0 ? 1 : -1
  }
  return 0
}

export function resolveDownloadUrl(
  downloads: Record<string, any> | Array<Record<string, any>> | undefined,
  platform?: string,
): string {
  if (!downloads) return ''
  const key = platform || (typeof navigator !== 'undefined' && /Win/i.test(navigator.platform) ? 'windows' : /Mac/i.test(navigator.platform) ? 'macos' : 'linux')
  if (Array.isArray(downloads)) {
    const hit = downloads.find((item) => String(item.platform || item.name || '').toLowerCase() === key)
    return String(hit?.url || hit?.link || '')
  }
  return String((downloads as Record<string, string>)[key] || (downloads as Record<string, string>).windows || '')
}

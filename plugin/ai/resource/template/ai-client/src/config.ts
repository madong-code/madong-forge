/* eslint-disable @typescript-eslint/no-explicit-any */
import { ref } from 'vue'

export const TOKEN_KEY = 'ai-client-token'
export const REFRESH_TOKEN_KEY = 'ai-client-refresh-token'
export const USER_KEY = 'ai-client-user'
export const SERVER_URL_KEY = 'ai-client-server-url'
export const VISITOR_KEY = 'ai-client-visitor-id'
export const AUTH_EXPIRED_EVENT = 'ai:auth-expired'
export const AUTH_TOKEN_REFRESHED_EVENT = 'ai:auth-token-refreshed'

export interface AiDesktopBridge {
  isDesktop?: boolean
  version?: string
  platform?: string
  serverUrl?: string
  notify?: (opts: { title: string; body: string; route?: string }) => void
  setBadge?: (count: number) => void
  openExternal?: (url: string) => void
  onNavigate?: (cb: (route: string) => void) => () => void
  getConfig?: () => Promise<{ serverUrl?: string; version?: string; platform?: string }>
  toggleFloat?: () => void
  retry?: () => void
  setServerUrl?: (url: string) => Promise<boolean>
}

declare global {
  interface Window {
    aiDesktop?: AiDesktopBridge
  }
}

function normalizeServerUrl(raw: string): string {
  return String(raw || '').trim().replace(/\/+$/, '')
}

let runtimeServerUrl = ''
let initialized = false

function readLocalStorage(key: string): string {
  try {
    return typeof localStorage !== 'undefined' ? localStorage.getItem(key) || '' : ''
  } catch {
    return ''
  }
}

function writeLocalStorage(key: string, value: string | null): void {
  try {
    if (typeof localStorage === 'undefined') return
    if (value === null || value === '') localStorage.removeItem(key)
    else localStorage.setItem(key, value)
  } catch {
    // ignore
  }
}

export async function initClientConfig(): Promise<void> {
  if (initialized) return
  initialized = true
  const desktop = typeof window !== 'undefined' ? window.aiDesktop : undefined
  if (desktop?.serverUrl) {
    runtimeServerUrl = normalizeServerUrl(desktop.serverUrl)
    return
  }
  if (desktop?.getConfig) {
    try {
      const cfg = await desktop.getConfig()
      if (cfg?.serverUrl) {
        runtimeServerUrl = normalizeServerUrl(cfg.serverUrl)
        return
      }
    } catch {
      // ignore
    }
  }
}

export function getServerUrl(): string {
  if (runtimeServerUrl) return runtimeServerUrl
  const stored = normalizeServerUrl(readLocalStorage(SERVER_URL_KEY))
  if (stored) return stored
  const envBase = normalizeServerUrl(String((import.meta as any).env?.VITE_API_BASE || ''))
  if (envBase) return envBase.replace(/\/api$/, '')
  return 'http://127.0.0.1:8500'
}

export function setServerUrl(url: string): string {
  const normalized = normalizeServerUrl(url)
  runtimeServerUrl = normalized
  writeLocalStorage(SERVER_URL_KEY, normalized)
  return normalized
}

export async function applyServerUrl(url: string): Promise<boolean> {
  const normalized = normalizeServerUrl(url)
  if (!/^https?:\/\//i.test(normalized)) return false
  const desktop = typeof window !== 'undefined' ? window.aiDesktop : undefined
  if (desktop?.setServerUrl) {
    try {
      const ok = await desktop.setServerUrl(normalized)
      if (ok) {
        setServerUrl(normalized)
        return true
      }
    } catch {
      // fall through to local override
    }
  }
  setServerUrl(normalized)
  return true
}

export function getApiBase(): string {
  return `${getServerUrl().replace(/\/+$/, '')}/api`
}

export function getToken(): string {
  return readLocalStorage(TOKEN_KEY)
}

export function getVisitorId(): string {
  let visitorId = readLocalStorage(VISITOR_KEY)
  if (!/^[A-Za-z0-9_-]{8,64}$/.test(visitorId)) {
    const raw = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `v${Date.now()}${Math.random().toString(36).slice(2, 12)}`
    visitorId = raw.replace(/[^A-Za-z0-9_-]/g, '').slice(0, 64)
    writeLocalStorage(VISITOR_KEY, visitorId)
  }
  return visitorId
}

export function getRefreshToken(): string {
  return readLocalStorage(REFRESH_TOKEN_KEY)
}

let authExpiredDispatching = false

export function saveAuthToken(token: string, refreshToken = ''): void {
  authExpiredDispatching = false
  writeLocalStorage(TOKEN_KEY, token)
  writeLocalStorage(REFRESH_TOKEN_KEY, refreshToken)
}

export function clearAuthStorage(): void {
  writeLocalStorage(TOKEN_KEY, null)
  writeLocalStorage(REFRESH_TOKEN_KEY, null)
  writeLocalStorage(USER_KEY, null)
}

export function readSavedUser<T = Record<string, any>>(): T | null {
  const raw = readLocalStorage(USER_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as T
  } catch {
    return null
  }
}

export function saveUser(user: unknown): void {
  if (!user) {
    writeLocalStorage(USER_KEY, null)
    return
  }
  try {
    writeLocalStorage(USER_KEY, JSON.stringify(user))
  } catch {
    // ignore
  }
}

export function emitAuthExpired(): void {
  if (typeof window === 'undefined' || authExpiredDispatching) return
  authExpiredDispatching = true
  window.dispatchEvent(new Event(AUTH_EXPIRED_EVENT))
}

export function emitTokenRefreshed(token: string): void {
  if (typeof window === 'undefined') return
  window.dispatchEvent(new CustomEvent(AUTH_TOKEN_REFRESHED_EVENT, { detail: { token } }))
}

/** 与框架 UploadFile::runtimeInfo() 同源的存储运行时配置 */
export interface AiStorageConfig {
  cdn_url?: string
  cdn_url_params?: string
  is_private?: boolean
  static_url?: string
  storage_prefix?: string
  upload_mode?: string
}

let storageConfig: Required<AiStorageConfig> = {
  cdn_url: '',
  cdn_url_params: '',
  is_private: false,
  static_url: '',
  storage_prefix: '',
  upload_mode: 'local',
}

const signedUrls = new Map<string, string>()
const unresolvedKeys = new Set<string>()
const pendingKeys = new Set<string>()
const signListeners = new Set<() => void>()
const storageUrlTick = ref(0)
let signTimer: ReturnType<typeof setTimeout> | null = null

export function setStorageConfig(cfg?: AiStorageConfig): void {
  const cdn = String(cfg?.cdn_url || cfg?.static_url || '')
    .trim()
    .replace(/\/+$/, '')
  storageConfig = {
    cdn_url: cdn,
    cdn_url_params: String(cfg?.cdn_url_params || '').trim(),
    is_private: Boolean(cfg?.is_private),
    static_url: cdn,
    storage_prefix: String(cfg?.storage_prefix || '')
      .trim()
      .replace(/^\/+|\/+$/g, ''),
    upload_mode: String(cfg?.upload_mode || 'local').trim() || 'local',
  }
  signedUrls.clear()
  unresolvedKeys.clear()
  pendingKeys.clear()
  storageUrlTick.value += 1
}

/** 私有空间签名地址到位后通知图片/品牌重新解析 */
export function onStorageUrlResolved(cb: () => void): () => void {
  signListeners.add(cb)
  return () => signListeners.delete(cb)
}

function appendCdnParams(url: string): string {
  const base = storageConfig.cdn_url
  const params = storageConfig.cdn_url_params
  if (!base || !params || !url.startsWith(base)) return url
  return `${url}${url.includes('?') ? '&' : '?'}${params}`
}

function isStorageKey(path: string): boolean {
  const prefix = storageConfig.storage_prefix
  if (!prefix) return true
  return path.replace(/^\/+/, '').startsWith(`${prefix}/`)
}

async function flushSignQueue(): Promise<void> {
  const keys = [...pendingKeys].slice(0, 200)
  keys.forEach((key) => pendingKeys.delete(key))
  if (keys.length === 0) return
  try {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      'X-Visitor-Id': getVisitorId(),
    }
    const token = getToken()
    if (token) headers.Authorization = `Bearer ${token}`
    const resp = await fetch(`${getApiBase()}/file/access-urls`, {
      method: 'POST',
      headers,
      body: JSON.stringify({ keys }),
    })
    if (!resp.ok) return
    const envelope = await resp.json()
    const items = envelope?.data
    if (!Array.isArray(items)) return
    const resolved = new Set<string>()
    for (const item of items) {
      if (item?.key && typeof item.url === 'string' && item.url) {
        signedUrls.set(item.key, item.url)
        resolved.add(item.key)
      }
    }
    keys.forEach((key) => {
      if (!resolved.has(key)) unresolvedKeys.add(key)
    })
    if (resolved.size > 0) {
      storageUrlTick.value += 1
      signListeners.forEach((cb) => cb())
    }
  } catch {
    // 换取失败不阻断页面，回落公开拼接逻辑
  }
}

function resolveSignedUrl(key: string): string {
  if (!storageConfig.is_private || !isStorageKey(key)) return ''
  const cached = signedUrls.get(key)
  if (cached) return cached
  if (!unresolvedKeys.has(key) && !pendingKeys.has(key)) {
    pendingKeys.add(key)
    if (signTimer === null) {
      signTimer = setTimeout(() => {
        signTimer = null
        void flushSignQueue()
      }, 0)
    }
  }
  return ''
}

export function resolveAssetUrl(path: string): string {
  // 让所有 computed(() => resolveAssetUrl(...)) 在签名地址到位后自动重算
  void storageUrlTick.value
  const text = String(path || '').trim()
  if (!text) return ''
  if (/^(data:|blob:)/i.test(text)) return text
  if (text.startsWith('//')) return `https:${text}`
  if (/^https?:\/\//i.test(text)) return appendCdnParams(text)

  // 私有空间：按资源 key 向框架 /api/file/access-urls 换取签名直链
  const signed = resolveSignedUrl(text)
  if (signed) return signed

  // 公开 CDN / 对象存储：按框架 static_url/cdn_url 与参数拼接
  const cdn = storageConfig.cdn_url
  if (cdn && isStorageKey(text)) {
    return appendCdnParams(`${cdn}/${text.replace(/^\/+/, '')}`)
  }
  const base = getServerUrl().replace(/\/+$/, '')
  return `${base}${text.startsWith('/') ? '' : '/'}${text}`
}

export function resolveWsBase(configured?: string): string {
  const cfg = String(configured || '').trim()
  if (cfg) return cfg
  try {
    const parsed = new URL(getServerUrl())
    const proto = parsed.protocol === 'https:' ? 'wss:' : 'ws:'
    const isLocal = ['localhost', '127.0.0.1'].includes(parsed.hostname)
    if (isLocal && parsed.port && !['80', '443'].includes(parsed.port)) {
      return `${proto}//${parsed.hostname}:8888`
    }
    return `${proto}//${parsed.host}/ws/ai`
  } catch {
    return 'ws://127.0.0.1:8888'
  }
}

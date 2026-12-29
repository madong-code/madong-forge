/* eslint-disable @typescript-eslint/no-explicit-any */
import {
  AUTH_EXPIRED_EVENT,
  AUTH_TOKEN_REFRESHED_EVENT,
  clearAuthStorage,
  emitAuthExpired,
  emitTokenRefreshed,
  getApiBase,
  getRefreshToken,
  getToken,
  getVisitorId,
  saveAuthToken,
} from '../config'

export interface RequestConfig {
  showErrorMessage?: boolean
  responseType?: 'blob' | 'json' | 'text'
  headers?: Record<string, string>
}

interface ApiEnvelope<T = any> {
  code: number
  msg?: string
  data?: T
}

const AUTH_FREE_PATHS = ['/auth/login', '/auth/refresh', '/auth/logout']
const PRE_REFRESH_WINDOW_MS = 60_000
let refreshPromise: Promise<string | null> | null = null
let proactiveTimer: ReturnType<typeof setTimeout> | null = null

function buildQuery(query: Record<string, any>): string {
  const params = new URLSearchParams()
  Object.keys(query || {}).forEach((key) => {
    const value = query[key]
    if (value === undefined || value === null || value === '') return
    if (Array.isArray(value)) {
      value.forEach((item) => params.append(`${key}[]`, String(item)))
    } else {
      params.set(key, String(value))
    }
  })
  const text = params.toString()
  return text ? `?${text}` : ''
}

function buildUrl(url: string, query?: Record<string, any>): string {
  const path = url.startsWith('/') ? url.slice(1) : url
  const base = getApiBase().replace(/\/+$/, '')
  let combined = `${base}/${path}`
  if (query) {
    const queryString = buildQuery(query)
    if (queryString) {
      combined += (combined.includes('?') ? '&' : '?') + queryString.slice(1)
    }
  }
  return combined
}

async function parseError(response: Response, payload: any): Promise<Error> {
  const msg = payload?.msg || payload?.message
  if (msg) return new Error(String(msg))
  if (response.status === 401) return new Error('登录已失效，请重新登录')
  if (response.status === 404) return new Error('请求的接口不存在')
  if (response.status >= 500) return new Error('服务器异常，请稍后重试')
  return new Error(`请求失败（${response.status}）`)
}

function isAuthFreeUrl(url: string): boolean {
  return AUTH_FREE_PATHS.some((path) => url.includes(path))
}

function isAuthFailure(response: Response, envelope: ApiEnvelope<any> | null): boolean {
  const code = Number(envelope?.code)
  return response.status === 401 || (envelope !== null && Number.isFinite(code) && code === 401)
}

function readJwtExp(token: string): number {
  try {
    const parts = token.split('.')
    if (parts.length !== 3) return 0
    const base64 = parts[1]!.replace(/-/g, '+').replace(/_/g, '/')
    const payload = JSON.parse(atob(base64)) as { exp?: number }
    return Number(payload?.exp) || 0
  } catch {
    return 0
  }
}

function scheduleProactiveRefresh(): void {
  if (proactiveTimer) {
    clearTimeout(proactiveTimer)
    proactiveTimer = null
  }
  const token = getToken()
  if (!token || !getRefreshToken()) return
  const exp = readJwtExp(token)
  if (!exp) return
  const delay = exp * 1000 - Date.now() - PRE_REFRESH_WINDOW_MS
  if (delay <= 0) {
    void refreshAccessToken()
    return
  }
  if (delay > 2_147_483_647) return
  proactiveTimer = setTimeout(() => {
    proactiveTimer = null
    void refreshAccessToken()
  }, delay)
}

/**
 * 单飞刷新：复用宿主 POST /auth/refresh，显式以 refresh_token 作为 Bearer 凭证，
 * 轮换成功后同步本地双令牌并通知会话、预览与 WS 消费方。
 */
function refreshAccessToken(): Promise<string | null> {
  if (refreshPromise) return refreshPromise
  const refreshToken = getRefreshToken()
  if (!refreshToken) return Promise.resolve(null)
  refreshPromise = (async () => {
    try {
      const response = await fetch(buildUrl('/auth/refresh'), {
        method: 'POST',
        headers: {
          Accept: 'application/json',
          'Content-Type': 'application/json',
          Authorization: `Bearer ${refreshToken}`,
        },
        body: JSON.stringify({ refresh_token: refreshToken }),
      })
      const envelope = (await response.json().catch(() => null)) as ApiEnvelope<{
        access_token?: string
        refresh_token?: string
      }> | null
      const data = (envelope?.data ?? envelope) as {
        access_token?: string
        refresh_token?: string
      } | null
      const access = String(data?.access_token || '')
      const nextRefresh = String(data?.refresh_token || refreshToken)
      const code = Number(envelope?.code)
      if (!response.ok || (envelope && Number.isFinite(code) && code !== 0) || !access) {
        return null
      }
      saveAuthToken(access, nextRefresh)
      emitTokenRefreshed(access)
      scheduleProactiveRefresh()
      return access
    } catch {
      return null
    } finally {
      refreshPromise = null
    }
  })()
  return refreshPromise
}

function handleAuthExpired(): void {
  clearAuthStorage()
  if (proactiveTimer) {
    clearTimeout(proactiveTimer)
    proactiveTimer = null
  }
  emitAuthExpired()
}

async function sendRequest<T>(
  method: string,
  url: string,
  options: {
    query?: Record<string, any>
    body?: any
    formData?: FormData
    config?: RequestConfig
    token: string
  },
): Promise<Response> {
  const { query, body, formData, config = {}, token } = options
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-Visitor-Id': getVisitorId(),
    ...(config.headers || {}),
  }
  if (token) headers.Authorization = `Bearer ${token}`

  let payloadBody: BodyInit | undefined
  if (formData) {
    payloadBody = formData
  } else if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
    payloadBody = JSON.stringify(body)
  }

  return fetch(buildUrl(url, query), {
    method,
    headers,
    body: payloadBody,
  })
}

async function readResponse<T>(response: Response, responseType: string): Promise<ApiEnvelope<T> | null> {
  if (responseType === 'blob' && response.ok) {
    return { code: 0, data: (await response.blob()) as unknown as T }
  }
  if (responseType === 'text' && response.ok) {
    return { code: 0, data: (await response.text()) as unknown as T }
  }
  try {
    return (await response.json()) as ApiEnvelope<T>
  } catch {
    return null
  }
}

async function requestRaw<T>(
  method: string,
  url: string,
  options: {
    query?: Record<string, any>
    body?: any
    formData?: FormData
    config?: RequestConfig
  } = {},
): Promise<T> {
  const { query, body, formData, config = {} } = options
  const responseType = config.responseType || 'json'

  let response: Response
  try {
    response = await sendRequest<T>(method, url, { query, body, formData, config, token: getToken() })
  } catch {
    const error = new Error(`无法连接服务器（${getApiBase()}），请检查网络或服务器地址`)
    if (config.showErrorMessage) console.warn(error.message)
    throw error
  }

  let envelope = await readResponse<T>(response, responseType)
  if (responseType === 'blob' && response.ok) return envelope!.data as T
  if (responseType === 'text' && response.ok) return envelope!.data as T

  const canRefresh = !isAuthFreeUrl(url) && Boolean(getToken() && getRefreshToken())
  if (canRefresh && isAuthFailure(response, envelope)) {
    const nextToken = await refreshAccessToken()
    if (nextToken) {
      try {
        response = await sendRequest<T>(method, url, { query, body, formData, config, token: nextToken })
        envelope = await readResponse<T>(response, responseType)
        if (responseType === 'blob' && response.ok) return envelope!.data as T
        if (responseType === 'text' && response.ok) return envelope!.data as T
      } catch {
        // 重放遇网络异常时落回统一错误处理
      }
    } else {
      handleAuthExpired()
    }
  }

  const code = Number(envelope?.code)
  if (!response.ok || (envelope && Number.isFinite(code) && code !== 0)) {
    if (isAuthFailure(response, envelope) && !isAuthFreeUrl(url) && getToken()) {
      emitAuthExpired()
    }
    throw await parseError(response, envelope)
  }

  if (!envelope) {
    throw new Error('服务器返回了无法解析的数据')
  }
  return (envelope.data as T)
}

if (typeof window !== 'undefined') {
  window.addEventListener(AUTH_TOKEN_REFRESHED_EVENT, scheduleProactiveRefresh)
  window.addEventListener(AUTH_EXPIRED_EVENT, () => {
    if (proactiveTimer) {
      clearTimeout(proactiveTimer)
      proactiveTimer = null
    }
  })
  scheduleProactiveRefresh()
}

const request = {
  get<T = any>(url: string, query: Record<string, any> = {}, config: RequestConfig = {}): Promise<T> {
    return requestRaw<T>('GET', url, { query, config })
  },
  post<T = any>(url: string, body: any = {}, config: RequestConfig = {}): Promise<T> {
    return requestRaw<T>('POST', url, { body, config })
  },
  put<T = any>(url: string, body: any = {}, config: RequestConfig = {}): Promise<T> {
    return requestRaw<T>('PUT', url, { body, config })
  },
  delete<T = any>(url: string, query: Record<string, any> = {}, config: RequestConfig = {}): Promise<T> {
    return requestRaw<T>('DELETE', url, { query, config })
  },
  upload<T = any>(url: string, formData: FormData, config: RequestConfig = {}): Promise<T> {
    return requestRaw<T>('POST', url, { formData, config })
  },
}

export default request

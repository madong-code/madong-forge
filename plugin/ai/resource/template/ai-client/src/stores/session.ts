/* eslint-disable @typescript-eslint/no-explicit-any */
import type { MemberProfile } from '../api/member'
import { reactive } from 'vue'
import request from '../api/request'
import {
  AUTH_TOKEN_REFRESHED_EVENT,
  clearAuthStorage,
  getToken,
  readSavedUser,
  saveAuthToken,
  saveUser,
} from '../config'

export const session = reactive<{
  token: string
  user: MemberProfile | null
  profileLoaded: boolean
}>({
  token: getToken(),
  user: readSavedUser<MemberProfile>() || null,
  profileLoaded: false,
})

if (typeof window !== 'undefined') {
  window.addEventListener(AUTH_TOKEN_REFRESHED_EVENT, (event) => {
    const detail = (event as CustomEvent<{ token?: string }>).detail
    session.token = String(detail?.token || getToken())
  })
}

export function isLoggedIn(): boolean {
  return Boolean(session.token)
}

export function setSessionUser(user: Partial<MemberProfile> | null): void {
  if (!user) {
    session.user = null
    saveUser(null)
    return
  }
  session.user = { ...(session.user || {}), ...user } as MemberProfile
  saveUser(session.user)
}

export async function fetchProfile(force = false): Promise<MemberProfile | null> {
  if (!session.token) return null
  if (session.profileLoaded && !force && session.user) return session.user
  try {
    const res = await request.get<MemberProfile>('/member/user-info')
    if (res) {
      session.user = { ...(session.user || {}), ...res }
      saveUser(session.user)
      session.profileLoaded = true
    }
    return session.user
  } catch (error) {
    throw error
  }
}

export async function login(username: string, password: string): Promise<MemberProfile | null> {
  const res: any = await request.post('/auth/login', { username, password })
  const token = String(res?.access_token || res?.token?.access_token || '')
  const refreshToken = String(res?.refresh_token || res?.token?.refresh_token || '')
  if (!token) throw new Error('登录失败：服务器未返回登录凭证')
  return applyLoginTokens(token, refreshToken, res?.user_info || null)
}

/**
 * 应用第三方登录/绑定成功后签发的登录凭证并拉取会员资料
 */
export async function applyLoginTokens(
  token: string,
  refreshToken: string,
  userInfo?: Partial<MemberProfile> | null,
): Promise<MemberProfile | null> {
  if (!token) throw new Error('登录失败：服务器未返回登录凭证')
  saveAuthToken(token, refreshToken)
  session.token = token
  session.profileLoaded = false
  if (userInfo) {
    session.user = { ...(session.user || {}), ...userInfo } as MemberProfile
    saveUser(session.user)
  }
  try {
    await fetchProfile(true)
  } catch {
    // 登录凭证已保存，用户信息可在后续请求重试
  }
  return session.user
}

export async function logout(callApi = true): Promise<void> {
  if (callApi && session.token) {
    try {
      await request.post('/auth/logout')
    } catch {
      // 忽略登出接口错误，本地凭证必须清理
    }
  }
  clearAuthStorage()
  session.token = ''
  session.user = null
  session.profileLoaded = false
}

/**
 * 第三方登录 API（对齐 template/web 的 auth/third-party 能力）
 *
 * 对应后端：app/api/controller/auth/ThirdPartyAuthController.php
 * 平台可见性/可用性/展示样式全部由后台第三方配置驱动（render_scene: web_login / member_bind）
 */
import request from './request'

/** 第三方平台类型（与后端 ThirdPartyPlatform 一致） */
export const THIRD_PARTY_PLATFORM = {
  QQ: 1,
  WECHAT: 2,
  WEIBO: 3,
  DOUYIN: 4,
  WECHAT_OA: 5,
  WEAPP: 6,
  GITEE: 7,
  GITHUB: 8,
} as const

/** 前台可展示的第三方登录平台（不含密钥） */
export interface ThirdPartyProvider {
  platform: number
  name: string
  type: string
  /** 后台配置的展示标题 */
  title?: string
  /** Iconify 图标名 */
  icon?: string
  /** 按钮颜色 */
  color?: string
  /** 排序值 */
  sort?: number
  /** 0=隐藏，1=展示，2=仅微信浏览器 */
  web_display?: 0 | 1 | 2
  /** 后端按当前访问环境计算出的 Web 展示结果 */
  web_visible?: 0 | 1
  /** 后台是否启用该平台 */
  enabled?: number
  /** 是否已配置 AppID/Secret */
  configured?: number
  /** 是否可用于发起授权 */
  available?: number
}

/** 登录响应（第三方成功登录后签发） */
export interface ThirdPartyLoginResponse {
  access_token: string
  refresh_token: string
  expires_in?: number
  user_info?: Record<string, unknown>
  permissions?: string[]
}

/** 发起授权返回的 scene 与授权地址 */
export interface ThirdPartyScene {
  scene_id: string
  authorize_url: string
  /** 二维码图片地址（可直接使用） */
  qr_code: string
  expires_in: number
}

/** 前端转交第三方回调结果 */
export interface ThirdPartyRelayResult {
  redirect_url: string
}

/** 第三方账号资料（未绑定时用于提示） */
export interface ThirdPartyAccount {
  platform: number
  name: string
  avatar: string
  openid: string
}

/** 查询授权状态返回 */
export interface ThirdPartySceneStatus {
  scene_id: string
  status: 'pending' | 'success' | 'need_bind' | 'expired' | 'failed' | string
  platform: number
  purpose: 'login' | 'bind' | string
  login_result?: ThirdPartyLoginResponse
  ticket?: string
  third_party?: ThirdPartyAccount
  reason?: string
}

/** 第三方绑定信息 */
export interface ThirdPartyBinding {
  type: string
  name: string
  title?: string
  icon?: string
  color?: string
  sort?: number
  web_display?: 0 | 1 | 2
  web_visible?: 0 | 1
  platform: number
  /** 绑定方式：qr=扫码绑定，redirect=OAuth 跳转绑定 */
  bind_mode?: 'qr' | 'redirect'
  enabled: 0 | 1
  binded: boolean
  info?: {
    account: string
    avatar: string
    gender: number
    openid: string
  }
  bind_time?: string
}

/** 获取前台可用第三方登录平台（不含密钥；展示与可用性由后台配置驱动） */
export function getThirdPartyProviders(renderScene = 'web_login'): Promise<ThirdPartyProvider[]> {
  return request.get('/auth/third-party/providers', { render_scene: renderScene })
}

/** 第三方新用户注册验证方式 */
export function getThirdPartyRegistrationConfig(): Promise<{ verify_method: 'email' | 'mobile' }> {
  return request.get('/auth/third-party/registration-config')
}

/** 发起第三方授权（登录或绑定） */
export function authorizeThirdParty(data: {
  platform: number
  purpose: 'login' | 'bind'
  render_scene?: string
}): Promise<ThirdPartyScene> {
  return request.post('/auth/third-party/authorize', data)
}

/** 前端转交第三方回调（回调落到前端地址时，带 code/state 转交后端换取 scene） */
export function relayThirdPartyCallback(data: { code: string; state: string }): Promise<ThirdPartyRelayResult> {
  return request.post('/auth/third-party/callback', data)
}

/** 查询第三方授权状态 */
export function getThirdPartyStatus(sceneId: string): Promise<ThirdPartySceneStatus> {
  return request.get('/auth/third-party/status', { scene_id: sceneId })
}

/** 凭一次性票据绑定第三方账号（需已登录） */
export function bindThirdPartyTicket(ticket: string): Promise<ThirdPartyLoginResponse> {
  return request.post('/auth/third-party/bind-ticket', { ticket })
}

/** 新用户通过邮箱验证码注册并绑定第三方账号 */
export function registerThirdPartyWithEmail(data: {
  ticket: string
  email: string
  code: string
}): Promise<ThirdPartyLoginResponse> {
  return request.post('/auth/third-party/register-email', data)
}

/** 第三方注册绑定场景发送短信验证码 */
export function sendThirdPartyMobileCode(data: { ticket: string; mobile: string }): Promise<boolean> {
  return request.post('/auth/third-party/send-mobile-code', data)
}

/** 新用户通过手机号验证码注册并绑定第三方账号 */
export function registerThirdPartyWithMobile(data: {
  ticket: string
  mobile: string
  code: string
}): Promise<ThirdPartyLoginResponse> {
  return request.post('/auth/third-party/register-mobile', data)
}

/** 获取第三方绑定列表 */
export function getThirdPartyList(renderScene = 'member_bind'): Promise<ThirdPartyBinding[]> {
  return request.get('/auth/third-party/list', { render_scene: renderScene })
}

/** 解绑第三方账号 */
export function unbindThirdParty(platform: number): Promise<boolean> {
  return request.delete(`/auth/third-party/unbind/${platform}`)
}

/** 生成第三方绑定二维码 */
export function generateBindQrCode(platform: number, renderScene = 'member_bind'): Promise<ThirdPartyScene> {
  return request.post('/auth/third-party/qr-code', { platform, render_scene: renderScene })
}

/** 检查绑定二维码状态 */
export function checkBindQrStatus(sceneId: string): Promise<ThirdPartySceneStatus> {
  return request.get('/auth/third-party/qr-status', { scene_id: sceneId })
}

/** 发送邮箱验证码（第三方注册绑定场景必须携带 ticket） */
export function sendThirdPartyEmailCode(data: {
  email: string
  purpose?: 'register' | 'reset_password' | 'third_party_register' | 'update_email'
  ticket?: string
}): Promise<boolean> {
  return request.post('/auth/send-email-code', data)
}

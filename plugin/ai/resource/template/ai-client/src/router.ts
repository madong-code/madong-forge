import { createRouter, createWebHashHistory } from 'vue-router'
import { brandTitle } from './stores/brand'
import { checkGuestEnabled } from './stores/guest'
import { session } from './stores/session'

/**
 * 第三方 OAuth 回调桥接：redirect_uri 不允许携带 # 片段，回调会以
 * /auth/third-party?code=...&state=... 的 path+query 形式落到本前端。
 * 本应用为 hash 路由，这里在路由实例创建前把 path+query 原样迁移到 hash。
 */
function bridgeThirdPartyCallbackPath(): void {
  if (typeof window === 'undefined') return
  const path = window.location.pathname.replace(/\/+$/, '')
  if (path !== '/auth/third-party' && path !== '/auth/third-party/bind') return
  if (window.location.hash.startsWith('#/auth/third-party')) return
  const target = `${path}${window.location.search}`
  window.history.replaceState(null, '', `/#${target}`)
}

bridgeThirdPartyCallbackPath()

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/workspace' },
    {
      path: '/login',
      name: 'login',
      component: () => import('./views/login/login-view.vue'),
      meta: { public: true, title: '登录' },
    },
    {
      path: '/auth/third-party',
      name: 'auth-third-party',
      component: () => import('./views/auth/third-party-callback.vue'),
      meta: { public: true, title: '第三方登录' },
    },
    {
      path: '/auth/third-party/bind',
      name: 'auth-third-party-bind',
      component: () => import('./views/auth/third-party-bind.vue'),
      meta: { public: true, title: '绑定第三方账号' },
    },
    {
      path: '/workspace',
      name: 'workspace',
      component: () => import('./views/workspace/workspace-view.vue'),
      meta: { title: 'AI 工作台' },
    },
    {
      path: '/profile',
      name: 'profile',
      component: () => import('./views/profile/profile-view.vue'),
      meta: { title: '个人中心' },
    },
    {
      path: '/appearance',
      name: 'appearance',
      component: () => import('./views/appearance/appearance-view.vue'),
      meta: { title: '外观设置' },
    },
    { path: '/:pathMatch(.*)*', redirect: '/workspace' },
  ],
})

router.beforeEach(async (to) => {
  const title = String(to.meta.title || '')
  document.title = brandTitle(title)
  if (to.meta.public) {
    if (to.path === '/login' && session.token) {
      const redirect = typeof to.query.redirect === 'string' && to.query.redirect
        ? to.query.redirect
        : '/workspace'
      return redirect.startsWith('/workspace') ? redirect : '/workspace'
    }
    return true
  }
  if (session.token) return true
  // 未登录：后台开启「匿名使用」时，工作台与外观设置可直接以游客身份进入
  if (to.path === '/workspace' || to.path === '/appearance') {
    if (await checkGuestEnabled()) return true
  }
  return { path: '/login', query: { redirect: to.fullPath } }
})

export default router

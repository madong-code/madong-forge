import { createApp } from 'vue'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './styles/base.css'
import App from './App.vue'
import router from './router'
import { AUTH_EXPIRED_EVENT, initClientConfig } from './config'
import { initAppearance } from './stores/appearance'
import { initBrand } from './stores/brand'
import { logout } from './stores/session'

async function bootstrap() {
  await initClientConfig()
  await initBrand()
  initAppearance()

  window.addEventListener(AUTH_EXPIRED_EVENT, () => {
    const current = router.currentRoute.value
    if (current.path === '/login') return
    void logout(false).then(() => {
      router.replace({ path: '/login', query: { redirect: current.fullPath } })
    })
  })

  createApp(App).use(router).mount('#app')
}

void bootstrap()

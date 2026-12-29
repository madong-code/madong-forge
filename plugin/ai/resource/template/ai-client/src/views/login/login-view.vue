<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Icon } from '@iconify/vue'
import {
  ArrowRight,
  BarChart3,
  CheckCircle2,
  Eye,
  EyeOff,
  FileText,
  Lock,
  PenLine,
  Server,
  Settings,
  Sparkles,
  UserRound,
} from 'lucide-vue-next'
import { applyServerUrl, getServerUrl } from '../../config'
import { brand } from '../../stores/brand'
import { checkGuestEnabled, guestEnabled } from '../../stores/guest'
import { login } from '../../stores/session'
import { t } from '../../composables/use-i18n'
import {
  authorizeThirdParty,
  getThirdPartyProviders,
  type ThirdPartyProvider,
} from '../../api/auth-third-party'
import ProviderButtons from '../../components/auth/provider-buttons.vue'

defineOptions({ name: 'AiLogin' })

const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')

const serverEditing = ref(false)
const serverInput = ref(getServerUrl())
const serverSaving = ref(false)
const serverMessage = ref('')
const serverEntryRef = ref<HTMLElement | null>(null)

const features = computed(() => [
  { icon: Sparkles, title: t('setting.feature1_title'), desc: t('setting.feature1_desc') },
  { icon: FileText, title: t('setting.feature2_title'), desc: t('setting.feature2_desc') },
  { icon: BarChart3, title: t('setting.feature3_title'), desc: t('setting.feature3_desc') },
  { icon: PenLine, title: t('setting.feature4_title'), desc: t('setting.feature4_desc') },
])

// ---------------- 第三方登录（展示与可用性由后台配置驱动） ----------------

const providers = ref<ThirdPartyProvider[]>([])
const authorizing = ref('')

async function loadProviders() {
  try {
    providers.value = await getThirdPartyProviders('web_login')
  } catch {
    // 后端未启用第三方登录时静默隐藏入口
    providers.value = []
  }
}

async function handleThirdPartyLogin(provider: ThirdPartyProvider) {
  if (authorizing.value) return
  if (provider.available === 0) {
    ElMessage.warning(t('auth.login.third_party_not_configured'))
    return
  }

  // 同步阶段打开居中弹窗，避免异步请求后被浏览器拦截
  const width = 600
  const height = 560
  const left = Math.max(0, Math.floor((window.screen.width - width) / 2))
  const top = Math.max(0, Math.floor((window.screen.height - height) / 2))
  const features = `width=${width},height=${height},left=${left},top=${top},resizable=yes,scrollbars=yes`
  const popup = window.open('about:blank', 'third-party-login', features)
  if (!popup) {
    ElMessage.warning(t('auth.login.third_party_popup_blocked'))
    return
  }

  authorizing.value = provider.type
  popup.focus()
  try {
    const scene = await authorizeThirdParty({
      platform: provider.platform,
      purpose: 'login',
      render_scene: 'web_login',
    })
    popup.location.href = scene.authorize_url
  } catch (error: any) {
    popup.close()
    ElMessage.error(error?.message || t('auth.login.third_party_failed'))
  } finally {
    authorizing.value = ''
  }
}

function handleThirdPartyMessage(event: MessageEvent) {
  if (event.origin !== window.location.origin) return
  if (event.data?.type === 'third-party-auth-finished') {
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/workspace')
      ? route.query.redirect
      : '/workspace'
    void router.replace(redirect)
  }
}

const canSubmit = computed(() => username.value.trim().length >= 1 && password.value.length >= 1 && !submitting.value)

onMounted(() => {
  serverInput.value = getServerUrl()
  window.addEventListener('focus', onWindowFocus)
  window.addEventListener('message', handleThirdPartyMessage)
  document.addEventListener('click', onDocumentClick)
  void checkGuestEnabled()
  void loadProviders()
})

onUnmounted(() => {
  window.removeEventListener('message', handleThirdPartyMessage)
  document.removeEventListener('click', onDocumentClick)
})

function continueAsGuest() {
  const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/workspace')
    ? route.query.redirect
    : '/workspace'
  void router.replace(redirect)
}

function onWindowFocus() {
  serverInput.value = getServerUrl()
}

function onDocumentClick(event: MouseEvent) {
  if (!serverEditing.value) return
  const target = event.target as Node
  if (serverEntryRef.value && !serverEntryRef.value.contains(target)) {
    serverEditing.value = false
  }
}

async function onSubmit() {
  if (submitting.value) return
  errorMessage.value = ''
  const name = username.value.trim()
  if (!name) {
    errorMessage.value = t('setting.need_username')
    return
  }
  if (!password.value) {
    errorMessage.value = t('setting.need_password')
    return
  }
  if (password.value.length < 6) {
    errorMessage.value = t('setting.password_min')
    return
  }
  submitting.value = true
  try {
    await login(name, password.value)
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect
      ? route.query.redirect
      : '/workspace'
    await router.replace(redirect.startsWith('/') ? redirect : '/workspace')
  } catch (error: any) {
    errorMessage.value = error?.message || t('setting.login_failed')
  } finally {
    submitting.value = false
  }
}

async function saveServer() {
  const raw = serverInput.value.trim()
  serverMessage.value = ''
  if (!/^https?:\/\//i.test(raw)) {
    serverMessage.value = t('setting.server_invalid')
    return
  }
  serverSaving.value = true
  try {
    const ok = await applyServerUrl(raw)
    if (!ok) {
      serverMessage.value = t('setting.server_save_failed')
      return
    }
    serverInput.value = getServerUrl()
    serverMessage.value = t('setting.server_saved')
    serverEditing.value = false
  } catch {
    serverMessage.value = t('setting.server_save_failed')
  } finally {
    serverSaving.value = false
  }
}
</script>

<template>
  <div class="lk-login">
    <div class="lk-login-card">
      <section class="lk-login-brand">
        <div class="lk-login-glow" />
        <div class="lk-login-brand-head">
          <span class="lk-login-logo">
            <img v-if="brand.logo" class="lk-brand-logo-img" :src="brand.logo" alt="" />
            <Sparkles v-else :size="22" />
          </span>
          <div>
            <strong>{{ brand.name }}</strong>
            <em>{{ brand.subtitle }}</em>
          </div>
        </div>
        <h1>{{ t('setting.brand_title1') }}<br>{{ t('setting.brand_title2') }}</h1>
        <p class="lk-login-brand-sub">{{ t('setting.brand_sub') }}</p>
        <ul class="lk-login-features">
          <li v-for="item in features" :key="item.title">
            <span class="lk-login-feature-icon"><component :is="item.icon" :size="16" /></span>
            <div>
              <strong>{{ item.title }}</strong>
              <em>{{ item.desc }}</em>
            </div>
          </li>
        </ul>
        <div class="lk-login-brand-foot">
          <CheckCircle2 :size="13" />
          <span>{{ t('setting.brand_foot') }}</span>
        </div>
      </section>

      <section class="lk-login-panel">
        <div class="lk-login-panel-inner">
          <div class="lk-login-head">
            <h2>{{ t('setting.welcome_back') }}</h2>
            <p>{{ t('setting.login_sub').replace(/AI\.ai|Ai\.ai/g, brand.name) }}</p>
          </div>

          <form class="lk-login-form" @submit.prevent="onSubmit">
            <label class="lk-login-field">
              <span>{{ t('setting.account') }}</span>
              <div class="lk-login-input-wrap">
                <UserRound :size="16" class="lk-login-input-icon" />
                <input
                  v-model="username"
                  type="text"
                  autocomplete="username"
                  :placeholder="t('setting.username_placeholder')"
                  spellcheck="false"
                >
              </div>
            </label>

            <label class="lk-login-field">
              <span>{{ t('setting.password') }}</span>
              <div class="lk-login-input-wrap">
                <Lock :size="16" class="lk-login-input-icon" />
                <input
                  v-model="password"
                  :type="showPassword ? 'text' : 'password'"
                  autocomplete="current-password"
                  :placeholder="t('setting.password_placeholder')"
                >
                <button
                  type="button"
                  class="lk-login-eye"
                  :title="showPassword ? t('setting.hide_password') : t('setting.show_password')"
                  @click="showPassword = !showPassword"
                >
                  <EyeOff v-if="showPassword" :size="16" />
                  <Eye v-else :size="16" />
                </button>
              </div>
            </label>

            <div v-if="errorMessage" class="lk-login-error">
              {{ errorMessage }}
            </div>

            <button type="submit" class="lk-login-submit" :disabled="!canSubmit">
              <span v-if="submitting" class="lk-login-spinner" />
              <span>{{ submitting ? t('setting.logging_in') : t('setting.login_button') }}</span>
              <ArrowRight v-if="!submitting" :size="16" />
            </button>
          </form>

          <div v-if="providers.length" class="lk-login-third">
            <div class="lk-login-third-divider">
              <span>{{ t('auth.login.third_party_other') }}</span>
            </div>
            <div class="lk-login-third-buttons">
              <ProviderButtons
                :items="providers"
                :authorizing="authorizing"
                @select="handleThirdPartyLogin"
              />
            </div>
            <p class="lk-login-third-tip">{{ t('auth.login.third_party_tip') }}</p>
          </div>

          <button v-if="guestEnabled" type="button" class="lk-login-guest" @click="continueAsGuest">
            {{ t('setting.guest_continue') }}
          </button>

          <div class="lk-login-foot">
            {{ t('setting.terms') }}
          </div>
        </div>
      </section>
    </div>

    <!-- 隐蔽的服务器设置入口：角落小图标，点击弹出设置面板 -->
    <div ref="serverEntryRef" class="lk-server-entry">
      <div v-if="serverEditing" class="lk-server-pop">
        <div class="lk-server-pop-head">
          <Server :size="13" />
          <span>{{ t('setting.server_prefix', { url: getServerUrl() }) }}</span>
        </div>
        <div class="lk-server-pop-body">
          <input
            v-model="serverInput"
            type="url"
            placeholder="http://127.0.0.1:8500"
            spellcheck="false"
            @keyup.enter="saveServer"
          >
          <button type="button" :disabled="serverSaving" @click="saveServer">
            {{ serverSaving ? t('setting.saving') : t('setting.save') }}
          </button>
        </div>
        <div v-if="serverMessage" class="lk-server-pop-msg">{{ serverMessage }}</div>
      </div>
      <button
        type="button"
        class="lk-server-gear"
        :title="serverEditing ? t('common.collapse') : t('setting.edit')"
        @click="serverEditing = !serverEditing"
      >
        <Settings :size="15" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.lk-login {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100vh;
  padding: 28px;
  background:
    radial-gradient(ellipse 60% 50% at 12% 8%, color-mix(in srgb, var(--lk-accent) 14%, transparent), transparent 70%),
    radial-gradient(ellipse 50% 46% at 92% 92%, color-mix(in srgb, var(--lk-accent) 10%, transparent), transparent 70%),
    var(--lk-bg);
  box-sizing: border-box;
}
.lk-login-card {
  display: flex;
  width: min(980px, 100%);
  min-height: 620px;
  overflow: hidden;
  border: 1px solid var(--lk-border);
  border-radius: 24px;
  background: var(--lk-surface);
  box-shadow: 0 24px 70px rgb(15 23 42 / 12%);
}
.lk-login-brand {
  position: relative;
  display: flex;
  width: 46%;
  flex-direction: column;
  padding: 40px 38px 30px;
  overflow: hidden;
  background: linear-gradient(155deg, #1e1b4b 0%, #312e81 46%, #4f46e5 100%);
  color: #fff;
}
.lk-login-glow {
  position: absolute;
  top: -90px;
  right: -80px;
  width: 280px;
  height: 280px;
  border-radius: 50%;
  background: radial-gradient(circle, rgb(139 92 246 / 60%), transparent 68%);
  pointer-events: none;
}
.lk-login-brand-head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
}
.lk-login-logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 42px;
  height: 42px;
  border-radius: 13px;
  background: rgb(255 255 255 / 16%);
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 25%);
}
.lk-login-logo:has(.lk-brand-logo-img) {
  background: transparent;
  box-shadow: none;
}
.lk-login-brand-head strong {
  display: block;
  font-size: 19px;
  font-weight: 700;
  letter-spacing: 0.2px;
}
.lk-login-brand-head em {
  display: block;
  margin-top: 1px;
  color: rgb(255 255 255 / 65%);
  font-size: 11px;
  font-style: normal;
}
.lk-login-brand h1 {
  position: relative;
  margin: 46px 0 12px;
  font-size: 30px;
  font-weight: 700;
  letter-spacing: -0.6px;
  line-height: 1.32;
}
.lk-login-brand-sub {
  position: relative;
  margin: 0 0 30px;
  color: rgb(255 255 255 / 72%);
  font-size: 13px;
  line-height: 1.7;
}
.lk-login-features {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.lk-login-features li {
  display: flex;
  align-items: center;
  gap: 11px;
}
.lk-login-feature-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  background: rgb(255 255 255 / 13%);
  color: #fff;
}
.lk-login-features strong {
  display: block;
  font-size: 13px;
  font-weight: 600;
}
.lk-login-features em {
  display: block;
  margin-top: 2px;
  color: rgb(255 255 255 / 58%);
  font-size: 11.5px;
  font-style: normal;
}
.lk-login-brand-foot {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: auto;
  padding-top: 24px;
  color: rgb(255 255 255 / 55%);
  font-size: 11.5px;
}
.lk-login-panel {
  display: flex;
  flex: 1;
  min-width: 0;
  align-items: center;
  justify-content: center;
  padding: 40px 44px;
  background: var(--lk-surface);
}
.lk-login-panel-inner {
  width: 100%;
  max-width: 340px;
}
.lk-login-head h2 {
  margin: 0;
  color: var(--lk-text);
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.4px;
}
.lk-login-head p {
  margin: 8px 0 28px;
  color: var(--lk-text-muted);
  font-size: 13px;
}
.lk-login-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.lk-login-field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}
.lk-login-field > span {
  color: var(--lk-text-soft);
  font-size: 12px;
  font-weight: 600;
}
.lk-login-input-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 44px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  transition: border-color 0.15s, box-shadow 0.15s;
}
.lk-login-input-wrap:focus-within {
  border-color: var(--lk-accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--lk-accent) 13%, transparent);
}
.lk-login-input-icon {
  flex: none;
  color: var(--lk-text-muted);
}
.lk-login-input-wrap input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-size: 13.5px;
}
.lk-login-input-wrap input::placeholder {
  color: var(--lk-text-muted);
}
.lk-login-eye {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  flex: none;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-login-eye:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-login-error {
  padding: 9px 12px;
  border: 1px solid rgb(239 68 68 / 24%);
  border-radius: 10px;
  background: rgb(239 68 68 / 8%);
  color: #dc2626;
  font-size: 12px;
  line-height: 1.5;
}
.lk-login-submit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 44px;
  margin-top: 4px;
  border: none;
  border-radius: 12px;
  background: linear-gradient(135deg, var(--lk-accent), color-mix(in srgb, var(--lk-accent) 72%, #8b5cf6));
  color: #fff;
  cursor: pointer;
  font-size: 14px;
  font-weight: 600;
  box-shadow: 0 8px 20px color-mix(in srgb, var(--lk-accent) 26%, transparent);
  transition: transform 0.15s, box-shadow 0.15s, opacity 0.15s;
}
.lk-login-submit:hover:not(:disabled) {
  box-shadow: 0 10px 24px color-mix(in srgb, var(--lk-accent) 34%, transparent);
  transform: translateY(-1px);
}
.lk-login-submit:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.lk-login-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid rgb(255 255 255 / 35%);
  border-top-color: #fff;
  border-radius: 50%;
  animation: lk-login-spin 0.8s linear infinite;
}
@keyframes lk-login-spin {
  to { transform: rotate(360deg); }
}
.lk-login-third {
  margin-top: 22px;
  padding-top: 18px;
  border-top: 1px solid var(--lk-border);
}
.lk-login-third-divider {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 14px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-login-third-divider::before,
.lk-login-third-divider::after {
  flex: 1;
  height: 1px;
  content: '';
  background: var(--lk-border);
}
.lk-login-third-buttons {
  display: flex;
  justify-content: center;
}
.lk-login-third-tip {
  margin: 12px 0 0;
  color: var(--lk-text-muted);
  font-size: 11px;
  line-height: 1.6;
  text-align: center;
}
.lk-login-guest {
  width: 100%;
  height: 40px;
  margin-top: 12px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
  transition: border-color 0.15s, color 0.15s, background-color 0.15s;
}
.lk-login-guest:hover {
  border-color: color-mix(in srgb, var(--lk-accent) 40%, var(--lk-border));
  background: color-mix(in srgb, var(--lk-accent) 6%, var(--lk-surface));
  color: var(--lk-accent);
}
.lk-server-entry {
  position: fixed;
  right: 16px;
  bottom: 14px;
  z-index: 30;
}
.lk-server-gear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--lk-text-muted);
  opacity: 0.28;
  cursor: pointer;
  transition: opacity 0.15s, color 0.15s, background-color 0.15s;
}
.lk-server-gear:hover {
  opacity: 1;
  background: color-mix(in srgb, var(--lk-accent) 10%, transparent);
  color: var(--lk-accent);
}
.lk-server-pop {
  position: absolute;
  right: 0;
  bottom: 36px;
  width: 300px;
  padding: 14px 14px 12px;
  border: 1px solid var(--lk-border);
  border-radius: 14px;
  background: var(--lk-surface);
  box-shadow: 0 16px 44px rgb(15 23 42 / 16%);
}
.lk-server-pop-head {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-server-pop-head span {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-server-pop-body {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
.lk-server-pop-body input {
  flex: 1;
  min-width: 0;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  outline: none;
  background: var(--lk-surface);
  color: var(--lk-text);
  font-size: 12px;
}
.lk-server-pop-body input:focus {
  border-color: var(--lk-accent);
}
.lk-server-pop-body button {
  flex: none;
  height: 34px;
  padding: 0 12px;
  border: none;
  border-radius: 9px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-server-pop-body button:hover {
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
}
.lk-server-pop-msg {
  margin-top: 8px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-login-foot {
  margin-top: 20px;
  color: var(--lk-text-muted);
  font-size: 11px;
  line-height: 1.6;
  text-align: center;
}
@media (max-width: 860px) {
  .lk-login {
    padding: 16px;
  }
  .lk-login-card {
    flex-direction: column;
    min-height: 0;
  }
  .lk-login-brand {
    width: 100%;
    padding: 26px 24px;
  }
  .lk-login-brand h1 {
    margin-top: 22px;
    font-size: 22px;
  }
  .lk-login-features,
  .lk-login-brand-foot {
    display: none;
  }
  .lk-login-panel {
    padding: 28px 24px 32px;
  }
}
</style>

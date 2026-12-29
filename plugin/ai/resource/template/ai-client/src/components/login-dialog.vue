<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  ArrowRight,
  BarChart3,
  CheckCircle2,
  Eye,
  EyeOff,
  FileText,
  Lock,
  MessageCircle,
  PenLine,
  Server,
  Smartphone,
  Sparkles,
  UserRound,
  X,
} from 'lucide-vue-next'
import { applyServerUrl, getServerUrl } from '../config'
import { brand } from '../stores/brand'
import { checkGuestEnabled, guestEnabled } from '../stores/guest'
import { login } from '../stores/session'
import { t } from '../composables/use-i18n'

defineOptions({ name: 'AiLoginDialog' })

const visible = defineModel<boolean>('visible', { default: false })
const emit = defineEmits<{
  success: []
  'continue-guest': []
}>()

const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')

const serverEditing = ref(false)
const serverInput = ref(getServerUrl())
const serverSaving = ref(false)
const serverMessage = ref('')

const features = computed(() => [
  { icon: Sparkles, title: t('setting.feature1_title'), desc: t('setting.feature1_desc') },
  { icon: FileText, title: t('setting.feature2_title'), desc: t('setting.feature2_desc') },
  { icon: BarChart3, title: t('setting.feature3_title'), desc: t('setting.feature3_desc') },
  { icon: PenLine, title: t('setting.feature4_title'), desc: t('setting.feature4_desc') },
])

const canSubmit = computed(() => username.value.trim().length >= 1 && password.value.length >= 1 && !submitting.value)

watch(visible, (open) => {
  if (open) {
    errorMessage.value = ''
    serverInput.value = getServerUrl()
    void checkGuestEnabled()
  }
})

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})

function onKeydown(event: KeyboardEvent) {
  if (visible.value && event.key === 'Escape') close()
}

function close() {
  if (submitting.value) return
  visible.value = false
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
    ElMessage.success(t('setting.login_success'))
    visible.value = false
    emit('success')
  } catch (error: any) {
    errorMessage.value = error?.message || t('setting.login_failed')
  } finally {
    submitting.value = false
  }
}

function continueAsGuest() {
  visible.value = false
  emit('continue-guest')
}

function onThirdParty(name: string) {
  ElMessage.info(t('setting.third_party_soon', { name }))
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
  <Teleport to="body">
    <Transition name="lk-login-fade">
      <div v-if="visible" class="lk-login-overlay" @mousedown.self="close">
        <div
          class="lk-login-dialog"
          role="dialog"
          aria-modal="true"
          :aria-label="t('setting.auth_dialog_label').replace(/AI\.ai|Ai\.ai/g, brand.name)"
        >
          <button type="button" class="lk-login-close" :title="t('common.close')" @click="close">
            <X :size="18" />
          </button>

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
            <h2>{{ t('setting.brand_title1') }}<br>{{ t('setting.brand_title2') }}</h2>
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
                <h3>{{ t('setting.login') }}</h3>
                <p>{{ t('setting.dialog_login_sub') }}</p>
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

                <div v-if="errorMessage" class="lk-login-error">{{ errorMessage }}</div>

                <button type="submit" class="lk-login-submit" :disabled="!canSubmit">
                  <span v-if="submitting" class="lk-login-spinner" />
                  <span>{{ submitting ? t('setting.logging_in') : t('setting.login_button') }}</span>
                  <ArrowRight v-if="!submitting" :size="16" />
                </button>
              </form>

              <div class="lk-login-third">
                <div class="lk-login-third-title"><span>{{ t('setting.other_login') }}</span></div>
                <div class="lk-login-third-list">
                  <button type="button" class="lk-third-btn wechat" :title="t('setting.third_party_soon', { name: t('setting.wechat') })" @click="onThirdParty(t('setting.wechat'))">
                    <MessageCircle :size="18" />
                    <span>{{ t('setting.wechat') }}</span>
                  </button>
                  <button type="button" class="lk-third-btn qq" :title="t('setting.third_party_soon', { name: t('setting.qq') })" @click="onThirdParty(t('setting.qq'))">
                    <Sparkles :size="18" />
                    <span>{{ t('setting.qq') }}</span>
                  </button>
                  <button type="button" class="lk-third-btn phone" :title="t('setting.third_party_soon', { name: t('setting.phone') })" @click="onThirdParty(t('setting.phone'))">
                    <Smartphone :size="18" />
                    <span>{{ t('setting.phone') }}</span>
                  </button>
                </div>
                <p class="lk-login-third-tip">{{ t('setting.third_party_tip') }}</p>
              </div>

              <button v-if="guestEnabled" type="button" class="lk-login-guest" @click="continueAsGuest">
                {{ t('setting.guest_continue') }}
              </button>

              <div class="lk-login-server">
                <button type="button" class="lk-login-server-toggle" @click="serverEditing = !serverEditing">
                  <Server :size="13" />
                  <span>{{ t('setting.server_prefix', { url: getServerUrl() }) }}</span>
                  <em>{{ serverEditing ? t('common.collapse') : t('setting.edit') }}</em>
                </button>
                <div v-if="serverEditing" class="lk-login-server-edit">
                  <input
                    v-model="serverInput"
                    type="url"
                    placeholder="http://127.0.0.1:8500"
                    spellcheck="false"
                  >
                  <button type="button" :disabled="serverSaving" @click="saveServer">
                    {{ serverSaving ? t('setting.saving') : t('setting.save') }}
                  </button>
                </div>
                <div v-if="serverMessage" class="lk-login-server-msg">{{ serverMessage }}</div>
              </div>

              <div class="lk-login-foot">
                {{ t('setting.terms') }}
              </div>
            </div>
          </section>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.lk-login-overlay {
  position: fixed;
  inset: 0;
  z-index: 2000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgb(15 23 42 / 55%);
  backdrop-filter: blur(6px);
  box-sizing: border-box;
}
.lk-login-dialog {
  position: relative;
  display: flex;
  width: min(860px, 100%);
  max-height: calc(100vh - 48px);
  overflow: hidden;
  border-radius: 20px;
  background: var(--lk-surface);
  box-shadow: 0 32px 90px rgb(0 0 0 / 30%);
}
.lk-login-close {
  position: absolute;
  top: 14px;
  right: 14px;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-login-close:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-login-brand {
  position: relative;
  display: flex;
  width: 44%;
  flex-direction: column;
  padding: 36px 32px 28px;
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
.lk-login-brand h2 {
  position: relative;
  margin: 40px 0 12px;
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.6px;
  line-height: 1.32;
}
.lk-login-brand-sub {
  position: relative;
  margin: 0 0 26px;
  color: rgb(255 255 255 / 72%);
  font-size: 12.5px;
  line-height: 1.7;
}
.lk-login-features {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 13px;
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
  font-size: 12.5px;
  font-weight: 600;
}
.lk-login-features em {
  display: block;
  margin-top: 2px;
  color: rgb(255 255 255 / 58%);
  font-size: 11px;
  font-style: normal;
}
.lk-login-brand-foot {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: auto;
  padding-top: 22px;
  color: rgb(255 255 255 / 55%);
  font-size: 11px;
}
.lk-login-panel {
  display: flex;
  flex: 1;
  min-width: 0;
  align-items: center;
  justify-content: center;
  padding: 34px 40px;
  overflow-y: auto;
  background: var(--lk-surface);
}
.lk-login-panel-inner {
  width: 100%;
  max-width: 340px;
}
.lk-login-head h3 {
  margin: 0;
  color: var(--lk-text);
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.4px;
}
.lk-login-head p {
  margin: 8px 0 24px;
  color: var(--lk-text-muted);
  font-size: 12.5px;
}
.lk-login-form {
  display: flex;
  flex-direction: column;
  gap: 15px;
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
  height: 42px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 11px;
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
  height: 42px;
  margin-top: 2px;
  border: none;
  border-radius: 11px;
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
}
.lk-login-third-title {
  display: flex;
  align-items: center;
  gap: 12px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-login-third-title::before,
.lk-login-third-title::after {
  height: 1px;
  flex: 1;
  background: var(--lk-border);
  content: '';
}
.lk-login-third-list {
  display: flex;
  justify-content: center;
  gap: 14px;
  margin-top: 14px;
}
.lk-third-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 14px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  transition: border-color 0.15s, color 0.15s, background-color 0.15s;
}
.lk-third-btn:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-third-btn.wechat:hover { color: #16a34a; border-color: #16a34a; }
.lk-third-btn.qq:hover { color: #2563eb; border-color: #2563eb; }
.lk-third-btn.phone:hover { color: var(--lk-accent); }
.lk-login-third-tip {
  margin: 10px 0 0;
  color: var(--lk-text-muted);
  font-size: 11px;
  text-align: center;
}
.lk-login-guest {
  width: 100%;
  height: 38px;
  margin-top: 16px;
  border: 1px solid var(--lk-border);
  border-radius: 11px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 500;
  transition: border-color 0.15s, color 0.15s, background-color 0.15s;
}
.lk-login-guest:hover {
  border-color: color-mix(in srgb, var(--lk-accent) 40%, var(--lk-border));
  background: color-mix(in srgb, var(--lk-accent) 6%, var(--lk-surface));
  color: var(--lk-accent);
}
.lk-login-server {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--lk-border);
}
.lk-login-server-toggle {
  display: inline-flex;
  width: 100%;
  align-items: center;
  gap: 6px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  font-size: 11.5px;
  text-align: left;
}
.lk-login-server-toggle span {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-login-server-toggle em {
  flex: none;
  color: var(--lk-accent);
  font-style: normal;
}
.lk-login-server-edit {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
.lk-login-server-edit input {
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
.lk-login-server-edit input:focus {
  border-color: var(--lk-accent);
}
.lk-login-server-edit button {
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
.lk-login-server-edit button:hover {
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
}
.lk-login-server-msg {
  margin-top: 8px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-login-foot {
  margin-top: 18px;
  color: var(--lk-text-muted);
  font-size: 11px;
  line-height: 1.6;
  text-align: center;
}
.lk-login-fade-enter-active,
.lk-login-fade-leave-active {
  transition: opacity 0.18s;
}
.lk-login-fade-enter-active .lk-login-dialog,
.lk-login-fade-leave-active .lk-login-dialog {
  transition: transform 0.18s;
}
.lk-login-fade-enter-from,
.lk-login-fade-leave-to {
  opacity: 0;
}
.lk-login-fade-enter-from .lk-login-dialog,
.lk-login-fade-leave-to .lk-login-dialog {
  transform: translateY(12px) scale(0.98);
}
@media (max-width: 720px) {
  .lk-login-brand {
    display: none;
  }
  .lk-login-panel {
    padding: 32px 24px;
  }
}
</style>

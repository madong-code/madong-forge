<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useRoute, useRouter } from 'vue-router'

import {
  bindThirdPartyTicket,
  getThirdPartyRegistrationConfig,
  registerThirdPartyWithEmail,
  registerThirdPartyWithMobile,
  sendThirdPartyEmailCode,
  sendThirdPartyMobileCode,
} from '../../api/auth-third-party'
import { applyLoginTokens, session } from '../../stores/session'
import { t } from '../../composables/use-i18n'

type ThirdPartyAuthResult = Awaited<ReturnType<typeof bindThirdPartyTicket>>

const route = useRoute()
const router = useRouter()

const ticket = String(route.query.ticket || '')
const thirdPartyName = String(route.query.name || '')
const avatar = String(route.query.avatar || '')
const binding = ref(false)
const registering = ref(false)
const pendingAutoBind = ref(false)
const codeCountdown = ref(0)
const verifyMethod = ref<'email' | 'mobile'>('email')
let codeTimer: ReturnType<typeof setInterval> | null = null

const registerForm = reactive({
  email: '',
  mobile: '',
  code: '',
})
const accountValue = computed(() =>
  verifyMethod.value === 'email' ? registerForm.email : registerForm.mobile,
)
const bindDescription = computed(() => t(verifyMethod.value === 'email'
  ? 'auth.login.third_party.bind_description'
  : 'auth.login.third_party.bind_description_mobile'))

function isValidEmail(value: string): boolean {
  return /^[\w.%+-]+@[\w.-]+\.[a-z]{2,}$/i.test(value)
}
function isValidMobile(value: string): boolean {
  return /^1[3-9]\d{9}$/.test(value)
}

function openLogin() {
  // 未登录时先去登录页，登录成功返回本页自动继续绑定
  pendingAutoBind.value = true
  void router.replace({
    path: '/login',
    query: { redirect: route.fullPath },
  })
}

async function finishAuth(result: ThirdPartyAuthResult, message: string) {
  await applyLoginTokens(result.access_token, result.refresh_token || '', (result.user_info || null) as never)
  ElMessage.success(message)
  const opener = window.opener
  if (opener && !opener.closed) {
    opener.postMessage({
      type: 'third-party-auth-finished',
      scene_id: String(route.query.scene || ''),
    }, window.location.origin)
    window.close()
    return
  }
  await router.replace('/workspace')
}

function startCodeCountdown() {
  codeCountdown.value = 60
  if (codeTimer) clearInterval(codeTimer)
  codeTimer = setInterval(() => {
    codeCountdown.value--
    if (codeCountdown.value <= 0 && codeTimer) {
      clearInterval(codeTimer)
      codeTimer = null
    }
  }, 1000)
}

async function handleSendCode() {
  if (verifyMethod.value === 'email' && !isValidEmail(registerForm.email)) {
    ElMessage.error(t('auth.login.third_party.email_invalid'))
    return
  }
  if (verifyMethod.value === 'mobile' && !isValidMobile(registerForm.mobile)) {
    ElMessage.error(t('auth.login.third_party.mobile_invalid'))
    return
  }

  try {
    if (verifyMethod.value === 'email') {
      await sendThirdPartyEmailCode({
        email: registerForm.email,
        purpose: 'third_party_register',
        ticket,
      })
    } else {
      await sendThirdPartyMobileCode({
        ticket,
        mobile: registerForm.mobile,
      })
    }
    ElMessage.success(t('auth.login.third_party.code_sent'))
    startCodeCountdown()
  } catch (error) {
    const message = (error as { message?: string } | null)?.message
    ElMessage.error(message || t('auth.login.third_party.code_send_failed'))
  }
}

async function doRegisterAndBind() {
  if (!ticket || registering.value) return
  if (verifyMethod.value === 'email' && !isValidEmail(registerForm.email)) {
    ElMessage.error(t('auth.login.third_party.email_invalid'))
    return
  }
  if (verifyMethod.value === 'mobile' && !isValidMobile(registerForm.mobile)) {
    ElMessage.error(t('auth.login.third_party.mobile_invalid'))
    return
  }
  if (!registerForm.code) {
    ElMessage.error(verifyMethod.value === 'email'
      ? t('auth.login.third_party.email_code_required')
      : t('auth.login.third_party.mobile_code_required'))
    return
  }
  registering.value = true
  try {
    const result = verifyMethod.value === 'email'
      ? await registerThirdPartyWithEmail({
        ticket,
        email: registerForm.email,
        code: registerForm.code,
      })
      : await registerThirdPartyWithMobile({
        ticket,
        mobile: registerForm.mobile,
        code: registerForm.code,
      })
    await finishAuth(result, t('auth.login.third_party.bind_success'))
  } catch (error) {
    const message = (error as { message?: string } | null)?.message
    ElMessage.error(message || t('auth.login.third_party.bind_failed'))
  } finally {
    registering.value = false
  }
}

async function doBind() {
  if (!ticket || binding.value) return
  binding.value = true
  try {
    const result = await bindThirdPartyTicket(ticket)
    await finishAuth(result, t('auth.login.third_party.bind_success'))
  } catch (error) {
    const message = (error as { message?: string } | null)?.message
    ElMessage.error(message || t('auth.login.third_party.bind_failed'))
  } finally {
    binding.value = false
  }
}

// 从登录页返回（或登录态变化）且带票据时，自动继续绑定
watch(
  () => session.token,
  async (token) => {
    if (token && pendingAutoBind.value && ticket) {
      pendingAutoBind.value = false
      await doBind()
    }
  },
)

async function goWorkspace() {
  await router.replace('/workspace')
}

function closeWindow() {
  const opener = window.opener
  if (opener && !opener.closed) {
    // 用户主动关闭不代表绑定成功
    opener.postMessage({ type: 'third-party-auth-closed' }, window.location.origin)
    window.close()
    return
  }
  void goWorkspace()
}

async function loadRegistrationConfig() {
  try {
    const config = await getThirdPartyRegistrationConfig()
    verifyMethod.value = config.verify_method === 'mobile' ? 'mobile' : 'email'
  } catch {
    verifyMethod.value = 'email'
  }
}

onMounted(() => {
  if (!ticket) {
    ElMessage.error(t('auth.login.third_party.invalid_ticket'))
  }
  void loadRegistrationConfig()
})

onUnmounted(() => {
  if (codeTimer) clearInterval(codeTimer)
})
</script>

<template>
  <div class="lk-third-bind">
    <div class="lk-third-card">
      <h2>{{ t('auth.login.third_party.bind_title') }}</h2>
      <p class="lk-bind-description">{{ bindDescription }}</p>

      <div v-if="thirdPartyName" class="lk-bind-account">
        <img v-if="avatar" :src="avatar" alt="" class="lk-bind-avatar">
        <span>{{ thirdPartyName }}</span>
      </div>

      <div v-if="!ticket" class="lk-bind-error">
        {{ t('auth.login.third_party.invalid_ticket') }}
      </div>

      <div v-if="!session.token && ticket" class="lk-bind-register">
        <div class="lk-bind-section-title">{{ t('auth.login.third_party.new_user_title') }}</div>

        <template v-if="verifyMethod === 'email'">
          <div class="lk-bind-field">
            <input
              v-model="registerForm.email"
              type="email"
              :placeholder="t('auth.login.third_party.email_placeholder')"
              spellcheck="false"
              @keyup.enter="handleSendCode"
            >
          </div>
        </template>

        <template v-else>
          <div class="lk-bind-field">
            <input
              v-model="registerForm.mobile"
              type="tel"
              :placeholder="t('auth.login.third_party.mobile_placeholder')"
              spellcheck="false"
              @keyup.enter="handleSendCode"
            >
          </div>
        </template>

        <div class="lk-bind-field lk-bind-row">
          <input
            v-model="registerForm.code"
            type="text"
            :placeholder="verifyMethod === 'email'
              ? t('auth.login.third_party.email_code_placeholder')
              : t('auth.login.third_party.mobile_code_placeholder')"
            spellcheck="false"
            @keyup.enter="doRegisterAndBind"
          >
          <button
            type="button"
            class="lk-bind-btn"
            :disabled="codeCountdown > 0"
            @click="handleSendCode"
          >
            {{ codeCountdown > 0 ? `${codeCountdown}s` : t('auth.login.third_party.send_code') }}
          </button>
        </div>

        <button
          type="button"
          class="lk-bind-btn primary block"
          :disabled="registering || !ticket || !registerForm.code || !accountValue"
          @click="doRegisterAndBind"
        >
          {{ t('auth.login.third_party.register_and_bind') }}
        </button>
      </div>

      <div class="lk-bind-actions">
        <button
          v-if="!session.token"
          type="button"
          class="lk-bind-btn primary"
          :disabled="!ticket"
          @click="openLogin"
        >
          {{ t('auth.login.third_party.login_and_bind') }}
        </button>
        <button
          v-else
          type="button"
          class="lk-bind-btn primary"
          :disabled="binding || !ticket"
          @click="doBind"
        >
          {{ t('auth.login.third_party.confirm_bind') }}
        </button>
        <button type="button" class="lk-bind-btn" @click="goWorkspace">
          {{ t('auth.login.third_party.back_home') }}
        </button>
        <button type="button" class="lk-bind-btn" @click="closeWindow">
          {{ t('auth.login.third_party.close_window') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lk-third-bind {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 70vh;
  padding: 28px;
}
.lk-third-card {
  width: 100%;
  max-width: 460px;
  padding: 40px;
  text-align: center;
  border: 1px solid var(--lk-border);
  border-radius: 16px;
  background: var(--lk-surface);
}
.lk-third-card h2 {
  margin: 0 0 12px;
  color: var(--lk-text);
  font-size: 20px;
}
.lk-bind-description {
  margin: 0 0 24px;
  color: var(--lk-text-muted);
  font-size: 13px;
  line-height: 1.6;
}
.lk-bind-account {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 14px;
  margin-bottom: 20px;
  border-radius: 10px;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-size: 14px;
}
.lk-bind-avatar {
  width: 40px;
  height: 40px;
  border-radius: 50%;
}
.lk-bind-error {
  margin-bottom: 16px;
  color: #dc2626;
  font-size: 13px;
}
.lk-bind-register {
  padding: 20px;
  margin-bottom: 24px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
  text-align: left;
}
.lk-bind-section-title {
  margin-bottom: 14px;
  color: var(--lk-text);
  font-size: 14px;
  font-weight: 600;
}
.lk-bind-field {
  margin-bottom: 12px;
}
.lk-bind-field input {
  width: 100%;
  height: 40px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  outline: none;
  background: var(--lk-surface);
  color: var(--lk-text);
  font-size: 13px;
  box-sizing: border-box;
}
.lk-bind-field input:focus {
  border-color: var(--lk-accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--lk-accent) 13%, transparent);
}
.lk-bind-row {
  display: flex;
  gap: 8px;
}
.lk-bind-row input {
  flex: 1;
  min-width: 0;
}
.lk-bind-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 40px;
  padding: 0 16px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}
.lk-bind-btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.lk-bind-btn.primary {
  border-color: transparent;
  background: linear-gradient(135deg, var(--lk-accent), color-mix(in srgb, var(--lk-accent) 72%, #8b5cf6));
  color: #fff;
}
.lk-bind-btn.primary:not(:disabled):hover {
  filter: brightness(1.06);
}
.lk-bind-btn.block {
  width: 100%;
  margin-top: 4px;
}
.lk-bind-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 10px;
}
</style>

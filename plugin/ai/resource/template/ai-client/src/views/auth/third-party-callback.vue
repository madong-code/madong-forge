<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import {
  authorizeThirdParty,
  getThirdPartyStatus,
  relayThirdPartyCallback,
} from '../../api/auth-third-party'
import { applyLoginTokens } from '../../stores/session'
import { t } from '../../composables/use-i18n'

const route = useRoute()
const router = useRouter()

const error = ref('')
const sceneId = ref(String(route.query.scene || ''))
const bindMode = ref(String(route.query.purpose || '') === 'bind')
const bindPlatform = ref(Number(route.query.platform || 0))
let renderScene = String(route.query.render_scene || '')
const retrying = ref(false)
const retryable = ref(false)
let retried = false
let timer: ReturnType<typeof setTimeout> | null = null
let attempts = 0
const MAX_ATTEMPTS = 180

async function retryBind() {
  if (retrying.value || !bindPlatform.value) return
  retrying.value = true
  retryable.value = false
  error.value = ''
  if (timer) clearTimeout(timer)
  try {
    const scene = await authorizeThirdParty({
      platform: bindPlatform.value,
      purpose: 'bind',
      render_scene: renderScene || 'member_bind',
    })
    window.location.replace(scene.authorize_url)
  } catch (err) {
    retrying.value = false
    const message = (err as { message?: string } | null)?.message
    error.value = message || t('auth.login.third_party.check_failed')
    retryable.value = true
  }
}

async function checkStatus() {
  if (!sceneId.value) {
    error.value = t('auth.login.third_party.invalid_scene')
    return
  }

  try {
    const result = await getThirdPartyStatus(sceneId.value)
    if (result.purpose === 'bind') {
      bindMode.value = true
      bindPlatform.value = Number(result.platform || bindPlatform.value)
    }
    if (result.status === 'success') {
      if (result.purpose === 'bind') bindMode.value = true
      if (bindMode.value) {
        // 会员中心主动绑定成功后后端不签发新登录结果，直接通知父页面刷新绑定列表
        if (result.login_result) {
          const login = result.login_result
          await applyLoginTokens(login.access_token, login.refresh_token || '')
        }
        const opener = window.opener
        if (opener && !opener.closed) {
          opener.postMessage({ type: 'third-party-auth-finished', scene_id: sceneId.value }, window.location.origin)
          window.close()
          return
        }
        await router.replace({ path: '/auth/third-party/bind', query: route.query })
        return
      }

      if (!result.login_result) {
        error.value = t('auth.login.third_party.check_failed')
        return
      }
      const login = result.login_result
      await applyLoginTokens(login.access_token, login.refresh_token || '', login.user_info as never)
      const opener = window.opener
      if (opener && !opener.closed) {
        opener.postMessage({ type: 'third-party-auth-finished', scene_id: sceneId.value }, window.location.origin)
        window.close()
        return
      }
      await router.replace('/workspace')
      return
    }

    if (result.status === 'need_bind' && result.ticket) {
      await router.replace({
        path: '/auth/third-party/bind',
        query: {
          ticket: result.ticket,
          scene: sceneId.value,
          name: result.third_party?.name || '',
          avatar: result.third_party?.avatar || '',
        },
      })
      return
    }

    if (result.status === 'expired') {
      if (bindMode.value && bindPlatform.value && !retried) {
        retried = true
        await retryBind()
        return
      }
      error.value = bindMode.value
        ? t('auth.login.third_party.expired_bind')
        : t('auth.login.third_party.expired')
      return
    }

    if (result.status === 'failed') {
      error.value = bindMode.value
        ? (result.reason || t('auth.login.third_party.failed_bind'))
        : (result.reason || t('auth.login.third_party.check_failed'))
      retryable.value = bindMode.value && !!bindPlatform.value
      return
    }
  } catch (err) {
    const message = (err as { message?: string } | null)?.message
    error.value = message || t('auth.login.third_party.check_failed')
    retryable.value = bindMode.value && !!bindPlatform.value
    return
  }

  attempts += 1
  if (attempts >= MAX_ATTEMPTS) {
    if (bindMode.value && bindPlatform.value && !retried) {
      retried = true
      await retryBind()
      return
    }
    error.value = bindMode.value
      ? t('auth.login.third_party.expired_bind')
      : t('auth.login.third_party.expired')
    return
  }
  timer = setTimeout(checkStatus, 1500)
}

async function goWorkspace() {
  await router.replace('/workspace')
}

function closeWindow() {
  const opener = window.opener
  if (opener && !opener.closed) {
    // 失败/手动关闭只通知父页面关闭窗口，不能当作授权成功
    opener.postMessage({ type: 'third-party-auth-closed' }, window.location.origin)
    window.close()
    return
  }
  void goWorkspace()
}

/**
 * 第三方回调落到本前端地址时，URL 带的是 code/state（不带 scene）。
 * 先转交后端换取 scene 状态；转交成功后用返回的 scene 继续既有轮询。
 */
async function relayThenCheck() {
  const code = String(route.query.code || '')
  const state = String(route.query.state || route.query.scene || '')

  if (code && state) {
    try {
      const result = await relayThirdPartyCallback({ code, state })
      const target = new URL(result.redirect_url, window.location.origin)
      sceneId.value = target.searchParams.get('scene') || state
      if (target.searchParams.get('purpose')) bindMode.value = target.searchParams.get('purpose') === 'bind'
      if (target.searchParams.get('platform')) bindPlatform.value = Number(target.searchParams.get('platform'))
      if (target.searchParams.get('render_scene')) renderScene = target.searchParams.get('render_scene') || ''
      await router.replace({ path: route.path, query: Object.fromEntries(target.searchParams) })
    } catch (err) {
      const message = (err as { message?: string } | null)?.message
      error.value = message || t('auth.login.third_party.check_failed')
      return
    }
  }

  await checkStatus()
}

onMounted(() => {
  void relayThenCheck()
})
onUnmounted(() => {
  if (timer) clearTimeout(timer)
})
</script>

<template>
  <div class="lk-third-callback">
    <div class="lk-third-card">
      <div v-if="!error" class="lk-third-loading">
        <div class="lk-third-spinner" />
        <h2>{{ retrying ? t('auth.login.third_party.reauthorizing') : t('auth.login.third_party.checking') }}</h2>
        <p>{{ retrying ? t('auth.login.third_party.reauthorizing_tip') : t('auth.login.third_party.checking_tip') }}</p>
      </div>
      <div v-else class="lk-third-error">
        <h2>{{ bindMode ? t('auth.login.third_party.failed_bind') : t('auth.login.third_party.failed') }}</h2>
        <p>{{ error }}</p>
        <button v-if="retryable" type="button" class="lk-third-btn primary" @click="retryBind">
          {{ t('auth.login.third_party.retry_bind') }}
        </button>
        <button type="button" class="lk-third-btn primary" @click="goWorkspace">
          {{ t('auth.login.third_party.back_home') }}
        </button>
        <button type="button" class="lk-third-btn" @click="closeWindow">
          {{ t('auth.login.third_party.close_window') }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lk-third-callback {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 70vh;
  padding: 28px;
}
.lk-third-card {
  width: 100%;
  max-width: 420px;
  padding: 40px;
  text-align: center;
  border: 1px solid var(--lk-border);
  border-radius: 16px;
  background: var(--lk-surface);
}
.lk-third-spinner {
  width: 36px;
  height: 36px;
  margin: 0 auto 20px;
  border: 3px solid var(--lk-border);
  border-top-color: var(--lk-accent);
  border-radius: 50%;
  animation: lk-third-spin 0.8s linear infinite;
}
@keyframes lk-third-spin {
  to { transform: rotate(360deg); }
}
.lk-third-loading h2,
.lk-third-error h2 {
  margin-bottom: 8px;
  color: var(--lk-text);
  font-size: 18px;
}
.lk-third-loading p,
.lk-third-error p {
  margin-bottom: 20px;
  color: var(--lk-text-muted);
  font-size: 14px;
  line-height: 1.6;
}
.lk-third-error p {
  color: #dc2626;
  word-break: break-all;
}
.lk-third-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 108px;
  height: 38px;
  margin: 0 4px;
  padding: 0 16px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
}
.lk-third-btn.primary {
  border-color: transparent;
  background: linear-gradient(135deg, var(--lk-accent), color-mix(in srgb, var(--lk-accent) 72%, #8b5cf6));
  color: #fff;
}
.lk-third-btn.primary:hover {
  filter: brightness(1.06);
}
</style>

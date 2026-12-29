<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElDialog, ElMessage, ElMessageBox } from 'element-plus'
import { Icon } from '@iconify/vue'
import { Loader2, Link2, Unlink } from 'lucide-vue-next'

import {
  authorizeThirdParty,
  checkBindQrStatus,
  generateBindQrCode,
  getThirdPartyList,
  unbindThirdParty,
  type ThirdPartyBinding,
} from '../../api/auth-third-party'
import { resolveAssetUrl } from '../../config'
import { t } from '../../composables/use-i18n'

defineOptions({ name: 'AiThirdPartyBindings' })

const bindings = ref<ThirdPartyBinding[]>([])
const visibleBindings = computed(() =>
  bindings.value.filter((item) => item.enabled === 1 && item.web_visible !== 0),
)
const loaded = ref(false)

function errorMessage(error: unknown, fallback: string): string {
  const message = (error as { msg?: string; message?: string } | null)
  return String(message?.msg || message?.message || '') || fallback
}

// ---------------- 列表 ----------------

async function loadList() {
  try {
    bindings.value = await getThirdPartyList('member_bind')
  } catch (error) {
    console.error('加载第三方绑定列表失败', error)
  } finally {
    loaded.value = true
  }
}

// ---------------- 弹窗绑定（redirect 模式，如 Gitee/GitHub/QQ） ----------------

const bindPopup = ref<Window | null>(null)
const bindSceneId = ref('')
const redirectBindingPlatform = ref(0)

async function handleRedirectBind(item: ThirdPartyBinding) {
  if (redirectBindingPlatform.value) return
  const width = 600
  const height = 560
  const left = Math.max(0, Math.floor((window.screen.width - width) / 2))
  const top = Math.max(0, Math.floor((window.screen.height - height) / 2))
  const popup = window.open(
    'about:blank',
    'third-party-bind',
    `width=${width},height=${height},left=${left},top=${top},resizable=yes,scrollbars=yes`,
  )
  if (!popup) {
    ElMessage.warning(t('auth.login.third_party_popup_blocked'))
    return
  }
  bindPopup.value = popup
  redirectBindingPlatform.value = item.platform

  popup.document.open()
  popup.document.write(
    `<p style="font-family:sans-serif;text-align:center;padding-top:80px">${t('auth.login.member_bind.redirecting')}</p>`,
  )
  popup.document.close()
  popup.focus()
  try {
    const scene = await authorizeThirdParty({
      platform: item.platform,
      purpose: 'bind',
      render_scene: 'member_bind',
    })
    bindSceneId.value = scene.scene_id
    popup.location.replace(scene.authorize_url)
    popup.focus()
  } catch (error) {
    popup.close()
    bindPopup.value = null
    bindSceneId.value = ''
    redirectBindingPlatform.value = 0
    ElMessage.error(errorMessage(error, t('auth.login.member_bind.bind_failed')))
  }
}

function handleAuthMessage(event: MessageEvent) {
  if (event.origin !== window.location.origin) return
  const data = event.data as { type?: string; scene_id?: string } | null
  if (!data?.type) return

  const fromCurrentPopup = !!bindPopup.value && !bindPopup.value.closed && event.source === bindPopup.value
  const fromCurrentScene = !!bindSceneId.value && data.scene_id === bindSceneId.value
  if (!fromCurrentPopup && !fromCurrentScene) return

  if (data.type === 'third-party-auth-finished') {
    bindPopup.value = null
    bindSceneId.value = ''
    redirectBindingPlatform.value = 0
    ElMessage.success(t('auth.login.third_party.bind_success'))
    void loadList()
    return
  }
  if (data.type === 'third-party-auth-closed') {
    bindPopup.value = null
    bindSceneId.value = ''
    redirectBindingPlatform.value = 0
  }
}

// ---------------- 扫码绑定（qr 模式，如微信 PC 扫码） ----------------

const qrDialogVisible = ref(false)
const qrLoading = ref(false)
const qrExpired = ref(false)
const qrSuccess = ref(false)
const qrCode = ref('')
const qrMessage = ref('')
const qrProgress = ref(0)
const currentBindItem = ref<ThirdPartyBinding | null>(null)
const currentSceneId = ref('')
let qrTimer: ReturnType<typeof setInterval> | null = null

async function handleQrBind(item: ThirdPartyBinding) {
  currentBindItem.value = item
  await generateQr()
}

async function generateQr() {
  if (!currentBindItem.value) return

  stopPolling()
  qrDialogVisible.value = true
  qrLoading.value = true
  qrExpired.value = false
  qrSuccess.value = false
  qrCode.value = ''
  qrMessage.value = ''
  qrProgress.value = 0

  try {
    const result = await generateBindQrCode(currentBindItem.value.platform, 'member_bind')
    currentSceneId.value = result.scene_id
    qrCode.value = resolveQrImage(result.qr_code)
    qrLoading.value = false
    startPolling()
  } catch (error) {
    qrLoading.value = false
    qrExpired.value = true
    qrMessage.value = errorMessage(error, t('auth.login.member_bind.qr_generate_failed'))
  }
}

function resolveQrImage(raw: string): string {
  return /^https?:\/\//i.test(raw) || raw.startsWith('data:') ? raw : resolveAssetUrl(raw)
}

function startPolling() {
  stopPolling()
  qrTimer = setInterval(async () => {
    if (!currentSceneId.value) return
    try {
      const result = await checkBindQrStatus(currentSceneId.value)
      if (result.status === 'success') {
        qrSuccess.value = true
        qrProgress.value = 100
        stopPolling()
        await loadList()
      } else if (result.status === 'pending') {
        qrProgress.value = Math.min(qrProgress.value + 10, 90)
      } else if (result.status === 'need_bind') {
        qrExpired.value = true
        qrMessage.value = t('auth.login.member_bind.need_bind_tip')
        stopPolling()
      } else if (result.status === 'expired' || result.status === 'failed') {
        qrExpired.value = true
        qrMessage.value = result.reason || t('auth.login.member_bind.qr_expired')
        stopPolling()
      }
    } catch (error) {
      qrExpired.value = true
      qrMessage.value = errorMessage(error, t('auth.login.member_bind.qr_expired'))
      stopPolling()
    }
  }, 2000)
}

function stopPolling() {
  if (qrTimer) {
    clearInterval(qrTimer)
    qrTimer = null
  }
}

function closeQrDialog() {
  stopPolling()
  qrDialogVisible.value = false
}

// ---------------- 操作入口与解绑 ----------------

function handleBind(item: ThirdPartyBinding) {
  if (item.bind_mode === 'redirect') {
    void handleRedirectBind(item)
    return
  }
  void handleQrBind(item)
}

async function handleUnbind(item: ThirdPartyBinding) {
  try {
    await ElMessageBox.confirm(
      t('auth.login.member_bind.confirm_unbind', { name: item.title || item.name }),
      t('auth.login.member_bind.confirm_unbind_title'),
      {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'warning',
      },
    )
  } catch {
    return
  }

  try {
    await unbindThirdParty(item.platform)
    ElMessage.success(t('auth.login.member_bind.unbind_success'))
    await loadList()
  } catch (error) {
    ElMessage.error(errorMessage(error, t('auth.login.member_bind.unbind_failed')))
  }
}

onMounted(() => {
  void loadList()
  window.addEventListener('message', handleAuthMessage)
})
onUnmounted(() => {
  stopPolling()
  window.removeEventListener('message', handleAuthMessage)
})
</script>

<template>
  <section class="lk-card">
    <div class="lk-card-head">
      <span class="lk-card-icon blue"><Link2 :size="17" /></span>
      <div>
        <h2>{{ t('auth.login.member_bind.title') }}</h2>
        <p>{{ t('auth.login.member_bind.desc') }}</p>
      </div>
      <span v-if="!loaded" class="lk-card-loading"><Loader2 :size="14" class="lk-spin" />{{ t('common.loading') }}</span>
    </div>

    <div v-if="loaded && !visibleBindings.length" class="lk-bindings-empty">
      {{ t('auth.login.member_bind.empty') }}
    </div>

    <div v-else class="lk-bindings-list">
      <div
        v-for="item in visibleBindings"
        :key="item.platform"
        class="lk-binding-row"
      >
        <span class="lk-binding-icon" :style="{ background: item.color || '#909399' }">
          <Icon :icon="item.icon || 'ri:links-fill'" :width="16" :height="16" color="#fff" />
        </span>
        <div class="lk-binding-main">
          <strong>{{ item.title || item.name }}</strong>
          <span v-if="item.binded">
            <img v-if="item.info?.avatar" :src="item.info.avatar" alt="" class="lk-binding-avatar">
            {{ item.info?.account || '-' }} · {{ item.bind_time }}
          </span>
          <span v-else>{{ t('auth.login.member_bind.not_bound') }}</span>
        </div>
        <span class="lk-binding-tag" :class="item.binded ? 'ok' : 'warn'">
          {{ item.binded ? t('auth.login.member_bind.bound') : t('auth.login.member_bind.not_bound_tag') }}
        </span>
        <button
          v-if="item.binded"
          type="button"
          class="lk-binding-btn danger"
          @click="handleUnbind(item)"
        >
          <Unlink :size="14" />
          <span>{{ t('auth.login.member_bind.unbind') }}</span>
        </button>
        <span v-else-if="item.web_visible === 0" class="lk-binding-unsupported">
          {{ t('auth.login.member_bind.unsupported') }}
        </span>
        <button
          v-else
          type="button"
          class="lk-binding-btn primary"
          :disabled="item.enabled !== 1 || redirectBindingPlatform === item.platform"
          @click="handleBind(item)"
        >
          <Loader2 v-if="redirectBindingPlatform === item.platform" :size="14" class="lk-spin" />
          <Link2 v-else :size="14" />
          <span>{{ t('auth.login.member_bind.bind') }}</span>
        </button>
      </div>
    </div>

    <ElDialog
      v-model="qrDialogVisible"
      :title="t('auth.login.member_bind.qr_bind_title', { name: String(currentBindItem?.title || currentBindItem?.name || '') })"
      width="420px"
      center
      append-to-body
      @close="closeQrDialog"
    >
      <div class="lk-qr-dialog">
        <div v-if="qrLoading" class="lk-qr-state">
          <Loader2 :size="26" class="lk-spin" />
          <p>{{ t('auth.login.member_bind.qr_generating') }}</p>
        </div>
        <div v-else-if="qrExpired" class="lk-qr-state">
          <p class="lk-qr-error">{{ qrMessage || t('auth.login.member_bind.qr_expired') }}</p>
          <button type="button" class="lk-qr-btn primary" @click="generateQr">
            {{ t('auth.login.member_bind.qr_regenerate') }}
          </button>
        </div>
        <div v-else-if="qrSuccess" class="lk-qr-state">
          <p class="lk-qr-ok">{{ t('auth.login.member_bind.qr_success') }}</p>
          <button type="button" class="lk-qr-btn primary" @click="closeQrDialog">
            {{ t('common.confirm') }}
          </button>
        </div>
        <div v-else class="lk-qr-state">
          <img :src="qrCode" alt="" class="lk-qr-image">
          <p class="lk-qr-tip">{{ t('auth.login.member_bind.qr_tip', { name: String(currentBindItem?.name || '') }) }}</p>
          <div class="lk-qr-progress"><i :style="{ width: `${qrProgress}%` }" /></div>
        </div>
      </div>
    </ElDialog>
  </section>
</template>

<style scoped>
.lk-card {
  padding: 22px 24px 24px;
  border: 1px solid var(--lk-border);
  border-radius: 18px;
  background: var(--lk-surface);
  box-shadow: 0 2px 10px rgb(15 23 42 / 3%);
}
.lk-card-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  margin-bottom: 20px;
}
.lk-card-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  flex: none;
  border-radius: 11px;
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
}
.lk-card-icon.blue {
  background: rgb(37 99 235 / 11%);
  color: #2563eb;
}
.lk-card-head h2 {
  margin: 0;
  color: var(--lk-text);
  font-size: 15px;
  font-weight: 650;
}
.lk-card-head p {
  margin: 4px 0 0;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-card-loading {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-left: auto;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-bindings-empty {
  padding: 26px 0;
  color: var(--lk-text-muted);
  font-size: 13px;
  text-align: center;
}
.lk-bindings-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.lk-binding-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface-alt);
}
.lk-binding-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: none;
  border-radius: 50%;
}
.lk-binding-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}
.lk-binding-main strong {
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
}
.lk-binding-main span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-binding-avatar {
  width: 18px;
  height: 18px;
  flex: none;
  border-radius: 50%;
}
.lk-binding-tag {
  flex: none;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
}
.lk-binding-tag.ok {
  background: rgb(16 185 129 / 13%);
  color: #059669;
}
.lk-binding-tag.warn {
  background: rgb(245 158 11 / 14%);
  color: #d97706;
}
.lk-binding-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 30px;
  flex: none;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
}
.lk-binding-btn.primary {
  border-color: transparent;
  background: var(--lk-accent);
  color: #fff;
}
.lk-binding-btn.primary:not(:disabled):hover {
  filter: brightness(1.08);
}
.lk-binding-btn.danger {
  border-color: rgb(220 38 38 / 35%);
  background: rgb(220 38 38 / 8%);
  color: #dc2626;
}
.lk-binding-btn.danger:hover {
  background: rgb(220 38 38 / 15%);
}
.lk-binding-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.lk-binding-unsupported {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-qr-dialog {
  padding: 8px 0 4px;
  text-align: center;
}
.lk-qr-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}
.lk-qr-state p {
  margin: 0;
  color: var(--lk-text-soft);
  font-size: 13px;
}
.lk-qr-error {
  color: #dc2626 !important;
}
.lk-qr-ok {
  color: #059669 !important;
}
.lk-qr-image {
  width: 200px;
  height: 200px;
  padding: 10px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: #fff;
}
.lk-qr-tip {
  font-size: 12px !important;
}
.lk-qr-progress {
  width: 200px;
  height: 4px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--lk-border);
}
.lk-qr-progress i {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--lk-accent);
  transition: width 0.4s;
}
.lk-qr-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 34px;
  padding: 0 18px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 600;
}
.lk-qr-btn.primary {
  border-color: transparent;
  background: var(--lk-accent);
  color: #fff;
}
.lk-spin {
  animation: lk-bindings-spin 0.9s linear infinite;
}
@keyframes lk-bindings-spin {
  to { transform: rotate(360deg); }
}
</style>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  ArrowLeft,
  LogOut,
  Palette,
  Sparkles,
  UserRound,
} from 'lucide-vue-next'
import { resolveAssetUrl } from '../config'
import { brand } from '../stores/brand'
import { logout, session } from '../stores/session'
import { t } from '../composables/use-i18n'

defineProps<{
  title: string
  subtitle?: string
}>()

const route = useRoute()
const router = useRouter()

const displayName = computed(() => String(session.user?.nickname || session.user?.username || t('setting.default_user')))
const displayAvatar = computed(() => resolveAssetUrl(String(session.user?.avatar || '')))
const userInitial = computed(() => (displayName.value || brand.name.slice(0, 1)).slice(0, 1))

const navItems = computed(() => [
  { path: '/profile', label: t('setting.profile'), icon: UserRound },
  { path: '/appearance', label: t('setting.appearance'), icon: Palette },
])

function go(path: string) {
  if (route.path !== path) void router.push(path)
}

async function onLogout() {
  try {
    await ElMessageBox.confirm(t('setting.logout_confirm'), t('setting.logout'), {
      type: 'warning',
      confirmButtonText: t('setting.logout'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  await logout()
  ElMessage.success(t('setting.logged_out'))
  void router.replace('/login')
}
</script>

<template>
  <div class="lk-ss">
    <aside class="lk-ss-side">
      <div class="lk-ss-brand">
        <span class="lk-ss-logo">
          <img v-if="brand.logo" class="lk-brand-logo-img" :src="brand.logo" alt="" />
          <Sparkles v-else :size="17" />
        </span>
        <div class="lk-ss-brand-text">
          <strong>{{ brand.name }}</strong>
          <em>{{ t('setting.account_and_prefs') }}</em>
        </div>
      </div>

      <button type="button" class="lk-ss-back" @click="go('/workspace')">
        <ArrowLeft :size="15" />
        <span>{{ t('setting.back_to_workbench') }}</span>
      </button>

      <nav class="lk-ss-nav">
        <button
          v-for="item in navItems"
          :key="item.path"
          type="button"
          class="lk-ss-nav-item"
          :class="{ active: route.path === item.path }"
          @click="go(item.path)"
        >
          <component :is="item.icon" :size="16" />
          <span>{{ item.label }}</span>
        </button>
      </nav>

      <div class="lk-ss-foot">
        <div class="lk-ss-user">
          <span class="lk-ss-avatar">
            <img v-if="displayAvatar" :src="displayAvatar" alt="" >
            <template v-else>{{ userInitial }}</template>
          </span>
          <div class="lk-ss-user-info">
            <strong>{{ displayName }}</strong>
            <em>{{ session.user?.username || t('setting.ai_account') }}</em>
          </div>
          <button type="button" class="lk-ss-logout" :title="t('setting.logout')" @click="onLogout">
            <LogOut :size="15" />
          </button>
        </div>
      </div>
    </aside>

    <main class="lk-ss-main">
      <div class="lk-ss-main-inner">
        <header class="lk-ss-head">
          <h1>{{ title }}</h1>
          <p v-if="subtitle">{{ subtitle }}</p>
        </header>
        <div class="lk-ss-body">
          <slot />
        </div>
      </div>
    </main>
  </div>
</template>

<style scoped>
.lk-ss {
  display: flex;
  height: 100vh;
  overflow: hidden;
  background: var(--lk-bg);
  color: var(--lk-text);
}
.lk-ss-side {
  display: flex;
  width: 248px;
  flex: none;
  flex-direction: column;
  gap: 8px;
  padding: 16px 12px 14px;
  border-right: 1px solid var(--lk-border);
  background: var(--lk-sidebar-bg);
  box-sizing: border-box;
}
.lk-ss-brand {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 2px 6px 8px;
}
.lk-ss-logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  background: linear-gradient(135deg, var(--lk-accent), color-mix(in srgb, var(--lk-accent) 62%, #a855f7));
  color: #fff;
  box-shadow: 0 4px 12px color-mix(in srgb, var(--lk-accent) 30%, transparent);
}
.lk-ss-logo:has(.lk-brand-logo-img) {
  background: transparent;
  box-shadow: none;
}
.lk-ss-brand-text {
  display: flex;
  flex-direction: column;
  line-height: 1.2;
}
.lk-ss-brand-text strong {
  color: var(--lk-text);
  font-size: 15px;
  font-weight: 700;
}
.lk-ss-brand-text em {
  margin-top: 2px;
  color: var(--lk-text-muted);
  font-size: 10.5px;
  font-style: normal;
}
.lk-ss-back {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  transition: border-color 0.15s, color 0.15s;
}
.lk-ss-back:hover {
  border-color: color-mix(in srgb, var(--lk-accent) 40%, var(--lk-border));
  color: var(--lk-accent);
}
.lk-ss-nav {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin-top: 10px;
}
.lk-ss-nav-item {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 38px;
  padding: 0 11px;
  border: none;
  border-radius: 10px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  text-align: left;
  transition: background-color 0.15s, color 0.15s;
}
.lk-ss-nav-item:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-ss-nav-item.active {
  background: color-mix(in srgb, var(--lk-accent) 11%, transparent);
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-ss-foot {
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid var(--lk-border);
}
.lk-ss-user {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 4px;
}
.lk-ss-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  background: linear-gradient(135deg, var(--lk-accent), #0ea5e9);
  color: #fff;
  font-size: 12px;
  font-weight: 600;
}
.lk-ss-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.lk-ss-user-info {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  line-height: 1.25;
}
.lk-ss-user-info strong {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 12.5px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-ss-user-info em {
  margin-top: 2px;
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 10.5px;
  font-style: normal;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-ss-logout {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: none;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-ss-logout:hover {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-ss-main {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
}
.lk-ss-main-inner {
  width: 100%;
  max-width: 820px;
  margin: 0 auto;
  padding: 38px 36px 60px;
  box-sizing: border-box;
}
.lk-ss-head h1 {
  margin: 0;
  color: var(--lk-text);
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.4px;
}
.lk-ss-head p {
  margin: 8px 0 0;
  color: var(--lk-text-muted);
  font-size: 13px;
  line-height: 1.6;
}
.lk-ss-body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  margin-top: 24px;
}
@media (max-width: 800px) {
  .lk-ss-side {
    width: 72px;
    padding: 12px 8px;
  }
  .lk-ss-brand-text,
  .lk-ss-back span,
  .lk-ss-nav-item span,
  .lk-ss-user-info {
    display: none;
  }
  .lk-ss-brand,
  .lk-ss-back,
  .lk-ss-nav-item {
    justify-content: center;
    padding: 0;
  }
  .lk-ss-user {
    justify-content: center;
  }
  .lk-ss-main-inner {
    padding: 24px 18px 48px;
  }
}
</style>

<script setup lang="ts">
import { computed } from 'vue'
import { ElMessage } from 'element-plus'
import {
  Check,
  Monitor,
  Moon,
  Palette,
  PanelLeft,
  PanelLeftClose,
  RotateCcw,
  Sun,
} from 'lucide-vue-next'
import SettingsShell from '../../components/settings-shell.vue'
import {
  ACCENT_OPTIONS,
  appearance,
  DEFAULT_APPEARANCE,
  resetAppearance,
  saveSidebarMode,
} from '../../stores/appearance'
import type { AppearanceSidebarMode } from '../../stores/appearance'
import { locale, setLocale, t } from '../../composables/use-i18n'
import type { Locale } from '../../composables/use-i18n'

defineOptions({ name: 'AiAppearance' })

function changeLocale(next: Locale) {
  setLocale(next)
  ElMessage.success(t('setting.saved'))
}

const languageOptions = computed(() => [
  { key: 'zh-CN' as Locale, label: t('setting.language_zh') },
  { key: 'en-US' as Locale, label: t('setting.language_en') },
])

const themeOptions = computed(() => [
  { key: 'light' as const, label: t('setting.light'), desc: t('setting.light_desc'), icon: Sun },
  { key: 'dark' as const, label: t('setting.dark'), desc: t('setting.dark_desc'), icon: Moon },
  { key: 'system' as const, label: t('setting.system'), desc: t('setting.system_desc'), icon: Monitor },
])

const sidebarOptions = computed(() => [
  { key: 'collapsed' as const, label: t('setting.sidebar_collapsed'), desc: t('setting.sidebar_collapsed_desc'), icon: PanelLeftClose },
  { key: 'hidden' as const, label: t('setting.sidebar_hidden'), desc: t('setting.sidebar_hidden_desc'), icon: PanelLeft },
])

const isDefault = computed(() => (
  appearance.theme === DEFAULT_APPEARANCE.theme
  && appearance.accent === DEFAULT_APPEARANCE.accent
  && appearance.sidebarMode === DEFAULT_APPEARANCE.sidebarMode
))

function setTheme(theme: 'light' | 'dark' | 'system') {
  appearance.theme = theme
}

function setAccent(accent: typeof appearance.accent) {
  appearance.accent = accent
}

function setSidebarMode(mode: AppearanceSidebarMode) {
  appearance.sidebarMode = mode
  // 同步运行时形态，避免旧的展开态在刷新后覆盖外观设置的选择
  saveSidebarMode(mode)
}

function onReset() {
  resetAppearance()
  // 清理运行时形态，否则旧的 expanded 会在刷新后覆盖默认基态
  saveSidebarMode(DEFAULT_APPEARANCE.sidebarMode)
  ElMessage.success(t('setting.reset_default'))
}
</script>

<template>
  <SettingsShell :title="t('setting.appearance')" :subtitle="t('setting.appearance_desc')">
    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon"><Palette :size="17" /></span>
        <div>
          <h2>{{ t('setting.language') }}</h2>
          <p>{{ t('setting.language_desc') }}</p>
        </div>
      </div>
      <div class="lk-sidebar-mode-grid">
        <button
          v-for="item in languageOptions"
          :key="item.key"
          type="button"
          class="lk-sidebar-mode-card"
          :class="{ active: locale === item.key }"
          @click="changeLocale(item.key)"
        >
          <span class="lk-sidebar-mode-icon"><Check v-if="locale === item.key" :size="15" /></span>
          <span class="lk-sidebar-mode-meta">
            <strong>{{ item.label }}</strong>
          </span>
        </button>
      </div>
    </section>

    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon"><Sun :size="17" /></span>
        <div>
          <h2>{{ t('setting.theme') }}</h2>
          <p>{{ t('setting.theme_desc') }}</p>
        </div>
      </div>

      <div class="lk-theme-grid">
        <button
          v-for="item in themeOptions"
          :key="item.key"
          type="button"
          class="lk-theme-card"
          :class="{ active: appearance.theme === item.key }"
          @click="setTheme(item.key)"
        >
          <div class="lk-theme-preview" :class="`preview-${item.key}`">
            <div class="lk-preview-side">
              <i /><i /><i />
            </div>
            <div class="lk-preview-main">
              <span class="lk-preview-bar" />
              <span class="lk-preview-line w70" />
              <span class="lk-preview-line w52" />
              <span class="lk-preview-block" />
            </div>
            <span v-if="appearance.theme === item.key" class="lk-theme-check"><Check :size="12" /></span>
          </div>
          <div class="lk-theme-meta">
            <span class="lk-theme-label">
              <component :is="item.icon" :size="15" />
              <strong>{{ item.label }}</strong>
              <em>{{ item.desc }}</em>
            </span>
          </div>
        </button>
      </div>
    </section>

    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon violet"><Palette :size="17" /></span>
        <div>
          <h2>{{ t('setting.accent_label') }}</h2>
          <p>{{ t('setting.accent_desc') }}</p>
        </div>
      </div>

      <div class="lk-accent-row">
        <button
          v-for="item in ACCENT_OPTIONS"
          :key="item.key"
          type="button"
          class="lk-accent-item"
          :class="{ active: appearance.accent === item.key }"
          :title="t('setting.accent.' + item.key)"
          @click="setAccent(item.key)"
        >
          <span class="lk-accent-dot" :style="{ background: item.color }">
            <Check v-if="appearance.accent === item.key" :size="14" />
          </span>
          <span class="lk-accent-name">{{ t('setting.accent.' + item.key) }}</span>
        </button>
      </div>
    </section>

    <section class="lk-card">
      <div class="lk-card-head">
        <span class="lk-card-icon blue"><PanelLeft :size="17" /></span>
        <div>
          <h2>{{ t('setting.sidebar') }}</h2>
          <p>{{ t('setting.sidebar_desc') }}</p>
        </div>
      </div>

      <div class="lk-sidebar-mode-grid">
        <button
          v-for="item in sidebarOptions"
          :key="item.key"
          type="button"
          class="lk-sidebar-mode-card"
          :class="{ active: appearance.sidebarMode === item.key }"
          @click="setSidebarMode(item.key)"
        >
          <span class="lk-sidebar-mode-icon"><component :is="item.icon" :size="18" /></span>
          <strong>{{ item.label }}</strong>
          <em>{{ item.desc }}</em>
          <span v-if="appearance.sidebarMode === item.key" class="lk-sidebar-mode-check"><Check :size="12" /></span>
        </button>
      </div>
    </section>

    <div class="lk-appearance-foot">
      <span class="lk-appearance-note">{{ t('setting.auto_saved') }}</span>
      <button type="button" class="lk-reset-btn" :disabled="isDefault" @click="onReset">
        <RotateCcw :size="14" />
        <span>{{ t('setting.reset_default') }}</span>
      </button>
    </div>
  </SettingsShell>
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
.lk-card-icon.violet {
  background: rgb(139 92 246 / 12%);
  color: #8b5cf6;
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
.lk-theme-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}
.lk-theme-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 10px;
  border: 1.5px solid var(--lk-border);
  border-radius: 16px;
  background: var(--lk-surface);
  color: inherit;
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
}
.lk-theme-card:hover {
  border-color: color-mix(in srgb, var(--lk-accent) 40%, var(--lk-border));
  transform: translateY(-1px);
}
.lk-theme-card.active {
  border-color: var(--lk-accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--lk-accent) 12%, transparent);
}
.lk-theme-preview {
  position: relative;
  display: flex;
  height: 112px;
  overflow: hidden;
  border: 1px solid rgb(15 23 42 / 8%);
  border-radius: 11px;
  background: #f7f8fa;
}
.lk-theme-preview.preview-dark {
  border-color: rgb(255 255 255 / 10%);
  background: #141722;
}
.lk-theme-preview.preview-system {
  background: linear-gradient(110deg, #f7f8fa 0 50%, #141722 50% 100%);
}
.lk-preview-side {
  display: flex;
  width: 28%;
  flex-direction: column;
  gap: 5px;
  padding: 9px 6px;
  background: rgb(100 116 139 / 10%);
}
.preview-dark .lk-preview-side {
  background: rgb(255 255 255 / 6%);
}
.lk-preview-side i {
  display: block;
  height: 5px;
  border-radius: 4px;
  background: rgb(100 116 139 / 28%);
}
.lk-preview-side i:first-child {
  width: 70%;
  background: var(--lk-accent);
}
.preview-dark .lk-preview-side i {
  background: rgb(255 255 255 / 16%);
}
.preview-dark .lk-preview-side i:first-child {
  background: var(--lk-accent);
}
.lk-preview-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 6px;
  padding: 10px 9px;
}
.lk-preview-bar {
  display: block;
  height: 6px;
  width: 46%;
  margin-bottom: 2px;
  border-radius: 4px;
  background: rgb(100 116 139 / 24%);
}
.lk-preview-line {
  display: block;
  height: 5px;
  border-radius: 4px;
  background: rgb(100 116 139 / 18%);
}
.lk-preview-line.w70 { width: 70%; }
.lk-preview-line.w52 { width: 52%; }
.lk-preview-block {
  display: block;
  flex: 1;
  margin-top: 2px;
  border-radius: 6px;
  background: rgb(255 255 255 / 75%);
  box-shadow: inset 0 0 0 1px rgb(15 23 42 / 6%);
}
.preview-dark .lk-preview-bar,
.preview-dark .lk-preview-line {
  background: rgb(255 255 255 / 16%);
}
.preview-dark .lk-preview-block {
  background: #1e2230;
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 6%);
}
.preview-system .lk-preview-main {
  border-left: 1px solid rgb(100 116 139 / 18%);
}
.preview-system .lk-preview-block {
  background: linear-gradient(110deg, #ffffff 0 50%, #1e2230 50% 100%);
}
.lk-theme-check {
  position: absolute;
  top: 7px;
  right: 7px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: var(--lk-accent);
  color: #fff;
  box-shadow: 0 2px 8px color-mix(in srgb, var(--lk-accent) 40%, transparent);
}
.lk-theme-meta {
  padding: 0 2px 2px;
}
.lk-theme-label {
  display: grid;
  grid-template-columns: auto 1fr;
  align-items: center;
  column-gap: 6px;
  color: var(--lk-text-soft);
}
.lk-theme-label strong {
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
}
.lk-theme-label em {
  grid-column: 1 / -1;
  margin-top: 3px;
  color: var(--lk-text-muted);
  font-size: 11.5px;
  font-style: normal;
}
.lk-accent-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
.lk-accent-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px 7px 8px;
  border: 1.5px solid var(--lk-border);
  border-radius: 999px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  transition: border-color 0.15s, background-color 0.15s;
}
.lk-accent-item:hover {
  border-color: var(--lk-text-muted);
}
.lk-accent-item.active {
  border-color: var(--lk-accent);
  background: color-mix(in srgb, var(--lk-accent) 7%, var(--lk-surface));
  color: var(--lk-text);
  font-weight: 600;
}
.lk-accent-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  color: #fff;
}
.lk-sidebar-mode-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 12px;
}
.lk-sidebar-mode-card {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 16px;
  border: 1px solid var(--lk-border);
  border-radius: 13px;
  background: var(--lk-surface-alt);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s, background-color 0.15s;
}
.lk-sidebar-mode-card:hover {
  border-color: color-mix(in srgb, var(--lk-accent) 45%, var(--lk-border));
}
.lk-sidebar-mode-card.active {
  border-color: var(--lk-accent);
  background: color-mix(in srgb, var(--lk-accent) 7%, var(--lk-surface));
}
.lk-sidebar-mode-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  margin-bottom: 2px;
  border-radius: 10px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
}
.lk-sidebar-mode-card.active .lk-sidebar-mode-icon {
  background: var(--lk-accent);
  color: #fff;
}
.lk-sidebar-mode-card strong {
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
}
.lk-sidebar-mode-card em {
  color: var(--lk-text-muted);
  font-size: 11.5px;
  font-style: normal;
  line-height: 1.5;
}
.lk-sidebar-mode-check {
  position: absolute;
  top: 12px;
  right: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--lk-accent);
  color: #fff;
}
.lk-appearance-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 2px 4px;
}
.lk-appearance-note {
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-reset-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 13px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  transition: border-color 0.15s, color 0.15s;
}
.lk-reset-btn:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--lk-accent) 40%, var(--lk-border));
  color: var(--lk-accent);
}
.lk-reset-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
@media (max-width: 720px) {
  .lk-theme-grid {
    grid-template-columns: 1fr;
  }
}
</style>

<script setup lang="ts">
import type { CSSProperties } from 'vue'
import WorkbenchPreview from './workbench-preview.vue'
import { t } from '../composables/use-i18n'

defineOptions({ name: 'WorkbenchMain' })

withDefaults(defineProps<{
  view: string
  pageScroll?: boolean
  clientOutdated?: boolean
  showResizeHandle?: boolean
  showPreview?: boolean
  previewFullscreen?: boolean
  previewPanelStyle?: CSSProperties
  previewBindings?: any
  previewEvents?: Record<string, any>
}>(), {
  pageScroll: false,
  clientOutdated: false,
  showResizeHandle: false,
  showPreview: false,
  previewFullscreen: false,
})

const emit = defineEmits<{
  'open-client-download': []
  'resize-start': [event: MouseEvent]
  'reset-preview-width': []
}>()
</script>

<template>
  <main class="lk-main" :data-view="view">
    <div class="lk-body" :class="{ 'page-scroll': pageScroll }">
      <div class="lk-content-col">
        <header class="lk-topbar">
          <div class="lk-topbar-left"><slot name="topbar-left" /></div>
          <div class="lk-topbar-right"><slot name="topbar-right" /></div>
        </header>

        <div v-if="clientOutdated" class="lk-outdated-banner">
          <span>{{ t('setting.client_outdated') }}</span>
          <button type="button" @click="emit('open-client-download')">{{ t('setting.download_now') }}</button>
        </div>

        <div v-if="$slots['page-tabs']" class="lk-page-tabs">
          <slot name="page-tabs" />
        </div>

        <div class="lk-content">
          <slot />
        </div>
      </div>

      <div
        v-if="showResizeHandle"
        class="lk-resize-handle"
        :title="t('menu.resize_panel')"
        @mousedown="emit('resize-start', $event)"
        @dblclick="emit('reset-preview-width')"
      />

      <aside
        v-show="showPreview"
        class="lk-panel"
        :class="{ fullscreen: previewFullscreen }"
        :style="previewPanelStyle"
      >
        <slot name="preview">
          <WorkbenchPreview v-if="previewBindings" v-bind="previewBindings" v-on="previewEvents || {}" />
        </slot>
      </aside>
    </div>
  </main>
</template>

<style>
.lk-main {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  overflow: hidden;
}
.lk-content-col {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
}
.lk-topbar {
  position: relative;
  z-index: 30;
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  height: 46px;
  padding: 0 16px;
  background: transparent;
  box-sizing: border-box;
}
.lk-topbar-left,
.lk-topbar-right {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.lk-outdated-banner {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 7px 18px;
  background: #fffbeb;
  border-bottom: 1px solid #fde68a;
  color: #b45309;
  font-size: 12px;
}
.lk-outdated-banner button {
  border: none;
  background: transparent;
  color: #6366f1;
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
}
.lk-body {
  display: flex;
  min-height: 0;
  flex: 1;
  overflow: visible;
}
/* 页面级滚动：内容列自身滚动，滚动条贴窗口右缘；顶栏固定不随内容滚（聊天视图除外） */
.lk-body.page-scroll .lk-content-col {
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
}
.lk-body.page-scroll .lk-topbar {
  position: sticky;
  top: 0;
  z-index: 30;
  background: var(--lk-bg);
}
.lk-body.page-scroll .lk-content {
  display: block;
  overflow: visible;
}
.lk-body.page-scroll .lk-home,
.lk-body.page-scroll .lk-files,
.lk-body.page-scroll .lk-tasks,
.lk-body.page-scroll .lk-discover {
  height: auto;
  min-height: calc(100vh - 46px);
  overflow: visible;
}
.lk-body.page-scroll .lk-page-state {
  min-height: calc(100vh - 46px);
}
.lk-content {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  overflow: hidden;
}
.lk-content > * {
  min-height: 0;
  flex: 1;
}
.lk-page-tabs {
  flex: none;
  padding: 0 28px 12px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-bg);
}
.lk-resize-handle {
  position: relative;
  z-index: 6;
  width: 6px;
  flex: none;
  margin: 0 -3px;
  cursor: col-resize;
  background: transparent;
  transition: background-color 0.15s;
}
.lk-resize-handle:hover,
.lk-resize-handle:active {
  background: rgb(99 102 241 / 28%);
}
.lk-panel {
  position: relative;
  z-index: 5;
  display: flex;
  min-width: 360px;
  max-width: 62%;
  min-height: 0;
  flex: none;
  flex-direction: column;
  border-left: 1px solid var(--lk-border);
  background: var(--lk-surface);
  box-shadow: -10px 0 28px rgb(15 23 42 / 5%);
  overflow: hidden;
  box-sizing: border-box;
  animation: lk-panel-in 0.2s ease-out;
}
.lk-panel.fullscreen {
  position: absolute;
  inset: 0;
  z-index: 50;
  width: 100% !important;
  max-width: none;
  min-width: 0;
  border-left: none;
  box-shadow: none;
  background: var(--lk-bg);
  animation: lk-panel-full-in 0.18s ease-out;
}
@keyframes lk-panel-in {
  from {
    opacity: 0;
    transform: translateX(14px);
  }
  to {
    opacity: 1;
    transform: translateX(0);
  }
}
@keyframes lk-panel-full-in {
  from {
    opacity: 0;
    transform: scale(0.985);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}
@media (max-width: 1180px) {
  .lk-resize-handle {
    display: none;
  }
  .lk-panel {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 90;
    width: min(580px, 94vw) !important;
    max-width: none;
    min-width: 0;
    border-left: 1px solid var(--lk-border);
    box-shadow: -14px 0 40px rgb(15 23 42 / 18%);
  }
}
@media (max-width: 960px) {
  .lk-topbar {
    padding: 0 10px;
  }
  .lk-panel {
    inset: 0;
    width: 100% !important;
    border-left: none;
    box-shadow: none;
  }
}
@media (max-width: 640px) {
  .lk-page-tabs {
    padding: 0 14px 10px;
  }
}
</style>

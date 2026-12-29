<script setup lang="ts">
import type { AiMessage } from '../api'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { t } from '../composables/use-i18n'

defineOptions({ name: 'WorkbenchChatNav' })

const props = defineProps<{
  messages: AiMessage[]
  container: HTMLElement | null
  scrollVersion: number
  contentVersion: string
}>()

const emit = defineEmits<{
  jump: [id: string]
}>()

const expanded = ref(false)
const activeId = ref('')
const narrow = ref(false)
const maxBars = 10
let closeTimer: ReturnType<typeof setTimeout> | null = null

function openNav() {
  if (closeTimer) {
    clearTimeout(closeTimer)
    closeTimer = null
  }
  expanded.value = true
}
function scheduleClose() {
  if (closeTimer) clearTimeout(closeTimer)
  closeTimer = setTimeout(() => {
    expanded.value = false
    closeTimer = null
  }, 180)
}

const items = computed(() => {
  let seq = 0
  return props.messages
    .filter((m) => m.role === 'user')
    .map((m) => {
      seq += 1
      return {
        id: m.id,
        seq,
        preview: String(m.content || '').replace(/\s+/g, ' ').trim() || t('chat.nav_empty'),
      }
    })
})

const visible = computed(() => items.value.length >= 2 && !narrow.value)

const activeIndex = computed(() => {
  const idx = items.value.findIndex((i) => i.id === activeId.value)
  return idx >= 0 ? idx : Math.max(0, items.value.length - 1)
})

const visibleItems = computed(() => {
  const all = items.value
  if (all.length <= maxBars) return all
  const start = Math.max(0, Math.min(all.length - maxBars, activeIndex.value - Math.floor(maxBars / 2)))
  return all.slice(start, start + maxBars)
})

function updateActive() {
  const el = props.container
  if (!el || !items.value.length) return
  const nodes = [...el.querySelectorAll<HTMLElement>('[data-msg-id]')]
  const containerTop = el.getBoundingClientRect().top
  let current = ''
  for (const node of nodes) {
    if (node.dataset.role !== 'user') continue
    if (node.getBoundingClientRect().top - containerTop <= 140) {
      current = node.dataset.msgId || ''
    }
  }
  activeId.value = current || items.value[0].id
}

let boundContainer: HTMLElement | null = null
let resizeObserver: ResizeObserver | null = null
let mediaQuery: MediaQueryList | null = null

function bindContainer() {
  const el = props.container
  if (el === boundContainer) return
  unbindContainer()
  boundContainer = el
  if (!el) return
  el.addEventListener('scroll', updateActive, { passive: true })
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => updateActive())
    resizeObserver.observe(el)
    if (el.firstElementChild) resizeObserver.observe(el.firstElementChild)
  }
  updateActive()
}

function unbindContainer() {
  boundContainer?.removeEventListener('scroll', updateActive)
  resizeObserver?.disconnect()
  resizeObserver = null
  boundContainer = null
}

function onMediaChange(event: MediaQueryListEvent) {
  narrow.value = event.matches
}

watch(() => props.container, () => bindContainer())
watch(() => props.scrollVersion, () => updateActive())
watch(
  () => props.contentVersion,
  async () => {
    await Promise.resolve()
    updateActive()
  },
)

onMounted(() => {
  if (typeof window !== 'undefined' && window.matchMedia) {
    mediaQuery = window.matchMedia('(max-width: 767px)')
    narrow.value = mediaQuery.matches
    mediaQuery.addEventListener('change', onMediaChange)
  }
  bindContainer()
})

onBeforeUnmount(() => {
  unbindContainer()
  mediaQuery?.removeEventListener('change', onMediaChange)
  if (closeTimer) clearTimeout(closeTimer)
})

function select(id: string) {
  activeId.value = id
  emit('jump', id)
  expanded.value = false
}
</script>

<template>
  <div
    v-if="visible"
    class="lk-chat-nav"
    @mouseenter="openNav"
    @mouseleave="scheduleClose"
  >
    <div
      class="lk-chat-nav-panel"
      :class="{ open: expanded }"
      @mouseenter="openNav"
      @mouseleave="scheduleClose"
    >
      <div class="lk-chat-nav-panel-head">{{ t('chat.nav_title') }}</div>
      <div class="lk-chat-nav-list">
        <button
          v-for="item in items"
          :key="item.id"
          type="button"
          class="lk-chat-nav-row"
          :class="{ active: item.id === activeId }"
          :title="item.preview"
          @click="select(item.id)"
        >
          <span class="lk-chat-nav-seq">{{ item.seq }}</span>
          <span class="lk-chat-nav-text">{{ item.preview }}</span>
        </button>
      </div>
    </div>

    <div class="lk-chat-nav-rail" role="navigation" :aria-label="t('chat.nav_title')">
      <button
        v-for="item in visibleItems"
        :key="item.id"
        type="button"
        class="lk-chat-nav-bar"
        :class="{ active: item.id === activeId }"
        :title="`#${item.seq} ${item.preview.slice(0, 15)}`"
        @click="select(item.id)"
      />
    </div>
  </div>
</template>

<style scoped>
.lk-chat-nav {
  position: absolute;
  top: 50%;
  right: 14px;
  z-index: 25;
  transform: translateY(-50%);
}
/* 横杆与展开目录之间的隐形悬停桥，避免鼠标移向目录时提前关闭 */
.lk-chat-nav::before {
  content: '';
  position: absolute;
  top: -16px;
  bottom: -16px;
  right: 18px;
  width: 34px;
  z-index: 0;
}
.lk-chat-nav-rail {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 24px;
  min-height: 48px;
  padding: 8px 3px;
}
.lk-chat-nav-bar {
  display: block;
  width: 14px;
  height: 3px;
  padding: 0;
  border: none;
  border-radius: 3px;
  background: rgb(100 116 139 / 55%);
  cursor: pointer;
  transition: width 0.15s, background-color 0.15s;
}
.lk-chat-nav-bar:hover {
  width: 18px;
  background: rgb(100 116 139 / 70%);
}
.lk-chat-nav-bar.active {
  width: 18px;
  background: var(--lk-accent);
}
.lk-chat-nav-panel {
  position: absolute;
  top: 50%;
  right: 32px;
  width: 264px;
  max-height: min(60vh, 460px);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  box-shadow: 0 12px 32px rgb(15 23 42 / 14%);
  opacity: 0;
  pointer-events: none;
  transform: translate(6px, -50%);
  transition: opacity 0.15s, transform 0.15s;
}
.lk-chat-nav-panel.open {
  opacity: 1;
  pointer-events: auto;
  transform: translate(0, -50%);
}
.lk-chat-nav-panel-head {
  flex: none;
  padding: 10px 12px 8px;
  border-bottom: 1px solid var(--lk-border);
  color: var(--lk-text-soft);
  font-size: 12px;
  font-weight: 600;
}
.lk-chat-nav-list {
  overflow-y: auto;
  padding: 4px;
}
.lk-chat-nav-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 8px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  text-align: left;
}
.lk-chat-nav-row:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-chat-nav-row.active {
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-chat-nav-seq {
  flex: none;
  min-width: 20px;
  color: var(--lk-text-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}
.lk-chat-nav-row.active .lk-chat-nav-seq {
  color: var(--lk-accent);
}
.lk-chat-nav-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>

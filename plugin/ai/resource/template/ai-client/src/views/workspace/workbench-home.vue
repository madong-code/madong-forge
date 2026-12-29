<script setup lang="ts">
import type { AiAgent, AiDomain, AiMcpConnector, AiModel, AiProject } from '../../api'
import type { WsStatus } from '../../composables/use-workbench'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, Sparkles } from 'lucide-vue-next'
import { t } from '../../composables/use-i18n'
import WorkbenchComposer from '../../components/workbench-composer.vue'
import type { WorkbenchSuggestion } from '../../components/workbench-composer.vue'

interface ComposerAttachment {
  id: string
  name: string
  ext?: string
  size?: number
  parse_status?: string
  uploading?: boolean
  localError?: string
}

const props = defineProps<{
  models: AiModel[]
  agents: AiAgent[]
  selectedModelId: string
  selectedAgentId: string
  domain: string
  domains: AiDomain[]
  input: string
  attachments: ComposerAttachment[]
  sending: boolean
  uploading: boolean
  wsStatus: WsStatus
  taskMode: boolean
  deepThink: boolean
  webSearch: boolean
  connectors?: AiMcpConnector[]
  selectedConnectorIds?: string[]
  accept?: string
  projects: AiProject[]
  currentProjectId: string
  disclaimer?: string
}>()

const emit = defineEmits<{
  'select-domain': [key: string, prompt?: string]
  'select-project': [id: string]
  'update:input': [value: string]
  'update:selectedModelId': [value: string]
  'update:selectedAgentId': [value: string]
  'update:taskMode': [value: boolean]
  'update:deepThink': [value: boolean]
  'update:webSearch': [value: boolean]
  send: []
  stop: []
  upload: [files: File[]]
  'remove-attachment': [id: string]
  'update:selectedConnectorIds': [value: string[]]
}>()

const stripRef = ref<HTMLElement | null>(null)
const canScrollLeft = ref(false)
const canScrollRight = ref(false)
let stripObserver: ResizeObserver | null = null

function updateScrollState() {
  const el = stripRef.value
  if (!el) return
  canScrollLeft.value = el.scrollLeft > 2
  canScrollRight.value = el.scrollLeft + el.clientWidth < el.scrollWidth - 2
}

function scrollStrip(direction: -1 | 1) {
  const el = stripRef.value
  if (!el) return
  el.scrollBy({ left: direction * Math.max(220, el.clientWidth * 0.7), behavior: 'smooth' })
}

function onSelectDomain(domain: AiDomain) {
  emit('select-domain', domain.key, domain.suggestions?.[0]?.prompt || '')
}

function onSuggestion(item: WorkbenchSuggestion) {
  if (item.domain) emit('select-domain', item.domain, item.prompt)
  else emit('update:input', item.prompt)
}

watch(() => props.domains, () => nextTick(updateScrollState), { deep: true })
onMounted(() => {
  nextTick(updateScrollState)
  if (typeof ResizeObserver !== 'undefined' && stripRef.value) {
    stripObserver = new ResizeObserver(updateScrollState)
    stripObserver.observe(stripRef.value)
  }
})
onBeforeUnmount(() => stripObserver?.disconnect())

const suggestions = computed<WorkbenchSuggestion[]>(() => {
  const out: WorkbenchSuggestion[] = []
  for (const d of props.domains || []) {
    for (const s of d.suggestions || []) {
      out.push({
        key: `${d.key}:${s.key}`,
        label: s.label,
        prompt: s.prompt,
        domain: d.key,
      })
    }
  }
  return out
})
</script>

<template>
  <div class="lk-home">
    <div class="lk-home-inner">
      <h1 class="lk-hero-title">{{ t('home.title') }}</h1>

      <div v-if="domains.length" class="lk-domain-nav">
        <div class="lk-domain-fade left" :class="{ show: canScrollLeft }" />
        <button
          v-if="canScrollLeft"
          type="button"
          class="lk-domain-arrow left"
          :title="t('home.scroll_left')"
          @click="scrollStrip(-1)"
        >
          <ChevronLeft :size="15" />
        </button>
        <div ref="stripRef" class="lk-domain-strip" @scroll="updateScrollState">
          <button
            v-for="d in domains"
            :key="d.key"
            type="button"
            class="lk-domain-chip"
            :class="{ active: domain === d.key }"
            @click="onSelectDomain(d)"
          >
            <Sparkles :size="13" />
            <span>{{ d.label }}</span>
          </button>
        </div>
        <div class="lk-domain-fade right" :class="{ show: canScrollRight }" />
        <button
          v-if="canScrollRight"
          type="button"
          class="lk-domain-arrow right"
          :title="t('home.scroll_right')"
          @click="scrollStrip(1)"
        >
          <ChevronRight :size="15" />
        </button>
      </div>

      <div class="lk-composer-wrap">
        <WorkbenchComposer
          variant="workbuddy"
          :placeholder="t('home.composer_placeholder')"
          :input="input"
          :attachments="attachments"
          :models="models"
          :agents="agents"
          :selected-model-id="selectedModelId"
          :selected-agent-id="selectedAgentId"
          :domain="domain"
          :sending="sending"
          :uploading="uploading"
          :ws-status="wsStatus"
          :task-mode="taskMode"
          :deep-think="deepThink"
          :web-search="webSearch"
          :connectors="connectors"
          :selected-connector-ids="selectedConnectorIds"
          :suggestions="suggestions"
          :projects="projects"
          :current-project-id="currentProjectId"
          @update:input="emit('update:input', $event)"
          @update:selected-model-id="emit('update:selectedModelId', $event)"
          @update:selected-agent-id="emit('update:selectedAgentId', $event)"
          @update:task-mode="emit('update:taskMode', $event)"
          @update:deep-think="emit('update:deepThink', $event)"
          @update:web-search="emit('update:webSearch', $event)"
          @select-suggestion="onSuggestion"
          @select-project="emit('select-project', $event)"
          @send="emit('send')"
          @stop="emit('stop')"
          @upload="emit('upload', $event)"
          @remove-attachment="emit('remove-attachment', $event)"
          @update:selected-connector-ids="emit('update:selectedConnectorIds', $event)"
        />
      </div>

      <p v-if="disclaimer" class="lk-disclaimer">{{ disclaimer }}</p>
    </div>
  </div>
</template>

<style scoped>
.lk-home {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  overflow-y: auto;
}
.lk-home-inner {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 24px;
  width: 100%;
  max-width: 860px;
  padding: 32px 24px;
}
.lk-hero-title {
  margin: 0;
  color: var(--lk-text);
  font-size: 30px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.3;
  text-align: center;
}
.lk-domain-nav {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
  max-width: 100%;
}
.lk-domain-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  overflow-x: auto;
  scroll-behavior: smooth;
  scrollbar-width: none;
  padding: 2px 34px;
}
.lk-domain-strip::-webkit-scrollbar {
  display: none;
}
.lk-domain-chip {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 13px;
  border: 1px solid var(--lk-border);
  border-radius: 999px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  white-space: nowrap;
  transition: border-color 0.15s, background-color 0.15s, color 0.15s;
}
.lk-domain-chip:hover {
  border-color: rgb(99 102 241 / 35%);
  color: var(--lk-text);
}
.lk-domain-chip.active {
  border-color: rgb(99 102 241 / 45%);
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-weight: 500;
}
.lk-domain-fade {
  position: absolute;
  top: 0;
  bottom: 0;
  z-index: 4;
  width: 52px;
  pointer-events: none;
  opacity: 0;
  transition: opacity 0.15s;
}
.lk-domain-fade.show {
  opacity: 1;
}
.lk-domain-fade.left {
  left: 0;
  background: linear-gradient(to right, var(--lk-bg) 30%, transparent);
}
.lk-domain-fade.right {
  right: 0;
  background: linear-gradient(to left, var(--lk-bg) 30%, transparent);
}
.lk-domain-arrow {
  position: absolute;
  top: 50%;
  z-index: 5;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 1px solid var(--lk-border);
  border-radius: 50%;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  box-shadow: 0 2px 10px rgb(15 23 42 / 10%);
  transform: translateY(-50%);
}
.lk-domain-arrow:hover {
  color: var(--lk-accent);
  border-color: rgb(99 102 241 / 35%);
}
.lk-domain-arrow.left {
  left: 0;
}
.lk-domain-arrow.right {
  right: 0;
}
.lk-composer-wrap {
  width: 100%;
}
.lk-disclaimer {
  margin: 0;
  color: var(--lk-text-muted);
  font-size: 11px;
  line-height: 1.5;
  text-align: center;
}
@media (max-width: 640px) {
  .lk-home-inner {
    gap: 18px;
    padding: 24px 14px;
  }
  .lk-hero-title {
    font-size: 24px;
  }
  .lk-domain-strip {
    padding: 2px 30px;
  }
  .lk-domain-arrow.left {
    left: 0;
  }
  .lk-domain-arrow.right {
    right: 0;
  }
}
</style>

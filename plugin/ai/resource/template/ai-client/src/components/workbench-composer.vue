<script setup lang="ts">
import type { AiAgent, AiMcpConnector, AiModel, AiProject } from '../api'
import type { WorkbenchMode } from '../data/workbench'
import type { WsStatus } from '../composables/use-workbench'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElOption, ElSelect } from 'element-plus'
import {
  ArrowUp,
  Brain,
  ChevronDown,
  FileText,
  FolderOpen,
  Globe,
  ListChecks,
  Loader2,
  Paperclip,
  PlugZap,
  Plus,
  Square,
  X,
  Zap,
} from 'lucide-vue-next'
import { formatSize } from '../utils/format'
import { t } from '../composables/use-i18n'

interface ComposerAttachment {
  id: string
  name: string
  ext?: string
  size?: number
  parse_status?: string
  uploading?: boolean
  localError?: string
}

export interface WorkbenchSuggestion {
  key: string
  label: string
  prompt: string
  domain?: string
}

const props = withDefaults(defineProps<{
  input: string
  attachments: ComposerAttachment[]
  models: AiModel[]
  agents: AiAgent[]
  selectedModelId: string
  selectedAgentId: string
  domain: string
  mode?: WorkbenchMode
  placeholder?: string
  sending: boolean
  uploading: boolean
  wsStatus: WsStatus
  taskMode?: boolean
  deepThink?: boolean
  webSearch?: boolean
  compact?: boolean
  variant?: 'classic' | 'workbuddy'
  suggestions?: WorkbenchSuggestion[]
  projects?: AiProject[]
  currentProjectId?: string
  connectors?: AiMcpConnector[]
  selectedConnectorIds?: string[]
}>(), {
  variant: 'classic',
  taskMode: false,
  deepThink: false,
  webSearch: false,
})

const emit = defineEmits<{
  'update:input': [value: string]
  'update:selectedModelId': [value: string]
  'update:selectedAgentId': [value: string]
  'update:domain': [value: string]
  'update:taskMode': [value: boolean]
  'update:deepThink': [value: boolean]
  'update:webSearch': [value: boolean]
  'new-chat': []
  send: []
  stop: []
  upload: [files: File[]]
  'remove-attachment': [id: string]
  'select-suggestion': [item: WorkbenchSuggestion]
  'select-project': [id: string]
  'update:selectedConnectorIds': [value: string[]]
}>()

const textareaRef = ref<HTMLTextAreaElement | null>(null)
const fileInputRef = ref<HTMLInputElement | null>(null)
const quickAnchorRef = ref<HTMLElement | null>(null)
const projectAnchorRef = ref<HTMLElement | null>(null)
const quickOpen = ref(false)
const projectOpen = ref(false)

const isWorkbuddy = computed(() => props.variant === 'workbuddy')
const currentProjectName = computed(() =>
  (props.projects || []).find((p) => String(p.id) === String(props.currentProjectId || ''))?.name || '',
)
const enabledConnectors = computed(() =>
  (props.connectors || []).filter((c) => Number(c.status) === 1),
)
const selectedConnectorChips = computed(() => {
  const ids = new Set((props.selectedConnectorIds || []).map((id) => String(id)))
  return enabledConnectors.value.filter((c) => ids.has(String(c.id)))
})

function toggleConnectorSelection(id: string) {
  const key = String(id)
  const current = (props.selectedConnectorIds || []).map((x) => String(x))
  const next = current.includes(key) ? current.filter((x) => x !== key) : [...current, key]
  emit('update:selectedConnectorIds', next)
}

const inputProxy = computed({
  get: () => props.input,
  set: (value: string) => emit('update:input', value),
})
const modelProxy = computed({
  get: () => props.selectedModelId,
  set: (value: string) => emit('update:selectedModelId', value),
})
const agentProxy = computed({
  get: () => props.selectedAgentId,
  set: (value: string) => emit('update:selectedAgentId', value),
})

const commands = computed(() => [
  { cmd: '/task', label: t('chat.task_mode'), desc: t('chat.cmd_task_desc'), action: 'task' },
  { cmd: '/project', label: t('home.mode.project.label'), desc: t('chat.cmd_project_desc'), domain: 'project' },
  { cmd: '/write', label: t('home.mode.writing.label'), desc: t('chat.cmd_write_desc'), domain: 'writing' },
  { cmd: '/report', label: t('home.mode.report.label'), desc: t('chat.cmd_report_desc'), domain: 'report' },
  { cmd: '/file', label: t('home.mode.file.label'), desc: t('chat.cmd_file_desc'), domain: 'file' },
  { cmd: '/new', label: t('common.new_chat'), desc: t('chat.cmd_new_desc'), action: 'new' },
])

const commandOpen = computed(() => {
  const text = inputProxy.value
  return text.startsWith('/') && !text.includes(' ') && !text.includes('\n')
})
const filteredCommands = computed(() => {
  const kw = inputProxy.value.toLowerCase()
  if (!kw || kw === '/') return commands.value
  return commands.value.filter((c) => c.cmd.startsWith(kw))
})

const readyAttachments = computed(() => props.attachments.filter((a) => !a.uploading && !a.localError))
const canSend = computed(() => {
  if (props.sending || props.uploading) return false
  if (props.taskMode) return inputProxy.value.trim().length >= 10
  if (props.wsStatus !== 'open') return false
  return inputProxy.value.trim().length > 0 || readyAttachments.value.length > 0
})
const sendTitle = computed(() => {
  if (props.uploading) return t('chat.uploading_attachment')
  if (props.taskMode) return t('chat.task_submit_hint')
  if (props.wsStatus !== 'open') return t('chat.reconnecting')
  return t('chat.send_enter')
})

function popoverStyle(anchor: HTMLElement | null, width: number, maxHeight: number) {
  if (!anchor) return {}
  const rect = anchor.getBoundingClientRect()
  const left = Math.max(12, Math.min(rect.left, window.innerWidth - width - 12))
  const spaceBelow = window.innerHeight - rect.bottom - 16
  const spaceAbove = rect.top - 16
  const openUp = spaceBelow < Math.min(maxHeight, 320) && spaceAbove > spaceBelow
  const available = openUp ? spaceAbove : spaceBelow
  return {
    position: 'fixed' as const,
    left: `${left}px`,
    ...(openUp
      ? { bottom: `${window.innerHeight - rect.top + 8}px` }
      : { top: `${rect.bottom + 8}px` }),
    width: `${width}px`,
    maxHeight: `${Math.max(140, Math.min(maxHeight, available))}px`,
  }
}
const quickStyle = computed(() => popoverStyle(quickAnchorRef.value, 320, 420))
const projectStyle = computed(() => popoverStyle(projectAnchorRef.value, 240, 340))

function onDocumentClick(event: MouseEvent) {
  const target = event.target as Element | null
  if (quickOpen.value && !target?.closest?.('.lk-quick-anchor')) quickOpen.value = false
  if (projectOpen.value && !target?.closest?.('.lk-project-anchor')) projectOpen.value = false
}
onMounted(() => document.addEventListener('click', onDocumentClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocumentClick))

function toggleQuick() {
  projectOpen.value = false
  quickOpen.value = !quickOpen.value
}
function toggleProject() {
  quickOpen.value = false
  projectOpen.value = !projectOpen.value
}
function onSuggestion(item: WorkbenchSuggestion) {
  quickOpen.value = false
  emit('select-suggestion', item)
}
function onWorkbuddyAgent(id: string) {
  quickOpen.value = false
  emit('update:selectedAgentId', String(props.selectedAgentId) === String(id) ? '' : String(id))
}
function onProjectSelect(id: string) {
  projectOpen.value = false
  emit('select-project', id)
}

function onEnter() {
  if (commandOpen.value) {
    const first = filteredCommands.value[0]
    if (first) {
      applyCommand(first)
      return
    }
  }
  if (canSend.value) emit('send')
}

function applyCommand(command: { action?: string; domain?: string }) {
  if (command.action === 'task') {
    emit('update:taskMode', true)
    emit('update:input', '')
  } else if (command.action === 'new') {
    emit('new-chat')
  } else if (command.domain) {
    emit('update:domain', command.domain)
    emit('update:input', '')
  }
  nextTick(() => textareaRef.value?.focus())
}

function onFileChange(event: Event) {
  const target = event.target as HTMLInputElement
  const list = target.files ? Array.from(target.files) : []
  if (list.length) emit('upload', list)
  target.value = ''
}

function focus() {
  textareaRef.value?.focus()
}

defineExpose({ focus })

watch(
  () => props.taskMode,
  (enabled) => {
    if (enabled) nextTick(() => textareaRef.value?.focus())
  },
)
</script>

<template>
  <div class="lk-composer" :class="{ compact: props.compact, task: taskMode, 'is-workbuddy': isWorkbuddy }">
    <div v-if="attachments.length" class="lk-composer-files">
      <div
        v-for="att in attachments"
        :key="att.id"
        class="lk-file-chip"
        :class="{ error: att.localError, loading: att.uploading }"
      >
        <Loader2 v-if="att.uploading" :size="14" class="lk-spin" />
        <FileText v-else :size="14" />
        <span class="lk-file-chip-name" :title="att.name">{{ att.name }}</span>
        <span class="lk-file-chip-meta">
          {{ att.uploading ? t('chat.attachment_uploading') : att.localError || (att.parse_status === 'pending' ? t('file.parse_pending') : formatSize(att.size)) }}
        </span>
        <button type="button" class="lk-chip-x" :aria-label="t('chat.remove_attachment')" @click="emit('remove-attachment', att.id)">
          <X :size="12" />
        </button>
      </div>
    </div>

    <div class="lk-composer-input-wrap" :class="{ 'with-chips': isWorkbuddy && selectedConnectorChips.length > 0 }">
      <div v-if="isWorkbuddy && selectedConnectorChips.length" class="lk-composer-chips">
        <span v-for="item in selectedConnectorChips" :key="item.id" class="lk-connector-chip" :title="item.url">
          <PlugZap :size="12" />
          <span>{{ item.name }}</span>
          <button
            type="button"
            class="lk-chip-x"
            :title="t('home.connector_remove')"
            @click="toggleConnectorSelection(item.id)"
          >
            <X :size="11" />
          </button>
        </span>
      </div>
      <textarea
        ref="textareaRef"
        v-model="inputProxy"
        class="lk-textarea"
        :rows="props.compact ? 2 : 3"
        :placeholder="props.placeholder || props.mode?.placeholder || t('chat.input_hint')"
        @keydown.enter.exact.prevent="onEnter"
      />
      <div v-if="commandOpen && filteredCommands.length" class="lk-command-pop">
        <button
          v-for="item in filteredCommands"
          :key="item.cmd"
          type="button"
          class="lk-command-item"
          @mousedown.prevent="applyCommand(item)"
        >
          <code>{{ item.cmd }}</code>
          <span class="lk-command-label">{{ item.label }}</span>
          <span class="lk-command-desc">{{ item.desc }}</span>
        </button>
      </div>
    </div>

    <div v-if="isWorkbuddy" class="lk-composer-bar">
      <div class="lk-composer-left">
        <label class="lk-icon-btn" :title="t('chat.upload_attachment')">
          <Plus :size="18" />
          <input ref="fileInputRef" type="file" multiple class="lk-hidden-input" @change="onFileChange" >
        </label>
        <span class="lk-tool-sep" />
        <div ref="quickAnchorRef" class="lk-popover-anchor lk-quick-anchor">
          <button
            type="button"
            class="lk-foot-btn"
            :class="{ active: quickOpen || !!selectedAgentId }"
            :title="t('home.quick_answer')"
            @click="toggleQuick"
          >
            <Zap :size="14" />
            <span>{{ t('home.quick_answer') }}</span>
            <ChevronDown :size="12" />
          </button>
          <div v-if="quickOpen" :style="quickStyle" class="lk-popover">
            <div class="lk-popover-title">{{ t('home.quick_answer') }}</div>
            <template v-if="suggestions?.length">
              <div class="lk-popover-group-label">{{ t('home.recommended') }}</div>
              <button
                v-for="s in suggestions"
                :key="s.key"
                type="button"
                class="lk-popover-row"
                @click="onSuggestion(s)"
              >
                <span class="lk-popover-row-label">{{ s.label }}</span>
                <small class="lk-popover-row-desc">{{ s.prompt }}</small>
              </button>
            </template>
            <template v-if="agents.length">
              <div class="lk-popover-group-label">{{ t('chat.expert') }}</div>
              <button
                v-for="a in agents"
                :key="a.id"
                type="button"
                class="lk-popover-row"
                :class="{ active: String(selectedAgentId) === String(a.id) }"
                @click="onWorkbuddyAgent(String(a.id))"
              >
                {{ a.name }}
              </button>
            </template>
            <div v-if="!suggestions?.length && !agents.length" class="lk-popover-empty">{{ t('common.no_data') }}</div>
          </div>
        </div>
        <div ref="projectAnchorRef" class="lk-popover-anchor lk-project-anchor">
          <button
            type="button"
            class="lk-foot-btn"
            :class="{ active: !!currentProjectName || projectOpen }"
            :title="currentProjectName || t('home.select_project')"
            @click="toggleProject"
          >
            <FolderOpen :size="14" />
            <span>{{ currentProjectName || t('home.select_project') }}</span>
            <ChevronDown :size="12" />
          </button>
          <div v-if="projectOpen" :style="projectStyle" class="lk-popover">
            <div class="lk-popover-title">{{ t('home.select_project') }}</div>
            <button
              type="button"
              class="lk-popover-row"
              :class="{ active: !currentProjectId }"
              @click="onProjectSelect('')"
            >
              {{ t('home.no_project_bind') }}
            </button>
            <button
              v-for="p in projects || []"
              :key="p.id"
              type="button"
              class="lk-popover-row"
              :class="{ active: String(currentProjectId || '') === String(p.id) }"
              @click="onProjectSelect(String(p.id))"
            >
              <FolderOpen :size="13" />
              <span>{{ p.name }}</span>
            </button>
            <div v-if="!projects?.length" class="lk-popover-empty">{{ t('menu.no_projects') }}</div>
          </div>
        </div>
      </div>
      <div class="lk-composer-right">
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: webSearch }"
          :title="t('home.connector_web_desc')"
          @click="emit('update:webSearch', !webSearch)"
        >
          <Globe :size="14" />
          <span>{{ t('chat.online') }}</span>
        </button>
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: deepThink }"
          :title="t('home.connector_think_desc')"
          @click="emit('update:deepThink', !deepThink)"
        >
          <Brain :size="14" />
          <span>{{ t('chat.deep_think') }}</span>
        </button>
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: taskMode }"
          :title="t('home.connector_task_desc')"
          @click="emit('update:taskMode', !taskMode)"
        >
          <ListChecks :size="14" />
          <span>{{ t('chat.task_mode') }}</span>
        </button>
        <ElSelect
          v-model="modelProxy"
          size="small"
          class="lk-mini-select model"
          :placeholder="t('chat.model')"
          :teleported="false"
        >
          <ElOption :label="t('chat.default_model')" value="" />
          <ElOption v-for="m in models" :key="m.id" :label="m.name" :value="String(m.id)" />
        </ElSelect>
        <button
          v-if="!sending"
          type="button"
          class="lk-send-btn"
          :disabled="!canSend"
          :title="sendTitle"
          @click="emit('send')"
        >
          <ArrowUp :size="18" />
        </button>
        <button v-else type="button" class="lk-send-btn stop" :title="t('chat.stop')" @click="emit('stop')">
          <Square :size="15" />
        </button>
      </div>
    </div>

    <div v-else class="lk-composer-bar">
      <div class="lk-composer-left">
        <label class="lk-icon-btn" :title="t('chat.upload_attachment')">
          <Paperclip :size="16" />
          <input ref="fileInputRef" type="file" multiple class="lk-hidden-input" @change="onFileChange" >
        </label>
        <button type="button" class="lk-icon-btn" :title="t('chat.command_hint')" @click="inputProxy = '/'">/</button>
        <ElSelect
          v-model="agentProxy"
          size="small"
          class="lk-mini-select"
          :placeholder="t('chat.expert')"
          :teleported="false"
        >
          <ElOption :label="t('chat.default_expert')" value="" />
          <ElOption v-for="a in agents" :key="a.id" :label="a.name" :value="String(a.id)" />
        </ElSelect>
        <ElSelect
          v-model="modelProxy"
          size="small"
          class="lk-mini-select model"
          :placeholder="t('chat.model')"
          :teleported="false"
        >
          <ElOption :label="t('chat.default_model')" value="" />
          <ElOption v-for="m in models" :key="m.id" :label="m.name" :value="String(m.id)" />
        </ElSelect>
      </div>
      <div class="lk-composer-right">
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: webSearch }"
          :title="t('chat.web_search')"
          @click="emit('update:webSearch', !webSearch)"
        >
          <Globe :size="14" />
          <span>{{ t('chat.online') }}</span>
        </button>
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: deepThink }"
          :title="t('chat.deep_think')"
          @click="emit('update:deepThink', !deepThink)"
        >
          <Brain :size="14" />
          <span>{{ t('chat.deep_think') }}</span>
        </button>
        <button
          type="button"
          class="lk-chip-toggle"
          :class="{ active: taskMode }"
          :title="t('chat.task_mode')"
          @click="emit('update:taskMode', !taskMode)"
        >
          <ListChecks :size="14" />
          <span>{{ t('chat.task_mode') }}</span>
        </button>
        <button
          v-if="!sending"
          type="button"
          class="lk-send-btn"
          :disabled="!canSend"
          :title="sendTitle"
          @click="emit('send')"
        >
          <ArrowUp :size="18" />
        </button>
        <button v-else type="button" class="lk-send-btn stop" :title="t('chat.stop')" @click="emit('stop')">
          <Square :size="15" />
        </button>
      </div>
    </div>

    <div v-if="!isWorkbuddy" class="lk-composer-foot">
      <span v-if="taskMode" class="lk-task-hint">
        {{ t('chat.task_mode_hint') }}
      </span>
      <span v-else>{{ t('chat.input_hint') }}</span>
      <span class="lk-foot-state" :class="wsStatus">
        {{ taskMode ? '' : wsStatus === 'open' ? t('chat.ws_ready') : t('chat.ws_reconnecting') }}
      </span>
    </div>
  </div>
</template>

<style scoped>
.lk-composer {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px 10px;
  border: 1px solid var(--lk-border);
  border-radius: 18px;
  background: var(--lk-surface);
  box-shadow: 0 6px 24px rgb(15 23 42 / 6%);
  transition: border-color 0.2s, box-shadow 0.2s;
}
.lk-composer:focus-within {
  border-color: rgb(99 102 241 / 45%);
  box-shadow: 0 8px 28px rgb(99 102 241 / 12%);
}
.lk-composer.task {
  border-color: rgb(99 102 241 / 45%);
}
.lk-composer.is-workbuddy {
  padding: 16px 18px 12px;
  border-radius: 16px;
  box-shadow: 0 8px 30px rgb(15 23 42 / 5%);
}
.lk-composer-files {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.lk-file-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 280px;
  padding: 4px 8px;
  border-radius: 8px;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-size: 12px;
}
.lk-file-chip.loading {
  color: var(--lk-text-muted);
}
.lk-file-chip.error {
  background: rgb(239 68 68 / 10%);
  color: var(--el-color-danger);
}
.lk-file-chip-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-file-chip-meta {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-chip-x {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-chip-x:hover {
  background: rgb(15 23 42 / 8%);
  color: var(--lk-text);
}
.lk-composer-input-wrap {
  position: relative;
}
.lk-composer-input-wrap.with-chips {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.lk-composer-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.lk-connector-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 220px;
  height: 26px;
  padding: 0 4px 0 9px;
  border: 1px solid rgb(99 102 241 / 28%);
  border-radius: 7px;
  background: rgb(99 102 241 / 9%);
  color: var(--lk-accent);
  font-size: 12px;
}
.lk-connector-chip > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-connector-chip .lk-chip-x:hover {
  background: rgb(99 102 241 / 18%);
  color: var(--lk-accent);
}
.lk-textarea {
  display: block;
  width: 100%;
  padding: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-family: inherit;
  font-size: 14px;
  line-height: 1.65;
  resize: none;
}
.lk-textarea::placeholder {
  color: var(--lk-text-muted);
}
.lk-command-pop {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 20;
  display: flex;
  flex-direction: column;
  width: 300px;
  padding: 6px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  box-shadow: 0 12px 32px rgb(15 23 42 / 12%);
}
.lk-command-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 9px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 13px;
  text-align: left;
}
.lk-command-item:hover {
  background: var(--lk-surface-alt);
}
.lk-command-item code {
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
  font-size: 12px;
}
.lk-command-label {
  font-weight: 500;
}
.lk-command-desc {
  margin-left: auto;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-composer-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.lk-composer-left,
.lk-composer-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.lk-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 14px;
  transition: background-color 0.15s, color 0.15s;
}
.lk-icon-btn:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-tool-sep {
  width: 1px;
  height: 18px;
  margin: 0 2px;
  background: var(--lk-border);
}
.lk-popover-anchor {
  position: relative;
}
.lk-foot-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  max-width: 220px;
  transition: background-color 0.15s, color 0.15s;
}
.lk-foot-btn span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-foot-btn:hover,
.lk-foot-btn.active {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-popover {
  z-index: 60;
  display: flex;
  flex-direction: column;
  padding: 8px;
  overflow-y: auto;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  box-shadow: 0 14px 36px rgb(15 23 42 / 14%);
}
.lk-popover-title {
  padding: 4px 8px 8px;
  color: var(--lk-text-muted);
  font-size: 11px;
  font-weight: 600;
}
.lk-popover-group-label {
  padding: 8px 8px 4px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-popover-row {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  width: 100%;
  padding: 7px 9px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 13px;
  text-align: left;
}
.lk-popover-row:hover,
.lk-popover-row.active {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-popover-row-label {
  font-weight: 500;
}
.lk-popover-row-desc {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  color: var(--lk-text-muted);
  font-size: 11px;
  font-weight: 400;
  line-height: 1.4;
}
.lk-popover-empty {
  padding: 10px 8px;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
.lk-foot-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background: rgb(99 102 241 / 14%);
  color: var(--lk-accent);
  font-size: 10px;
  font-weight: 600;
}
.lk-hidden-input {
  display: none;
}
.lk-mini-select {
  width: 116px;
}
.lk-mini-select.model {
  width: 150px;
}
.lk-mini-select :deep(.el-select__wrapper) {
  min-height: 30px;
  border-radius: 8px;
  background: transparent;
  box-shadow: 0 0 0 1px var(--lk-border) inset;
  font-size: 12px;
}
.lk-chip-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 30px;
  padding: 0 9px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  transition: all 0.15s;
}
.lk-chip-toggle:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-chip-toggle.active {
  border-color: rgb(99 102 241 / 35%);
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-send-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  margin-left: 2px;
  border: none;
  border-radius: 50%;
  background: var(--lk-accent);
  color: #fff;
  cursor: pointer;
  transition: opacity 0.15s, transform 0.15s;
}
.lk-send-btn:hover:not(:disabled) {
  transform: translateY(-1px);
}
.lk-send-btn:disabled {
  background: var(--lk-disabled);
  cursor: not-allowed;
  opacity: 0.8;
}
.lk-send-btn.stop {
  background: #ef4444;
}
.lk-composer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-task-hint {
  color: var(--lk-accent);
}
.lk-foot-state.open {
  color: var(--el-color-success);
}
.lk-foot-state.reconnecting,
.lk-foot-state.connecting {
  color: var(--el-color-warning);
}
.lk-composer.compact {
  gap: 8px;
  padding: 11px 14px 9px;
  border-radius: 16px;
}
@media (max-width: 720px) {
  .lk-mini-select {
    width: 104px;
  }
  .lk-mini-select.model {
    width: 128px;
  }
  .lk-chip-toggle span {
    display: none;
  }
  .lk-chip-toggle {
    width: 30px;
    padding: 0;
    justify-content: center;
  }
  .lk-composer.is-workbuddy .lk-foot-btn span:not(.lk-foot-count) {
    display: none;
  }
  .lk-composer.is-workbuddy .lk-foot-btn {
    max-width: none;
    padding: 0 8px;
  }
  .lk-foot-btn {
    max-width: 140px;
  }
}
</style>

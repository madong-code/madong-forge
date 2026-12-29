<script setup lang="ts">
import type { AiAgent, AiMessage, AiModel, AiToolCall } from '../../api'
import type { WorkbenchMode } from '../../data/workbench'
import type { WsStatus } from '../../composables/use-workbench'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  AlertCircle,
  Check,
  CheckCircle2,
  ChevronDown,
  Copy,
  Download,
  Eye,
  FileText,
  Loader2,
  Sparkles,
  SquarePen,
  XCircle,
} from 'lucide-vue-next'
import { downloadCode, renderMarkdown } from '../../utils/markdown'
import { formatSize, formatTime } from '../../utils/format'
import { t } from '../../composables/use-i18n'
import WorkbenchChatNav from '../../components/workbench-chat-nav.vue'
import WorkbenchComposer from '../../components/workbench-composer.vue'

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
  messages: AiMessage[]
  loading: boolean
  input: string
  attachments: ComposerAttachment[]
  models: AiModel[]
  agents: AiAgent[]
  selectedModelId: string
  selectedAgentId: string
  domain: string
  mode: WorkbenchMode
  sending: boolean
  uploading: boolean
  wsStatus: WsStatus
  taskMode: boolean
  deepThink: boolean
  webSearch: boolean
  projectMode?: boolean
}>()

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
  decide: [message: AiMessage, decision: string]
  'preview-artifact': [payload: { file_id: string; name: string }]
  'download-artifact': [payload: { file_id: string; name: string }]
  'open-artifact': [payload: { file_id: string; name: string }]
  'preview-file': [attachment: { id: string; name: string }]
  'open-url': [url: string]
}>()

const scrollRef = ref<HTMLElement | null>(null)
const nearBottom = ref(true)
const scrollVersion = ref(0)
const flashId = ref('')
const copiedId = ref('')

const toolLabels = computed<Record<string, string>>(() => ({
  write_artifact: t('chat.tool.write_artifact'),
  file_analyze: t('chat.tool.file_analyze'),
  file_read: t('chat.tool.file_read'),
  search_web: t('chat.tool.search_web'),
  knowledge_search: t('chat.tool.knowledge_search'),
  get_current_time: t('chat.tool.get_current_time'),
  save_memory: t('chat.tool.save_memory'),
}))

const watchKey = computed(() =>
  props.messages
    .map((m) => [
      m.id,
      m.content?.length || 0,
      m.reasoning_content?.length || 0,
      m.tool_calls?.length || 0,
      m.artifacts?.length || 0,
      m.status,
      m.streaming ? 1 : 0,
    ].join(':'))
    .join('|'),
)

function scrollToBottom(behavior: 'auto' | 'smooth' = 'auto') {
  const el = scrollRef.value
  if (!el) return
  el.scrollTo({ top: el.scrollHeight, behavior })
}

let flashTimer: ReturnType<typeof setTimeout> | null = null

function jumpToMessage(id: string) {
  const el = scrollRef.value
  const target = el?.querySelector<HTMLElement>(`[data-msg-id="${CSS.escape(id)}"]`)
  if (!el || !target) return
  const delta = target.getBoundingClientRect().top - el.getBoundingClientRect().top
  el.scrollTo({ top: Math.max(0, el.scrollTop + delta - 16), behavior: 'smooth' })
  nearBottom.value = false
  flashId.value = id
  if (flashTimer) clearTimeout(flashTimer)
  flashTimer = setTimeout(() => {
    if (flashId.value === id) flashId.value = ''
  }, 1800)
}

function onScroll() {
  const el = scrollRef.value
  if (!el) return
  nearBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight < 140
  scrollVersion.value += 1
}

watch(
  () => props.messages.length,
  async () => {
    await nextTick()
    scrollToBottom('smooth')
  },
)

watch(watchKey, async () => {
  if (!nearBottom.value) return
  await nextTick()
  scrollToBottom()
})

onMounted(() => {
  nextTick(() => scrollToBottom())
})

onBeforeUnmount(() => {
  if (flashTimer) clearTimeout(flashTimer)
})

function onMdClick(event: MouseEvent) {
  const anchor = (event.target as HTMLElement)?.closest('a') as HTMLAnchorElement | null
  if (anchor) {
    const href = anchor.getAttribute('href') || ''
    if (/^https?:\/\//i.test(href)) {
      event.preventDefault()
      emit('open-url', href)
      return
    }
  }
  const target = (event.target as HTMLElement)?.closest('.lk-code-dl') as HTMLElement | null
  if (target) downloadCode(target)
}

function toggleReasoning(message: AiMessage) {
  message.reasoningOpen = !message.reasoningOpen
}

async function copyMessage(message: AiMessage) {
  try {
    await navigator.clipboard.writeText(message.content || '')
    copiedId.value = message.id
    ElMessage.success(t('chat.copied'))
    setTimeout(() => {
      if (copiedId.value === message.id) copiedId.value = ''
    }, 1500)
  } catch {
    ElMessage.warning(t('chat.copy_failed'))
  }
}

function toolLabel(call: AiToolCall): string {
  const code = String(call.code || call.name || '')
  return toolLabels.value[code] || code || t('chat.tool_fallback')
}

function toolStatusText(call: AiToolCall): string {
  if (call.status === 'success') return t('chat.tool_success')
  if (call.status === 'failed') return t('chat.tool_failed')
  if (call.status === 'pending') return t('chat.tool_pending')
  return t('chat.tool_running')
}

function isToolRunning(call: AiToolCall): boolean {
  return !call.status || call.status === 'running'
}

function prettyArgs(args: unknown): string {
  try {
    return JSON.stringify(args || {}, null, 2)
  } catch {
    return String(args || '')
  }
}

function artifactTypeLabel(type?: string): string {
  switch (type) {
    case 'markdown': return 'Markdown'
    case 'html': return 'HTML'
    case 'table': return t('chat.artifact_table')
    case 'json': return 'JSON'
    case 'text': return t('chat.artifact_text')
    case 'docx': return 'Word'
    default: return t('chat.artifact_fallback')
  }
}
</script>

<template>
  <div class="lk-chat">
    <div
      ref="scrollRef"
      class="lk-chat-scroll"
      @scroll="onScroll"
    >
      <div class="lk-chat-inner">
        <div v-if="props.loading && !props.messages.length" class="lk-chat-loading">
          <Loader2 :size="18" class="lk-spin" />
          {{ t('chat.loading_messages') }}
        </div>

        <div v-else-if="!props.messages.length" class="lk-chat-empty">
          <span class="lk-chat-empty-icon"><Sparkles :size="22" /></span>
          <div class="lk-chat-empty-title">{{ t('chat.empty_title') }}</div>
          <div class="lk-chat-empty-desc">{{ t('chat.empty_desc') }}</div>
        </div>

        <div
          v-for="msg in props.messages"
          :key="msg.id"
          class="lk-msg"
          :class="[msg.role, { 'lk-msg-flash': flashId === msg.id }]"
          :data-msg-id="msg.id"
          :data-role="msg.role"
        >
          <template v-if="msg.role === 'user'">
            <div class="lk-msg-user-wrap">
              <div v-if="msg.attachments?.length" class="lk-msg-atts">
                <button
                  v-for="att in msg.attachments"
                  :key="att.id"
                  type="button"
                  class="lk-msg-att"
                  @click="emit('preview-file', { id: String(att.id), name: att.name })"
                >
                  <FileText :size="13" />
                  <span>{{ att.name }}</span>
                </button>
              </div>
              <div v-if="msg.content" class="lk-bubble">{{ msg.content }}</div>
            </div>
          </template>

          <template v-else>
            <div class="lk-msg-avatar">
              <Sparkles :size="15" />
            </div>
            <div class="lk-msg-body">
              <button
                v-if="msg.reasoning_content"
                type="button"
                class="lk-reasoning-toggle"
                @click="toggleReasoning(msg)"
              >
                <ChevronDown :size="13" :class="{ rotated: !msg.reasoningOpen }" />
                {{ t('chat.reasoning') }}
                <span v-if="msg.streaming" class="lk-reasoning-live">{{ t('chat.generating') }}</span>
              </button>
              <div v-if="msg.reasoning_content && msg.reasoningOpen" class="lk-reasoning">
                {{ msg.reasoning_content }}
              </div>

              <div
                v-if="msg.content"
                class="lk-md"
                @click="onMdClick"
                v-html="renderMarkdown(msg.content)"
              />
              <div v-else-if="msg.streaming || msg.status === 'streaming'" class="lk-typing">
                <span />
                <span />
                <span />
              </div>

              <div v-if="msg.tool_calls?.length" class="lk-tools">
                <div
                  v-for="(call, idx) in msg.tool_calls"
                  :key="call.id || `${call.code}-${idx}`"
                  class="lk-tool-card"
                  :class="{
                    running: isToolRunning(call),
                    failed: call.status === 'failed',
                    pending: call.status === 'pending',
                  }"
                >
                  <div class="lk-tool-head">
                    <Loader2 v-if="isToolRunning(call)" :size="14" class="lk-spin" />
                    <XCircle v-else-if="call.status === 'failed'" :size="14" />
                    <CheckCircle2 v-else-if="call.status === 'success'" :size="14" />
                    <AlertCircle v-else :size="14" />
                    <span class="lk-tool-name">{{ toolLabel(call) }}</span>
                    <span class="lk-tool-status">{{ toolStatusText(call) }}</span>
                  </div>
                  <details v-if="call.args && Object.keys(call.args).length" class="lk-tool-detail">
                    <summary>{{ t('chat.view_args') }}</summary>
                    <pre>{{ prettyArgs(call.args) }}</pre>
                  </details>
                  <div v-if="call.preview" class="lk-tool-preview">{{ call.preview }}</div>
                  <div
                    v-if="call.requires_confirm && msg.action_pending && call.status === 'pending'"
                    class="lk-confirm-actions"
                  >
                    <button
                      type="button"
                      class="lk-confirm-btn primary"
                      @click="emit('decide', msg, 'approve')"
                    >
                      {{ t('chat.confirm_execute') }}
                    </button>
                    <button
                      type="button"
                      class="lk-confirm-btn"
                      @click="emit('decide', msg, 'reject')"
                    >
                      {{ t('chat.cancel') }}
                    </button>
                  </div>
                </div>
              </div>

              <div v-if="msg.artifacts?.length" class="lk-artifacts">
                <div
                  v-for="artifact in msg.artifacts"
                  :key="artifact.file_id"
                  class="lk-artifact-card"
                  :class="{ clickable: projectMode }"
                  @click="projectMode && emit('open-artifact', { file_id: artifact.file_id, name: artifact.name })"
                >
                  <span class="lk-artifact-icon"><FileText :size="17" /></span>
                  <div class="lk-artifact-info">
                    <div class="lk-artifact-name" :title="artifact.name">{{ artifact.name }}</div>
                    <div class="lk-artifact-meta">
                      {{ artifactTypeLabel(artifact.artifact_type) }}
                      <template v-if="artifact.size"> · {{ formatSize(artifact.size) }}</template>
                    </div>
                  </div>
                  <div class="lk-artifact-ops">
                    <template v-if="projectMode">
                      <button
                        type="button"
                        class="lk-artifact-btn primary"
                        @click.stop="emit('open-artifact', { file_id: artifact.file_id, name: artifact.name })"
                      >
                        <SquarePen :size="13" />
                        {{ t('project.open_file_in_editor') }}
                      </button>
                    </template>
                    <template v-else>
                      <button
                        type="button"
                        class="lk-artifact-btn"
                        @click="emit('preview-artifact', { file_id: artifact.file_id, name: artifact.name })"
                      >
                        <Eye :size="13" />
                        {{ t('file.preview') }}
                      </button>
                      <button
                        type="button"
                        class="lk-artifact-btn"
                        @click="emit('download-artifact', { file_id: artifact.file_id, name: artifact.name })"
                      >
                        <Download :size="13" />
                        {{ t('file.download') }}
                      </button>
                    </template>
                  </div>
                </div>
              </div>

              <div v-if="msg.error || msg.status === 'failed'" class="lk-msg-error">
                <AlertCircle :size="14" />
                <span>{{ msg.error || t('chat.generate_failed') }}</span>
              </div>
              <div v-else-if="msg.status === 'aborted'" class="lk-msg-aborted">{{ t('chat.stopped') }}</div>

              <div v-if="!msg.streaming && msg.content && msg.status !== 'streaming'" class="lk-msg-actions">
                <button type="button" :title="t('chat.copy_content')" @click="copyMessage(msg)">
                  <Check v-if="copiedId === msg.id" :size="13" />
                  <Copy v-else :size="13" />
                </button>
                <span v-if="msg.created_at" class="lk-msg-time">{{ formatTime(msg.created_at) }}</span>
              </div>
            </div>
          </template>
        </div>
      </div>
    </div>

    <WorkbenchChatNav
      :messages="props.messages"
      :container="scrollRef"
      :scroll-version="scrollVersion"
      :content-version="watchKey"
      @jump="jumpToMessage"
    />

    <div class="lk-chat-foot">
      <div class="lk-chat-foot-inner">
        <WorkbenchComposer
          :input="input"
          :attachments="attachments"
          :models="models"
          :agents="agents"
          :selected-model-id="selectedModelId"
          :selected-agent-id="selectedAgentId"
          :domain="domain"
          :mode="mode"
          :sending="sending"
          :uploading="uploading"
          :ws-status="wsStatus"
          :task-mode="taskMode"
          :deep-think="deepThink"
          :web-search="webSearch"
          compact
          @update:input="emit('update:input', $event)"
          @update:selected-model-id="emit('update:selectedModelId', $event)"
          @update:selected-agent-id="emit('update:selectedAgentId', $event)"
          @update:domain="emit('update:domain', $event)"
          @update:task-mode="emit('update:taskMode', $event)"
          @update:deep-think="emit('update:deepThink', $event)"
          @update:web-search="emit('update:webSearch', $event)"
          @new-chat="emit('new-chat')"
          @send="emit('send')"
          @stop="emit('stop')"
          @upload="emit('upload', $event)"
          @remove-attachment="emit('remove-attachment', $event)"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.lk-chat {
  position: relative;
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
}
.lk-chat-scroll {
  min-height: 0;
  flex: 1;
  overflow-y: auto;
}
.lk-chat-inner {
  width: 100%;
  max-width: 860px;
  margin: 0 auto;
  padding: 20px 24px 16px;
  box-sizing: border-box;
}
.lk-chat-loading,
.lk-chat-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 80px 0;
  color: var(--lk-text-muted);
  font-size: 13px;
}
.lk-chat-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: rgb(99 102 241 / 12%);
  color: var(--lk-accent);
}
.lk-chat-empty-title {
  color: var(--lk-text);
  font-size: 17px;
  font-weight: 600;
}
.lk-chat-empty-desc {
  max-width: 380px;
  text-align: center;
  line-height: 1.6;
}
.lk-msg {
  display: flex;
  gap: 10px;
  margin-bottom: 20px;
}
.lk-msg.user {
  justify-content: flex-end;
}
.lk-msg-user-wrap {
  display: flex;
  max-width: 82%;
  flex-direction: column;
  align-items: flex-end;
  gap: 6px;
}
.lk-msg-atts {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
}
.lk-msg-att {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 9px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-msg-att:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-bubble {
  padding: 10px 14px;
  border-radius: 14px 14px 4px 14px;
  background: var(--lk-accent);
  color: #fff;
  font-size: 14px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
}
.lk-msg-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  flex: none;
  border-radius: 9px;
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  color: #fff;
}
.lk-msg-body {
  min-width: 0;
  flex: 1;
  padding-top: 1px;
}
.lk-reasoning-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 6px;
  padding: 3px 8px;
  border: 1px solid var(--lk-border);
  border-radius: 999px;
  background: var(--lk-surface);
  color: var(--lk-text-muted);
  cursor: pointer;
  font-size: 11px;
}
.lk-reasoning-toggle svg {
  transition: transform 0.2s;
}
.lk-reasoning-toggle svg.rotated {
  transform: rotate(-90deg);
}
.lk-reasoning-live {
  color: var(--lk-accent);
}
.lk-reasoning {
  margin-bottom: 8px;
  padding: 9px 12px;
  border-left: 2px solid rgb(99 102 241 / 35%);
  border-radius: 0 8px 8px 0;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 12px;
  line-height: 1.7;
  white-space: pre-wrap;
}
.lk-typing {
  display: inline-flex;
  gap: 4px;
  padding: 8px 0;
}
.lk-typing span {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--lk-accent);
  animation: lk-bounce 1.2s infinite ease-in-out;
}
.lk-typing span:nth-child(2) {
  animation-delay: 0.15s;
}
.lk-typing span:nth-child(3) {
  animation-delay: 0.3s;
}
@keyframes lk-bounce {
  0%, 80%, 100% { opacity: 0.25; transform: translateY(0); }
  40% { opacity: 1; transform: translateY(-3px); }
}
.lk-tools {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 8px;
}
.lk-tool-card {
  padding: 8px 11px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface);
  font-size: 12px;
}
.lk-tool-card.failed {
  border-color: rgb(239 68 68 / 35%);
}
.lk-tool-card.pending {
  border-color: rgb(245 158 11 / 45%);
  background: rgb(245 158 11 / 5%);
}
.lk-tool-head {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--lk-text-soft);
}
.lk-tool-card.failed .lk-tool-head {
  color: var(--el-color-danger);
}
.lk-tool-card.pending .lk-tool-head {
  color: #b45309;
}
.lk-tool-name {
  font-weight: 600;
}
.lk-tool-status {
  margin-left: auto;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-tool-detail {
  margin-top: 6px;
}
.lk-tool-detail summary {
  color: var(--lk-text-muted);
  cursor: pointer;
  font-size: 11px;
}
.lk-tool-detail pre {
  max-height: 180px;
  margin: 6px 0 0;
  padding: 8px;
  overflow: auto;
  border-radius: 7px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  font-size: 11px;
  white-space: pre-wrap;
  word-break: break-all;
}
.lk-tool-preview {
  margin-top: 6px;
  color: var(--lk-text-muted);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}
.lk-confirm-actions {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
.lk-confirm-btn {
  height: 28px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-confirm-btn.primary {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
  color: #fff;
}
.lk-artifacts {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 10px;
}
.lk-artifact-card {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
}
.lk-artifact-card.clickable {
  cursor: pointer;
  transition: border-color 0.15s, background-color 0.15s;
}
.lk-artifact-card.clickable:hover {
  border-color: var(--lk-accent);
  background: var(--lk-surface-alt);
}
.lk-artifact-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 9px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-artifact-info {
  min-width: 0;
  flex: 1;
}
.lk-artifact-name {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-artifact-meta {
  margin-top: 2px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-artifact-ops {
  display: flex;
  flex: none;
  gap: 6px;
}
.lk-artifact-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 9px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-artifact-btn:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-artifact-btn.primary {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-msg-error {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
  padding: 6px 10px;
  border-radius: 8px;
  background: rgb(239 68 68 / 8%);
  color: var(--el-color-danger);
  font-size: 12px;
}
.lk-msg-aborted {
  margin-top: 6px;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-msg-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
  color: var(--lk-text-muted);
}
.lk-msg-actions button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-msg-actions button:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-msg-time {
  font-size: 11px;
}
@keyframes lk-msg-flash {
  0% {
    background: color-mix(in srgb, var(--lk-accent) 16%, transparent);
  }
  100% {
    background: transparent;
  }
}
.lk-msg.lk-msg-flash {
  border-radius: 10px;
  animation: lk-msg-flash 1.8s ease-out;
}
.lk-chat-foot {
  flex: none;
  padding: 8px 24px 14px;
  background: linear-gradient(to bottom, transparent, var(--lk-bg) 24%);
}
.lk-chat-foot-inner {
  width: 100%;
  max-width: 860px;
  margin: 0 auto;
}
@media (max-width: 720px) {
  .lk-chat-inner {
    padding: 16px 12px 12px;
  }
  .lk-chat-foot {
    padding: 6px 10px 12px;
  }
  .lk-msg-user-wrap {
    max-width: 92%;
  }
  .lk-artifact-card {
    flex-wrap: wrap;
  }
}
</style>

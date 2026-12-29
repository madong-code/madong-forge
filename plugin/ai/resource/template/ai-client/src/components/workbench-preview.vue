<script setup lang="ts">
import type { AiFileItem, AiFilePreview } from '../api'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  Copy,
  Download,
  ExternalLink,
  Eye,
  FileCode,
  FileText,
  Globe,
  History,
  Loader2,
  Maximize2,
  Minimize2,
  Plus,
  RotateCw,
  SquarePen,
  X,
} from 'lucide-vue-next'
import { downloadCode, renderMarkdown } from '../utils/markdown'
import { extLabel, formatSize, parseStatusText } from '../utils/format'
import { AUTH_TOKEN_REFRESHED_EVENT, getToken, resolveAssetUrl } from '../config'
import { t } from '../composables/use-i18n'

const props = defineProps<{
  visible: boolean
  fullscreen: boolean
  loading: boolean
  data: AiFilePreview | null
  file: AiFileItem | null
  blobUrl: string
  error?: string
  tabs: Array<{ id: string; name: string; loading?: boolean; kind?: 'file' | 'browser' }>
  activeId: string
  activeKind?: 'file' | 'browser'
  browserUrl?: string
  browserAddress?: string
  browserCanBack?: boolean
  browserCanForward?: boolean
  browserReloadKey?: number
  editable?: boolean
}>()

const emit = defineEmits<{
  close: []
  'toggle-fullscreen': []
  download: [payload: { id: string; name: string }]
  'select-tab': [id: string]
  'close-tab': [id: string]
  'new-tab': []
  retry: []
  'show-versions': []
  'edit-file': []
  'update:browser-address': [value: string]
  'browser-go': [value: string]
  'browser-back': []
  'browser-forward': []
  'browser-reload': []
  'browser-open-external': []
}>()

const title = computed(() => props.data?.name || props.file?.name || t('file.preview_title'))
const browserFrameLoading = ref(false)
const startInputRef = ref<HTMLInputElement | null>(null)
const browserTitle = computed(() => {
  if (!props.browserUrl) return t('menu.new_tab_name')
  try {
    return new URL(props.browserUrl).hostname.replace(/^www\./i, '') || props.browserUrl
  } catch {
    return props.browserUrl
  }
})

watch(
  () => [props.browserUrl, props.browserReloadKey, props.activeKind],
  () => {
    if (props.activeKind === 'browser' && props.browserUrl) {
      browserFrameLoading.value = true
    } else {
      browserFrameLoading.value = false
    }
  },
  { immediate: true },
)

function onAddressInput(event: Event) {
  emit('update:browser-address', (event.target as HTMLInputElement).value)
}

function onAddressSubmit() {
  emit('browser-go', props.browserAddress || '')
}

function onAddressFocus(event: FocusEvent) {
  const el = event.target as HTMLInputElement
  requestAnimationFrame(() => el.select())
}

watch(
  () => [props.visible, props.activeId, props.activeKind, props.browserUrl],
  () => {
    if (props.visible && props.activeKind === 'browser' && !props.browserUrl) {
      nextTick(() => startInputRef.value?.focus())
    }
  },
)

const previewTable = computed(() => {
  const data = props.data
  if (!data) return null
  if (data.table && Array.isArray(data.table.headers)) return data.table
  if (data.preview_type === 'table' && data.content) {
    const lines = data.content.split(/\r?\n/).filter((l) => l.trim() !== '')
    if (!lines.length) return null
    const first = lines[0]!
    const delimiter = first.includes('\t') ? '\t' : ','
    const splitLine = (line: string) => {
      if (delimiter === '\t') return line.split('\t')
      const out: string[] = []
      let cur = ''
      let quoted = false
      for (let i = 0; i < line.length; i++) {
        const ch = line[i]!
        if (ch === '"') {
          if (quoted && line[i + 1] === '"') {
            cur += '"'
            i++
          } else {
            quoted = !quoted
          }
        } else if (ch === ',' && !quoted) {
          out.push(cur)
          cur = ''
        } else {
          cur += ch
        }
      }
      out.push(cur)
      return out
    }
    const headers = splitLine(first).map((c) => c.replace(/^"|"$/g, ''))
    const rows = lines.slice(1, 301).map((line) => splitLine(line).map((c) => c.replace(/^"|"$/g, '')))
    return { headers, rows, total_rows: Math.max(0, lines.length - 1), truncated: lines.length > 301 }
  }
  return null
})

// pdf/video 等流式预览地址为后端相对路径，需拼接服务器地址；iframe/video 无法携带 Authorization 头，
// 按核心 CurrentMember 约定以 query token=Bearer xxx 鉴权；令牌无感刷新后同步重算 URL
const tokenVersion = ref(0)
const onTokenRefreshed = () => {
  tokenVersion.value += 1
}
onMounted(() => window.addEventListener(AUTH_TOKEN_REFRESHED_EVENT, onTokenRefreshed))
onUnmounted(() => window.removeEventListener(AUTH_TOKEN_REFRESHED_EVENT, onTokenRefreshed))

const mediaUrl = computed(() => {
  void tokenVersion.value
  const base = resolveAssetUrl(props.data?.url || '')
  if (!base) return ''
  const token = getToken()
  if (!token) return base
  const sep = base.includes('?') ? '&' : '?'
  return `${base}${sep}token=${encodeURIComponent(`Bearer ${token}`)}`
})

// markdown 预览支持 渲染/原文 切换，切换文件或重开预览时回到渲染视图
const mdShowRaw = ref(false)
watch(
  () => props.data?.id,
  () => {
    mdShowRaw.value = false
  },
)

// PDF 用 FitH 按宽度铺满内容区（纵向滚动），消除查看器默认「适合页面」留下的黑边
const pdfUrl = computed(() => (mediaUrl.value ? `${mediaUrl.value}#view=FitH` : ''))

const prettyJson = computed(() => {
  if (!props.data?.content) return ''
  try {
    return JSON.stringify(JSON.parse(props.data.content), null, 2)
  } catch {
    return props.data.content
  }
})

function onMdClick(event: MouseEvent) {
  const target = (event.target as HTMLElement)?.closest('.lk-code-dl') as HTMLElement | null
  if (target) downloadCode(target)
}

async function copyContent() {
  const text = props.data?.content || ''
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('file.copied'))
  } catch {
    ElMessage.warning(t('file.copy_failed'))
  }
}

function download() {
  const id = String(props.data?.id || props.file?.id || '')
  const name = String(props.data?.name || props.file?.name || 'file')
  if (!id) return
  emit('download', { id, name })
}

function parseStatusLabel(): string {
  const data = props.data
  if (!data) return ''
  if (data.kind === 'artifact') return t('file.artifact_short')
  return parseStatusText(data.parse_status)
}
</script>

<template>
  <div
    class="lk-preview-panel"
    :class="{ fullscreen: props.fullscreen, 'lk-pdf-mode': props.data?.preview_type === 'pdf' }"
  >
    <div class="lk-preview-tabs">
      <div
        v-for="tab in props.tabs"
        :key="tab.id"
        class="lk-preview-tab"
        :class="{ active: tab.id === props.activeId, 'lk-preview-tab-browser': tab.kind === 'browser' }"
        :title="tab.name"
        @click="emit('select-tab', tab.id)"
      >
        <Loader2 v-if="tab.loading" :size="12" class="lk-spin lk-preview-tab-icon" />
        <Globe v-else-if="tab.kind === 'browser'" :size="12" class="lk-preview-tab-icon" />
        <FileText v-else :size="12" class="lk-preview-tab-icon" />
        <span class="lk-preview-tab-name">{{ tab.name }}</span>
        <button
          type="button"
          class="lk-preview-tab-close"
          :title="t('file.close_tab')"
          @click.stop="emit('close-tab', tab.id)"
        >
          <X :size="11" />
        </button>
      </div>
      <button
        type="button"
        class="lk-preview-tab-add"
        :title="t('file.new_browser_tab')"
        @click="emit('new-tab')"
      >
        <Plus :size="14" />
      </button>
    </div>

    <header v-if="props.activeKind === 'browser'" class="lk-browser-bar">
      <div class="lk-browser-nav">
        <button
          type="button"
          class="lk-nav-btn"
          :disabled="!props.browserCanBack"
          :title="t('file.back')"
          @click="emit('browser-back')"
        >
          <ArrowLeft :size="15" />
        </button>
        <button
          type="button"
          class="lk-nav-btn"
          :disabled="!props.browserCanForward"
          :title="t('file.forward')"
          @click="emit('browser-forward')"
        >
          <ArrowRight :size="15" />
        </button>
      </div>
      <form class="lk-browser-address" @submit.prevent="onAddressSubmit">
        <Globe :size="14" class="lk-browser-address-icon" />
        <input
          :value="props.browserAddress"
          type="text"
          :placeholder="t('file.search_or_url')"
          spellcheck="false"
          @input="onAddressInput"
          @focus="onAddressFocus"
        >
      </form>
      <div class="lk-preview-actions">
        <button
          type="button"
          class="lk-tool-icon"
          :disabled="!props.browserUrl"
          :title="t('common.refresh')"
          @click="emit('browser-reload')"
        >
          <RotateCw :size="15" :class="{ 'lk-spin': browserFrameLoading }" />
        </button>
        <button
          type="button"
          class="lk-tool-icon"
          :disabled="!props.browserUrl"
          :title="t('file.open_external')"
          @click="emit('browser-open-external')"
        >
          <ExternalLink :size="15" />
        </button>
        <button
          type="button"
          class="lk-tool-icon"
          :title="props.fullscreen ? t('file.exit_fullscreen_hint') : t('file.fullscreen_hint')"
          @click="emit('toggle-fullscreen')"
        >
          <Minimize2 v-if="props.fullscreen" :size="15" />
          <Maximize2 v-else :size="15" />
        </button>
        <button
          type="button"
          class="lk-tool-icon close"
          :title="t('file.collapse_panel')"
          @click="emit('close')"
        >
          <X :size="16" />
        </button>
      </div>
    </header>

    <header v-else class="lk-preview-head">
      <div class="lk-preview-head-main" :title="title">
        <span class="lk-preview-file-icon"><FileText :size="13" /></span>
        <div class="lk-preview-meta">
          <span class="accent">{{ extLabel(props.data?.ext || '') }}</span>
          <span class="lk-dot" />
          <span>{{ formatSize(props.data?.size || 0) }}</span>
          <span class="lk-dot" />
          <span>{{ parseStatusLabel() }}</span>
          <template v-if="props.data?.truncated">
            <span class="lk-dot" />
            <span class="warning">{{ t('file.truncated') }}</span>
          </template>
        </div>
      </div>
      <div class="lk-preview-actions">
        <button
          v-if="props.editable && props.data?.id"
          type="button"
          class="lk-tool-icon"
          :title="t('file.editor_edit')"
          @click="emit('edit-file')"
        >
          <SquarePen :size="16" />
        </button>
        <button
          v-if="props.data?.kind === 'artifact'"
          type="button"
          class="lk-tool-icon"
          :title="t('file.version_history_btn')"
          @click="emit('show-versions')"
        >
          <History :size="16" />
        </button>
        <button
          v-if="props.data?.content"
          type="button"
          class="lk-tool-icon"
          :title="t('file.copy_content')"
          @click="copyContent"
        >
          <Copy :size="16" />
        </button>
        <button
          type="button"
          class="lk-tool-icon"
          :title="t('file.download_original')"
          @click="download"
        >
          <Download :size="16" />
        </button>
        <button
          type="button"
          class="lk-tool-icon"
          :title="props.fullscreen ? t('file.exit_fullscreen_hint') : t('file.fullscreen_hint')"
          @click="emit('toggle-fullscreen')"
        >
          <Minimize2 v-if="props.fullscreen" :size="16" />
          <Maximize2 v-else :size="16" />
        </button>
        <button
          type="button"
          class="lk-tool-icon close"
          :title="t('file.collapse_panel')"
          @click="emit('close')"
        >
          <X :size="16" />
        </button>
      </div>
    </header>

    <div
      class="lk-preview-body"
      :class="{
        'lk-browser-body': props.activeKind === 'browser',
        'lk-embed-body': props.activeKind !== 'browser' && props.data?.preview_type === 'pdf',
      }"
    >
      <template v-if="props.activeKind === 'browser'">
        <div v-if="!props.browserUrl" class="lk-browser-empty">
          <span class="lk-browser-empty-icon"><Globe :size="30" /></span>
          <div class="lk-browser-empty-title">{{ t('file.search_or_url') }}</div>
          <form class="lk-browser-start-form" @submit.prevent="onAddressSubmit">
            <Globe :size="16" class="lk-browser-start-icon" />
            <input
              ref="startInputRef"
              :value="props.browserAddress"
              type="text"
              :placeholder="t('file.enter_url_placeholder')"
              spellcheck="false"
              @input="onAddressInput"
              @focus="onAddressFocus"
            >
            <button
              type="submit"
              class="lk-browser-start-go"
              :disabled="!props.browserAddress"
              :title="t('file.go')"
            >
              <ArrowRight :size="16" />
            </button>
          </form>
          <div class="lk-browser-empty-desc">{{ t('file.empty_browser_desc') }}</div>
        </div>
        <div v-else class="lk-browser-frame-wrap">
          <iframe
            :key="props.browserReloadKey"
            class="lk-browser-frame"
            :src="props.browserUrl"
            :title="browserTitle"
            sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox"
            referrerpolicy="no-referrer"
            @load="browserFrameLoading = false"
          />
          <div class="lk-browser-frame-tip">
            {{ t('file.embed_blocked') }}
          </div>
        </div>
      </template>

      <template v-else>
      <div v-if="props.loading" class="lk-preview-state">
        <Loader2 :size="20" class="lk-spin" />
        {{ t('file.loading_preview') }}
      </div>

      <div v-else-if="props.error" class="lk-preview-state error">
        <AlertCircle :size="20" />
        {{ props.error }}
        <button type="button" class="lk-preview-retry-btn" @click="emit('retry')">
          {{ t('file.reload') }}
        </button>
      </div>

      <template v-else-if="props.data">
        <div
          v-if="props.data.preview_type === 'markdown'"
          class="lk-md-toggle"
          role="tablist"
        >
          <button
            type="button"
            class="lk-md-toggle-btn"
            :class="{ active: !mdShowRaw }"
            @click="mdShowRaw = false"
          >
            <Eye :size="13" />
            {{ t('file.rendered') }}
          </button>
          <button
            type="button"
            class="lk-md-toggle-btn"
            :class="{ active: mdShowRaw }"
            @click="mdShowRaw = true"
          >
            <FileCode :size="13" />
            {{ t('file.raw') }}
          </button>
        </div>

        <div
          v-if="props.data.preview_type === 'markdown' && !mdShowRaw"
          class="lk-preview-content lk-md"
          @click="onMdClick"
          v-html="renderMarkdown(props.data.content)"
        />

        <pre
          v-else-if="props.data.preview_type === 'markdown' && mdShowRaw"
          class="lk-preview-pre"
        >{{ props.data.content }}</pre>

        <iframe
          v-else-if="props.data.preview_type === 'html'"
          class="lk-preview-iframe"
          :srcdoc="props.data.content"
          sandbox="allow-scripts allow-forms allow-popups"
          :title="t('file.html_preview')"
        />

        <div v-else-if="props.data.preview_type === 'table'" class="lk-preview-table-wrap">
          <div v-if="!previewTable" class="lk-preview-state">{{ t('file.no_table') }}</div>
          <template v-else>
            <div class="lk-table-info">
              {{ t('file.table_summary', { rows: previewTable.total_rows, cols: previewTable.headers.length }) }}
              <span v-if="previewTable.truncated">{{ t('file.table_preview_rows', { n: previewTable.rows.length }) }}</span>
            </div>
            <table class="lk-preview-table">
              <thead>
                <tr>
                  <th v-for="(header, hi) in previewTable.headers" :key="hi">{{ header || t('file.column', { n: hi + 1 }) }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(row, ri) in previewTable.rows" :key="ri">
                  <td v-for="(cell, ci) in row" :key="ci">{{ cell }}</td>
                </tr>
              </tbody>
            </table>
          </template>
        </div>

        <pre
          v-else-if="props.data.preview_type === 'json'"
          class="lk-preview-pre"
        >{{ prettyJson }}</pre>

        <div v-else-if="props.data.preview_type === 'image'" class="lk-preview-image-wrap">
          <img v-if="props.blobUrl" :src="props.blobUrl" :alt="props.data.name" class="lk-preview-image">
          <div v-else class="lk-preview-state">{{ t('file.image_failed') }}</div>
        </div>

        <iframe
          v-else-if="props.data.preview_type === 'pdf'"
          class="lk-preview-iframe lk-preview-pdf"
          :src="pdfUrl"
          :title="t('file.pdf_preview')"
        />

        <div v-else-if="props.data.preview_type === 'video'" class="lk-preview-video-wrap">
          <video
            v-if="mediaUrl"
            :key="mediaUrl"
            class="lk-preview-video"
            :src="mediaUrl"
            controls
            preload="metadata"
          />
          <div v-else class="lk-preview-state">{{ t('file.video_failed') }}</div>
          <div class="lk-preview-html-tip">{{ t('file.video_tip') }}</div>
        </div>

        <pre
          v-else
          class="lk-preview-pre"
        >{{ props.data.content || t('file.unsupported_preview') }}</pre>

        <div v-if="props.data.preview_type === 'html'" class="lk-preview-html-tip">
          {{ t('file.html_sandbox_tip') }}
        </div>
      </template>

      <div v-else class="lk-preview-state">
        <span class="lk-preview-empty-icon"><FileText :size="22" /></span>
        <span>{{ t('file.empty_preview_click') }}</span>
      </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.lk-preview-panel {
  container-type: inline-size;
  display: flex;
  width: 100%;
  height: 100%;
  min-height: 0;
  flex-direction: column;
  background: var(--lk-surface);
  color: var(--lk-text);
}
.lk-preview-tabs {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  padding: 8px 10px 6px;
  background: var(--lk-surface-alt);
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}
.lk-preview-tabs::-webkit-scrollbar {
  display: none;
}
.lk-preview-tab {
  display: inline-flex;
  max-width: 196px;
  height: 34px;
  flex: none;
  align-items: center;
  gap: 6px;
  padding: 0 6px 0 10px;
  border: 1px solid transparent;
  border-radius: 10px;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  transition: background-color 0.15s, color 0.15s, border-color 0.15s, box-shadow 0.15s;
}
.lk-preview-tab:hover {
  background: rgb(255 255 255 / 65%);
  color: var(--lk-text);
}
.dark .lk-preview-tab:hover {
  background: rgb(255 255 255 / 6%);
}
.lk-preview-tab.active {
  border-color: var(--lk-border);
  background: var(--lk-surface);
  color: var(--lk-text);
  font-weight: 550;
  box-shadow: 0 1px 4px rgb(15 23 42 / 8%);
}
.lk-preview-tab-icon {
  flex: none;
  color: #3b82f6;
}
.lk-preview-tab-browser .lk-preview-tab-icon {
  color: var(--lk-accent);
}
.lk-preview-tab-name {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-preview-tab-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  flex: none;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  opacity: 0.6;
  transition: background-color 0.15s, opacity 0.15s, color 0.15s;
}
.lk-preview-tab:hover .lk-preview-tab-close,
.lk-preview-tab.active .lk-preview-tab-close {
  opacity: 1;
}
.lk-preview-tab-close:hover {
  background: rgb(239 68 68 / 12%);
  color: #dc2626;
}
.lk-preview-tab-add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: none;
  border: none;
  border-radius: 9px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s, box-shadow 0.15s;
}
.lk-preview-tab-add:hover {
  background: var(--lk-surface);
  color: var(--lk-accent);
  box-shadow: 0 1px 3px rgb(15 23 42 / 6%);
}
.lk-preview-head,
.lk-browser-bar {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 2px 8px 6px 10px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
  box-sizing: border-box;
}
.lk-preview-head {
  min-height: 34px;
}
.lk-preview-head-main {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  flex: 1;
}
.lk-preview-file-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  flex: none;
  border-radius: 7px;
  background: linear-gradient(135deg, rgb(59 130 246 / 16%), rgb(99 102 241 / 12%));
  color: #3b82f6;
}
.lk-preview-meta {
  display: flex;
  align-items: center;
  gap: 5px;
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 11px;
  white-space: nowrap;
}
.lk-preview-meta .lk-dot {
  width: 2px;
  height: 2px;
  flex: none;
  border-radius: 50%;
  background: var(--lk-text-muted);
  opacity: 0.6;
}
.lk-preview-meta .accent {
  color: var(--lk-accent);
}
.lk-preview-meta .warning {
  color: #b45309;
}
.lk-preview-actions {
  display: flex;
  flex: none;
  align-items: center;
  gap: 2px;
}
.lk-tool-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex: none;
  border: none;
  border-radius: 10px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
}
.lk-tool-icon:hover {
  background: var(--lk-surface);
  color: var(--lk-text);
}
.lk-tool-icon:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}
.lk-tool-icon:disabled:hover {
  background: transparent;
  color: var(--lk-text-muted);
}
.lk-tool-icon.close:hover {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-browser-bar {
  justify-content: flex-start;
  gap: 6px;
  padding: 4px 10px 10px;
}
.lk-browser-nav {
  display: flex;
  flex: none;
  align-items: center;
  gap: 1px;
  padding: 2px;
  border: 1px solid var(--lk-border);
  border-radius: 999px;
  background: var(--lk-surface);
}
.lk-nav-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
}
.lk-nav-btn:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-nav-btn:disabled {
  opacity: 0.3;
  cursor: not-allowed;
}
.lk-nav-btn:disabled:hover {
  background: transparent;
  color: var(--lk-text-soft);
}
.lk-browser-address {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: 34px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 999px;
  background: var(--lk-surface);
  transition: border-color 0.15s, box-shadow 0.15s;
}
.lk-browser-address:focus-within {
  border-color: var(--lk-accent);
  box-shadow: 0 0 0 3px rgb(99 102 241 / 10%);
}
.lk-browser-address-icon {
  flex: none;
  color: var(--lk-text-muted);
}
.lk-browser-address input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  outline: none;
  color: var(--lk-text);
  font-family: inherit;
  font-size: 12.5px;
}
.lk-browser-address input::placeholder {
  color: var(--lk-text-muted);
}
.lk-preview-body.lk-browser-body {
  gap: 0;
  padding: 0;
  overflow: hidden;
}
.lk-preview-body.lk-embed-body {
  gap: 0;
  padding: 0;
  overflow: hidden;
  /* PDF 查看器自带深色画布，内容区统一为深色避免浅色缝隙拼贴 */
  background: #1f2023;
}
.lk-preview-body.lk-embed-body .lk-preview-pdf {
  background: #1f2023;
}
/* PDF（含全屏）内容区均无边距；顶部标签栏/头部保持应用主题色 */
.lk-preview-panel.lk-pdf-mode .lk-preview-body.lk-embed-body {
  padding: 0;
}
.lk-browser-empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 48px 24px 72px;
  background: radial-gradient(ellipse 80% 46% at 50% 8%, rgb(99 102 241 / 7%), transparent 70%);
  color: var(--lk-text-muted);
  text-align: center;
}
.lk-browser-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  margin-bottom: 4px;
  border-radius: 20px;
  background: linear-gradient(135deg, rgb(99 102 241 / 15%), rgb(59 130 246 / 10%));
  color: var(--lk-accent);
  box-shadow: 0 8px 24px rgb(99 102 241 / 12%);
}
.lk-browser-empty-title {
  color: var(--lk-text);
  font-size: 17px;
  font-weight: 650;
  letter-spacing: -0.2px;
}
.lk-browser-start-form {
  display: flex;
  align-items: center;
  gap: 8px;
  width: min(420px, 100%);
  height: 48px;
  margin-top: 6px;
  padding: 0 8px 0 14px;
  border: 1px solid var(--lk-border);
  border-radius: 16px;
  background: var(--lk-surface);
  box-shadow: 0 8px 28px rgb(15 23 42 / 6%);
  box-sizing: border-box;
  transition: border-color 0.15s, box-shadow 0.15s;
}
.lk-browser-start-form:focus-within {
  border-color: var(--lk-accent);
  box-shadow: 0 0 0 3px rgb(99 102 241 / 10%), 0 8px 28px rgb(15 23 42 / 6%);
}
.lk-browser-start-icon {
  flex: none;
  color: var(--lk-text-muted);
}
.lk-browser-start-form input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  outline: none;
  color: var(--lk-text);
  font-family: inherit;
  font-size: 13.5px;
}
.lk-browser-start-form input::placeholder {
  color: var(--lk-text-muted);
}
.lk-browser-start-go {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border: none;
  border-radius: 11px;
  background: var(--lk-accent);
  color: #fff;
  cursor: pointer;
  transition: background-color 0.15s, opacity 0.15s;
}
.lk-browser-start-go:hover {
  background: #5558e8;
}
.lk-browser-start-go:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.lk-browser-empty-desc {
  max-width: 340px;
  margin-top: 2px;
  color: var(--lk-text-muted);
  font-size: 12px;
  line-height: 1.6;
}
.lk-browser-frame-wrap {
  display: flex;
  flex: 1;
  min-height: 0;
  flex-direction: column;
  background: var(--lk-surface);
}
.lk-browser-frame {
  flex: 1;
  width: 100%;
  min-height: 0;
  border: none;
  background: #fff;
}
.lk-browser-frame-tip {
  flex: none;
  padding: 6px 12px;
  border-top: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-preview-body {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px 14px;
  overflow-y: auto;
  box-sizing: border-box;
}
.lk-preview-panel.fullscreen .lk-preview-body {
  padding: 14px 20px 20px;
}
.lk-preview-panel.fullscreen .lk-browser-body {
  padding: 0;
}
.lk-preview-panel.fullscreen .lk-preview-content {
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
}
.lk-preview-panel.fullscreen .lk-preview-table-wrap,
.lk-preview-panel.fullscreen .lk-preview-pre {
  max-width: 1400px;
  width: 100%;
  margin: 0 auto;
}
.lk-preview-state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 60px 12px;
  color: var(--lk-text-muted);
  font-size: 13px;
  text-align: center;
}
.lk-preview-state.error {
  color: #dc2626;
}
.lk-preview-retry-btn {
  margin-top: 4px;
  height: 30px;
  padding: 0 14px;
  border: 1px solid rgb(220 38 38 / 30%);
  border-radius: 8px;
  background: transparent;
  color: #dc2626;
  cursor: pointer;
  font-size: 12px;
}
.lk-preview-retry-btn:hover {
  background: rgb(239 68 68 / 8%);
}
.lk-preview-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 14px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-preview-content {
  flex: 1;
  min-width: 0;
}
.lk-md-toggle {
  display: inline-flex;
  flex: none;
  align-self: flex-start;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface-alt);
}
.lk-md-toggle-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 9px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  font-size: 11px;
  transition: background-color 0.15s, color 0.15s;
}
.lk-md-toggle-btn:hover {
  color: var(--lk-text);
}
.lk-md-toggle-btn.active {
  background: var(--lk-surface);
  color: var(--lk-accent);
  box-shadow: 0 1px 3px rgb(15 23 42 / 8%);
}
.lk-preview-iframe {
  flex: 1;
  width: 100%;
  min-height: 380px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: #fff;
}
.lk-preview-pdf {
  min-height: 0;
  height: 100%;
  border: none;
  border-radius: 0;
  background: #fff;
}
.lk-preview-html-tip {
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-preview-table-wrap {
  overflow: auto;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
}
.lk-table-info {
  padding: 8px 12px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-preview-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
.lk-preview-table th,
.lk-preview-table td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--lk-border);
  border-right: 1px solid var(--lk-border);
  color: var(--lk-text-soft);
  text-align: left;
  white-space: nowrap;
}
.lk-preview-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-weight: 600;
}
.lk-preview-table tr:last-child td {
  border-bottom: none;
}
.lk-preview-pre {
  flex: 1;
  margin: 0;
  padding: 14px 16px;
  overflow: auto;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 12px;
  line-height: 1.7;
  white-space: pre-wrap;
  word-break: break-word;
}
.lk-preview-image-wrap {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-height: 240px;
  padding: 12px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
}
.lk-preview-image {
  max-width: 100%;
  max-height: 68vh;
  border-radius: 8px;
  object-fit: contain;
}
.lk-preview-panel.fullscreen .lk-preview-image {
  max-height: calc(100vh - 160px);
}
.lk-preview-video-wrap {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
}
.lk-preview-video {
  width: 100%;
  max-width: 960px;
  max-height: 68vh;
  border-radius: 8px;
  background: #000;
}
.lk-preview-panel.fullscreen .lk-preview-video {
  max-height: calc(100vh - 190px);
}
</style>

<script setup lang="ts">
import type { AiFileItem } from '../api'
import {
  Download,
  Eye,
  FileCode2,
  FileText,
  Maximize2,
  Minimize2,
  RotateCw,
  Save,
  SquarePen,
  Table2,
  X,
} from 'lucide-vue-next'
import { t } from '../composables/use-i18n'

defineOptions({ name: 'WorkbenchFileEditor' })

withDefaults(defineProps<{
  tabs: AiFileItem[]
  activeId: string
  name: string
  content: string
  saved: string
  editing: boolean
  loading?: boolean
  saving?: boolean
  error?: string
  showPreviewButton?: boolean
  expandable?: boolean
  expanded?: boolean
}>(), {
  loading: false,
  saving: false,
  error: '',
  showPreviewButton: false,
  expandable: false,
  expanded: false,
})

const emit = defineEmits<{
  'select-tab': [file: AiFileItem]
  'close-tab': [id: string]
  'update:editing': [value: boolean]
  'update:content': [value: string]
  'toggle-expand': []
  save: []
  refresh: []
  download: []
  preview: []
}>()

function editorFileIcon(file: AiFileItem) {
  const ext = String(file.ext || '').toLowerCase()
  if (file.artifact_type === 'table' || ['csv', 'tsv', 'xlsx', 'xls'].includes(ext)) return Table2
  if (['html', 'htm', 'json', 'js', 'ts', 'css', 'xml', 'yml', 'svg'].includes(ext)) return FileCode2
  return FileText
}
</script>

<template>
  <div class="lk-file-editor-root">
    <div class="lk-file-editor-tabs">
      <div
        v-for="file in tabs"
        :key="file.id"
        class="lk-file-editor-tab"
        :class="{ active: String(file.id) === activeId }"
        :title="String(file.name)"
        role="button"
        tabindex="0"
        @click="emit('select-tab', file)"
        @keydown.enter.prevent="emit('select-tab', file)"
      >
        <component :is="editorFileIcon(file)" :size="13" class="lk-file-editor-tab-icon" />
        <span class="lk-file-editor-tab-name">{{ file.name }}</span>
        <button
          type="button"
          class="lk-file-editor-tab-close"
          :title="t('project.close_file')"
          @click.stop="emit('close-tab', String(file.id))"
        >
          <X :size="12" />
        </button>
      </div>
      <span v-if="!tabs.length" class="lk-file-editor-empty-tab">
        {{ t('project.open_file_hint') }}
      </span>
    </div>

    <div class="lk-file-editor">
      <div class="lk-file-editor-toolbar">
        <button
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn"
          :class="{ primary: editing }"
          :title="editing ? t('file.editor_cancel') : t('file.editor_edit')"
          :aria-label="editing ? t('file.editor_cancel') : t('file.editor_edit')"
          :disabled="!activeId || loading || saving"
          @click="emit('update:editing', !editing)"
        >
          <X v-if="editing" :size="14" />
          <SquarePen v-else :size="14" />
        </button>
        <button
          v-if="editing"
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn primary"
          :title="saving ? t('file.editor_saving') : t('file.editor_save')"
          :aria-label="saving ? t('file.editor_saving') : t('file.editor_save')"
          :disabled="saving"
          @click="emit('save')"
        >
          <Save :size="14" />
        </button>
        <button
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn"
          :title="t('file.editor_refresh')"
          :aria-label="t('file.editor_refresh')"
          :disabled="!activeId || loading"
          @click="emit('refresh')"
        >
          <RotateCw :size="14" />
        </button>
        <button
          v-if="activeId"
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn"
          :title="t('file.download')"
          :aria-label="t('file.download')"
          @click="emit('download')"
        >
          <Download :size="14" />
        </button>
        <button
          v-if="showPreviewButton && activeId"
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn"
          :title="t('file.preview')"
          :aria-label="t('file.preview')"
          @click="emit('preview')"
        >
          <Eye :size="14" />
        </button>
        <button
          v-if="expandable"
          type="button"
          class="lk-file-editor-btn lk-file-editor-icon-btn"
          :title="expanded ? t('file.exit_fullscreen_hint') : t('file.fullscreen_hint')"
          :aria-label="expanded ? t('file.exit_fullscreen_hint') : t('file.fullscreen_hint')"
          @click="emit('toggle-expand')"
        >
          <Minimize2 v-if="expanded" :size="14" />
          <Maximize2 v-else :size="14" />
        </button>
        <span v-if="content !== saved" class="lk-file-editor-version">
          {{ t('file.editor_dirty') }}
        </span>
      </div>
      <div v-if="error" class="lk-file-editor-error">{{ error }}</div>
      <div v-if="loading" class="lk-file-editor-loading">{{ t('chat.loading_messages') }}</div>
      <textarea
        v-else-if="editing"
        :value="content"
        class="lk-file-editor-textarea"
        spellcheck="false"
        @input="emit('update:content', ($event.target as HTMLTextAreaElement).value)"
      />
      <pre v-else class="lk-file-editor-code"><code>{{ content || t('file.editor_empty') }}</code></pre>
    </div>
  </div>
</template>

<style scoped>
.lk-file-editor-root {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  background: var(--lk-bg);
  overflow: hidden;
}
.lk-file-editor-tabs {
  display: flex;
  height: 36px;
  flex: none;
  align-items: stretch;
  gap: 0;
  padding: 0 6px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
  overflow-x: auto;
  overflow-y: hidden;
}
.lk-file-editor-tab {
  display: inline-flex;
  min-width: 0;
  max-width: 190px;
  align-items: center;
  gap: 6px;
  padding: 0 6px 0 10px;
  border: none;
  border-right: 1px solid var(--lk-border);
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  white-space: nowrap;
}
.lk-file-editor-tab:hover {
  background: var(--lk-surface);
  color: var(--lk-text);
}
.lk-file-editor-tab.active {
  border-bottom-color: var(--lk-accent);
  background: var(--lk-bg);
  color: var(--lk-accent);
}
.lk-file-editor-tab-icon {
  flex: none;
  opacity: 0.75;
}
.lk-file-editor-tab.active .lk-file-editor-tab-icon {
  opacity: 1;
}
.lk-file-editor-tab-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-file-editor-tab-close {
  display: inline-flex;
  width: 18px;
  height: 18px;
  flex: none;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  opacity: 0;
}
.lk-file-editor-tab:hover .lk-file-editor-tab-close,
.lk-file-editor-tab.active .lk-file-editor-tab-close {
  opacity: 1;
}
.lk-file-editor-tab-close:hover {
  background: var(--lk-border);
  color: var(--lk-text);
}
.lk-file-editor-empty-tab {
  align-self: center;
  padding-left: 8px;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-file-editor {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  background: var(--lk-bg);
  overflow: hidden;
}
.lk-file-editor-toolbar {
  display: flex;
  min-height: 40px;
  flex: none;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  padding: 5px 10px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
}
.lk-file-editor-btn {
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 11.5px;
  white-space: nowrap;
}
.lk-file-editor-btn:hover:not(:disabled) {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-file-editor-btn.primary {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
  color: #fff;
}
.lk-file-editor-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.lk-file-editor-icon-btn {
  display: inline-flex;
  width: 28px;
  align-items: center;
  justify-content: center;
  padding: 0;
}
.lk-file-editor-version {
  overflow: hidden;
  min-width: 0;
  margin-right: auto;
  color: var(--lk-text-muted);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-file-editor-error {
  padding: 6px 10px;
  background: color-mix(in srgb, #ef4444 10%, transparent);
  color: #ef4444;
  font-size: 11.5px;
}
.lk-file-editor-loading,
.lk-file-editor-code,
.lk-file-editor-textarea {
  min-height: 0;
  margin: 0;
  flex: 1;
  padding: 14px 18px;
  border: none;
  outline: none;
  background: var(--lk-bg);
  color: var(--lk-text);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.65;
  overflow: auto;
}
.lk-file-editor-textarea {
  resize: none;
}
</style>

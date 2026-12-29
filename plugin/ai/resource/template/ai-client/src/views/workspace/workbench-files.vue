<script setup lang="ts">
import type { AiFileItem } from '../../api'
import { computed, ref } from 'vue'
import { ElPagination } from 'element-plus'
import {
  BarChart3,
  Download,
  Eye,
  FileCode2,
  FileSpreadsheet,
  FileText,
  Folder,
  FolderDown,
  Presentation,
  RefreshCw,
  Search,
  Table2,
  Trash2,
  Upload,
} from 'lucide-vue-next'
import { extLabel, formatSize, formatTime, isImageFile, parseStatusText } from '../../utils/format'
import { t } from '../../composables/use-i18n'

const props = defineProps<{
  files: AiFileItem[]
  loading: boolean
  total: number
  filter: { kind: string; keyword: string; page: number; limit: number }
  accept?: string
  currentProject?: { id: string | number; name: string } | null
}>()

const emit = defineEmits<{
  'update:kind': [kind: string]
  'update:keyword': [keyword: string]
  search: []
  'page-change': [page: number]
  refresh: []
  upload: [files: File[]]
  preview: [file: AiFileItem]
  download: [file: AiFileItem]
  remove: [file: AiFileItem]
  reparse: [file: string]
  'use-file': [file: AiFileItem, domain: string]
  'download-project': []
}>()

const uploadInputRef = ref<HTMLInputElement | null>(null)

const tabs = computed(() => [
  { label: t('common.all'), value: '' },
  { label: t('file.kind_upload'), value: 'upload' },
  { label: t('file.kind_artifact'), value: 'artifact' },
])

const keywordProxy = computed({
  get: () => props.filter.keyword,
  set: (value: string) => emit('update:keyword', value),
})

const stats = computed(() => {
  const uploads = props.files.filter((f) => f.kind === 'upload').length
  const artifacts = props.files.filter((f) => f.kind === 'artifact').length
  return { uploads, artifacts }
})

// 目录化产物（css/style.css 等）按一级目录分组展示；无目录化文件时全部归入 root 扁平网格
const fileGroups = computed(() => {
  const root = { dir: '', files: [] as AiFileItem[] }
  const map = new Map<string, AiFileItem[]>()
  for (const f of props.files) {
    if (!String(f.name).includes('/')) {
      root.files.push(f)
      continue
    }
    const dir = String(f.name).split('/')[0]!
    const arr = map.get(dir) || []
    arr.push(f)
    map.set(dir, arr)
  }
  const dirs = [...map.entries()]
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([dir, files]) => ({ dir, files }))
  return { root, dirs }
})

function onUploadClick() {
  uploadInputRef.value?.click()
}

function onUploadChange(event: Event) {
  const target = event.target as HTMLInputElement
  const list = target.files ? Array.from(target.files) : []
  if (list.length) emit('upload', list)
  target.value = ''
}

function fileIcon(file: AiFileItem) {
  if (file.kind === 'artifact') {
    if (file.artifact_type === 'table') return Table2
    if (file.artifact_type === 'html') return FileCode2
    return FileText
  }
  const ext = String(file.ext || '').toLowerCase()
  if (['csv', 'tsv', 'xlsx'].includes(ext)) return Table2
  if (['xls'].includes(ext)) return FileSpreadsheet
  if (['pptx', 'ppt'].includes(ext)) return Presentation
  if (['json', 'html', 'htm'].includes(ext)) return FileCode2
  return FileText
}

function fileColor(file: AiFileItem): { color: string; bg: string } {
  if (isImageFile(file)) return { color: '#8b5cf6', bg: 'rgb(139 92 246 / 12%)' }
  const ext = String(file.ext || '').toLowerCase()
  if (['csv', 'tsv', 'xlsx', 'xls'].includes(ext)) return { color: '#10b981', bg: 'rgb(16 185 129 / 12%)' }
  if (['docx', 'md', 'txt'].includes(ext)) return { color: '#6366f1', bg: 'rgb(99 102 241 / 12%)' }
  if (['html', 'htm', 'json'].includes(ext)) return { color: '#0ea5e9', bg: 'rgb(14 165 233 / 12%)' }
  if (['pptx', 'ppt'].includes(ext)) return { color: '#f97316', bg: 'rgb(249 115 22 / 12%)' }
  return { color: '#64748b', bg: 'rgb(100 116 139 / 12%)' }
}

function isDataFile(file: AiFileItem): boolean {
  const ext = String(file.ext || '').toLowerCase()
  return ['csv', 'tsv', 'xlsx', 'json'].includes(ext)
}

function onSearch() {
  emit('search')
}

function onClear() {
  emit('update:keyword', '')
  emit('search')
}

function onPageChange(page: number) {
  emit('page-change', page)
}
</script>

<template>
  <div class="lk-files">
    <div class="lk-files-inner">
      <div class="lk-files-head">
        <div>
          <h2 class="lk-files-title">{{ t('file.title') }}</h2>
          <p class="lk-files-sub">
            {{ t('file.sub') }}
          </p>
        </div>
        <div class="lk-files-actions">
          <button
            v-if="currentProject"
            type="button"
            class="lk-btn accent"
            :title="t('file.download_zip_title')"
            @click="emit('download-project')"
          >
            <FolderDown :size="14" />
            {{ t('project.download_zip') }}
          </button>
          <div class="lk-search-box">
            <Search :size="14" />
            <input
              v-model="keywordProxy"
              type="text"
              :placeholder="t('file.search_placeholder')"
              @keyup.enter="onSearch"
            >
            <button v-if="keywordProxy" type="button" class="lk-search-clear" @click="onClear">{{ t('file.search_clear') }}</button>
          </div>
          <button type="button" class="lk-btn" :title="t('common.refresh')" @click="emit('refresh')">
            <RefreshCw :size="14" :class="{ 'lk-spin': loading }" />
          </button>
          <button type="button" class="lk-btn primary" @click="onUploadClick">
            <Upload :size="14" />
            {{ t('file.upload') }}
          </button>
          <input
            ref="uploadInputRef"
            type="file"
            multiple
            class="lk-hidden-input"
            :accept="accept"
            @change="onUploadChange"
          >
        </div>
      </div>

      <div class="lk-files-tabs">
        <button
          v-for="tab in tabs"
          :key="tab.value"
          type="button"
          class="lk-files-tab"
          :class="{ active: filter.kind === tab.value }"
          @click="emit('update:kind', tab.value)"
        >
          {{ tab.label }}
          <em v-if="tab.value === 'upload'">{{ stats.uploads }}</em>
          <em v-else-if="tab.value === 'artifact'">{{ stats.artifacts }}</em>
          <em v-else>{{ total }}</em>
        </button>
      </div>

      <div v-if="loading && !files.length" class="lk-files-state">
        <span>{{ t('file.loading') }}</span>
      </div>
      <div v-else-if="!files.length" class="lk-files-empty">
        <span class="lk-files-empty-icon"><Upload :size="22" /></span>
        <strong>{{ filter.keyword ? t('file.no_matching') : t('file.no_files') }}</strong>
        <p>{{ t('file.empty_hint') }}</p>
        <button type="button" class="lk-btn primary" @click="onUploadClick">
          <Upload :size="14" />
          {{ t('file.upload_first') }}
        </button>
      </div>
      <template v-else>
        <div
          v-for="group in [fileGroups.root, ...fileGroups.dirs].filter((g) => g.files.length)"
          :key="group.dir || '__root__'"
          :class="{ 'lk-file-dir': group.dir }"
        >
          <div v-if="group.dir" class="lk-file-dir-head">
            <Folder :size="14" />
            <span>{{ group.dir }}/</span>
            <em>{{ group.files.length }}</em>
          </div>
          <div class="lk-files-grid">
        <div
          v-for="file in group.files"
          :key="file.id"
          class="lk-file-card"
          :class="{ artifact: file.kind === 'artifact' }"
        >
          <div class="lk-file-top">
            <span class="lk-file-icon" :style="{ color: fileColor(file).color, background: fileColor(file).bg }">
              <component :is="fileIcon(file)" :size="20" />
            </span>
            <div class="lk-file-info">
              <div class="lk-file-name" :title="file.name">{{ file.name }}</div>
              <div class="lk-file-meta">
                {{ extLabel(file.ext) }} · {{ formatSize(file.size) }} · {{ formatTime(file.created_at) }}
              </div>
            </div>
          </div>

          <div class="lk-file-tags">
            <span class="lk-tag" :class="file.kind === 'artifact' ? 'accent' : 'plain'">
              {{ file.kind === 'artifact' ? t('file.kind_artifact_short') : t('file.kind_upload_short') }}
            </span>
            <span v-if="file.kind === 'artifact' && file.artifact_type" class="lk-tag plain">
              {{ file.artifact_type }}
            </span>
            <span
              v-if="file.kind === 'upload'"
              class="lk-tag"
              :class="{
                success: file.parse_status === 'ready',
                warning: file.parse_status === 'pending',
                danger: file.parse_status === 'failed',
                plain: file.parse_status === 'unsupported',
              }"
            >
              {{ parseStatusText(file.parse_status) }}
            </span>
          </div>

          <div class="lk-file-ops">
            <button type="button" class="lk-file-op" @click="emit('preview', file)">
              <Eye :size="13" />
              {{ t('file.preview') }}
            </button>
            <button type="button" class="lk-file-op" @click="emit('download', file)">
              <Download :size="13" />
              {{ t('file.download') }}
            </button>
            <button
              type="button"
              class="lk-file-op accent"
              @click="emit('use-file', file, isDataFile(file) ? 'report' : 'file')"
            >
              <BarChart3 v-if="isDataFile(file)" :size="13" />
              <FileText v-else :size="13" />
              {{ isDataFile(file) ? t('file.analyze') : t('file.use_in_chat_short') }}
            </button>
            <span class="lk-file-spacer" />
            <button
              v-if="file.kind === 'upload'"
              type="button"
              class="lk-file-icon-op"
              :title="t('file.reparse')"
              @click="emit('reparse', String(file.id))"
            >
              <RefreshCw :size="13" />
            </button>
            <button
              type="button"
              class="lk-file-icon-op danger"
              :title="t('file.delete')"
              @click="emit('remove', file)"
            >
              <Trash2 :size="13" />
            </button>
          </div>
        </div>
          </div>
        </div>
      </template>

      <div v-if="total > filter.limit" class="lk-files-pager">
        <ElPagination
          :current-page="filter.page"
          :page-size="filter.limit"
          :total="total"
          background
          layout="total, prev, pager, next"
          @current-change="onPageChange"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.lk-files {
  height: 100%;
  overflow-y: auto;
}
.lk-files-inner {
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
  padding: 24px 28px 40px;
  box-sizing: border-box;
}
.lk-files-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}
.lk-files-title {
  margin: 0;
  color: var(--lk-text);
  font-size: 20px;
  font-weight: 700;
}
.lk-files-sub {
  margin: 4px 0 0;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-files-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.lk-search-box {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface);
  color: var(--lk-text-muted);
}
.lk-search-box input {
  width: 170px;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-size: 12px;
}
.lk-search-clear {
  border: none;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  font-size: 11px;
}
.lk-search-clear:hover {
  color: var(--lk-accent);
}
.lk-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 34px;
  padding: 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  transition: all 0.15s;
}
.lk-btn:hover {
  border-color: rgb(99 102 241 / 35%);
  color: var(--lk-accent);
}
.lk-btn.primary {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
  color: #fff;
}
.lk-btn.primary:hover {
  background: #5558e8;
  color: #fff;
}
.lk-btn.accent {
  border-color: rgb(139 92 246 / 35%);
  color: #8b5cf6;
}
.lk-btn.accent:hover {
  border-color: #8b5cf6;
  background: rgb(139 92 246 / 8%);
}
.lk-hidden-input {
  display: none;
}
.lk-files-tabs {
  display: flex;
  gap: 6px;
  margin-bottom: 14px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--lk-border);
}
.lk-files-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 12px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
}
.lk-files-tab:hover {
  background: var(--lk-surface-alt);
}
.lk-files-tab.active {
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-files-tab em {
  padding: 0 5px;
  border-radius: 999px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 10px;
  font-style: normal;
}
.lk-files-tab.active em {
  background: rgb(99 102 241 / 16%);
  color: var(--lk-accent);
}
.lk-files-state,
.lk-files-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 70px 0;
  color: var(--lk-text-muted);
  font-size: 13px;
}
.lk-files-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  border-radius: 14px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-files-empty strong {
  color: var(--lk-text);
  font-size: 15px;
}
.lk-files-empty p {
  margin: 0 0 4px;
  font-size: 12px;
}
.lk-files-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}
.lk-file-dir {
  margin-bottom: 18px;
}
.lk-file-dir:last-child {
  margin-bottom: 0;
}
.lk-file-dir-head {
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 2px 2px 9px;
  color: var(--lk-text-soft);
  font-size: 12.5px;
  font-weight: 600;
}
.lk-file-dir-head em {
  padding: 0 6px;
  border-radius: 999px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-size: 10px;
  font-style: normal;
  font-weight: 500;
}
.lk-file-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border: 1px solid var(--lk-border);
  border-radius: 14px;
  background: var(--lk-surface);
  transition: border-color 0.18s, box-shadow 0.18s;
}
.lk-file-card:hover {
  border-color: rgb(99 102 241 / 35%);
  box-shadow: 0 8px 22px rgb(15 23 42 / 7%);
}
.lk-file-card.artifact {
  background: linear-gradient(180deg, rgb(99 102 241 / 4%), var(--lk-surface) 60%);
}
.lk-file-top {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}
.lk-file-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  flex: none;
  border-radius: 10px;
}
.lk-file-info {
  min-width: 0;
  flex: 1;
}
.lk-file-name {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-file-meta {
  margin-top: 3px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-file-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.lk-tag {
  padding: 2px 7px;
  border-radius: 6px;
  font-size: 10px;
}
.lk-tag.plain {
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
}
.lk-tag.accent {
  background: rgb(99 102 241 / 12%);
  color: var(--lk-accent);
}
.lk-tag.success {
  background: rgb(16 185 129 / 12%);
  color: #059669;
}
.lk-tag.warning {
  background: rgb(245 158 11 / 14%);
  color: #b45309;
}
.lk-tag.danger {
  background: rgb(239 68 68 / 12%);
  color: #dc2626;
}
.lk-file-ops {
  display: flex;
  align-items: center;
  gap: 4px;
  padding-top: 8px;
  border-top: 1px solid var(--lk-border);
}
.lk-file-op {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 11px;
}
.lk-file-op:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-file-op.accent {
  border-color: rgb(99 102 241 / 28%);
  color: var(--lk-accent);
}
.lk-file-spacer {
  flex: 1;
}
.lk-file-icon-op {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-file-icon-op:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-file-icon-op.danger:hover {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-files-pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 18px;
}
@media (max-width: 720px) {
  .lk-files-inner {
    padding: 16px 14px 30px;
  }
  .lk-search-box input {
    width: 120px;
  }
}
</style>

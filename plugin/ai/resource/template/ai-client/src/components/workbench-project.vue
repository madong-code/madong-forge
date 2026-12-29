<script setup lang="ts">
import type { AiFileItem } from '../api'
import { computed, onBeforeUnmount, ref } from 'vue'
import {
  ChevronDown,
  ChevronRight,
  Eye,
  FileCode2,
  FileSpreadsheet,
  FileText,
  Folder,
  FolderDown,
  FolderOpen,
  Presentation,
  RefreshCw,
  Table2,
} from 'lucide-vue-next'
import { extLabel, formatSize } from '../utils/format'
import { useI18n } from '../composables/use-i18n'

const { t } = useI18n()

const props = defineProps<{
  files: AiFileItem[]
  loading: boolean
  project: { id: string | number; name: string } | null
  activeId?: string
}>()

const emit = defineEmits<{
  open: [file: AiFileItem]
  preview: [file: AiFileItem]
  download: [file: AiFileItem]
  'download-project': []
  'open-files': []
  refresh: []
}>()

const PREVIEWABLE_EXTS = new Set([
  'html', 'htm', 'pdf', 'png', 'jpg', 'jpeg', 'webp', 'gif', 'bmp', 'svg',
  'md', 'csv', 'tsv', 'xlsx', 'xls', 'json', 'mp4', 'webm', 'mov', 'txt',
])
function isPreviewable(file: AiFileItem): boolean {
  return PREVIEWABLE_EXTS.has(String(file.ext || '').toLowerCase())
}

const contextMenu = ref<{ x: number; y: number; file: AiFileItem } | null>(null)
function onFileContext(event: MouseEvent, file: AiFileItem) {
  contextMenu.value = { x: event.clientX, y: event.clientY, file }
}
function closeContextMenu() {
  contextMenu.value = null
}
function onMenuOpen() {
  const file = contextMenu.value?.file
  closeContextMenu()
  if (file) emit('open', file)
}
function onMenuPreview() {
  const file = contextMenu.value?.file
  closeContextMenu()
  if (file) emit('preview', file)
}
function onMenuDownload() {
  const file = contextMenu.value?.file
  closeContextMenu()
  if (file) emit('download', file)
}
function onDocumentClick() {
  closeContextMenu()
}
function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') closeContextMenu()
}
document.addEventListener('click', onDocumentClick)
document.addEventListener('keydown', onDocumentKeydown)
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onDocumentKeydown)
})

// 目录化产物（css/style.css 等）按一级目录分组；无目录化文件时为单一根列表
const collapsedDirs = ref(new Set<string>())

const treeGroups = computed(() => {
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

const groups = computed(() =>
  [treeGroups.value.root, ...treeGroups.value.dirs].filter((g) => g.files.length),
)

function toggleDir(dir: string) {
  const set = new Set(collapsedDirs.value)
  if (set.has(dir)) set.delete(dir)
  else set.add(dir)
  collapsedDirs.value = set
}

function fileIcon(file: AiFileItem) {
  const ext = String(file.ext || '').toLowerCase()
  if (file.artifact_type === 'table' || ['csv', 'tsv', 'xlsx', 'xls'].includes(ext)) return Table2
  if (['html', 'htm', 'json', 'js', 'ts', 'css', 'xml', 'yml', 'svg'].includes(ext)) return FileCode2
  if (['pptx', 'ppt'].includes(ext)) return Presentation
  return FileText
}

function fileColor(file: AiFileItem): string {
  if (['png', 'jpg', 'jpeg', 'webp', 'gif', 'bmp', 'svg'].includes(String(file.ext || '').toLowerCase())) return '#8b5cf6'
  if (['csv', 'tsv', 'xlsx', 'xls'].includes(String(file.ext || '').toLowerCase())) return '#10b981'
  if (['html', 'htm', 'json'].includes(String(file.ext || '').toLowerCase())) return '#0ea5e9'
  return '#64748b'
}

function onFileClick(file: AiFileItem) {
  emit('open', file)
}
</script>

<template>
  <div class="lk-project">
    <div class="lk-project-head">
      <div class="lk-project-title">
        <span class="lk-project-icon"><FolderOpen :size="16" /></span>
        <div class="lk-project-name-wrap">
          <strong class="lk-project-name" :title="project?.name || t('project.workspace')">
            {{ project?.name || t('project.workspace') }}
          </strong>
          <span class="lk-project-sub">{{ t('project.file_count', { count: files.length }) }} · {{ t('project.tree_hint') }}</span>
        </div>
      </div>
      <div class="lk-project-actions">
        <button type="button" class="lk-p-btn" :title="t('project.refresh_files')" @click="emit('refresh')">
          <RefreshCw :size="13" :class="{ 'lk-spin': loading }" />
        </button>
        <button type="button" class="lk-p-btn accent" :title="t('project.download')" @click="emit('download-project')">
          <FolderDown :size="13" />
          {{ t('project.download') }}
        </button>
      </div>
    </div>

    <div class="lk-tree">
      <div v-if="loading && !files.length" class="lk-tree-state">
        <span>{{ t('common.loading') }}</span>
      </div>
      <div v-else-if="!files.length" class="lk-tree-state">
        <span class="lk-tree-empty-icon"><Folder :size="20" /></span>
        <strong>{{ t('project.no_files') }}</strong>
        <p>{{ t('project.no_files_hint') }}</p>
        <button type="button" class="lk-p-btn accent" @click="emit('open-files')">{{ t('menu.files') }}</button>
      </div>
      <template v-else>
        <div v-for="group in groups" :key="group.dir || '__root__'" class="lk-tree-group">
          <button
            v-if="group.dir"
            type="button"
            class="lk-tree-dir"
            @click="toggleDir(group.dir)"
          >
            <component
              :is="collapsedDirs.has(group.dir) ? ChevronRight : ChevronDown"
              :size="12"
              class="lk-tree-dir-arrow"
            />
            <Folder :size="13" class="lk-tree-dir-icon" />
            <span class="lk-tree-dir-name">{{ group.dir }}/</span>
            <em>{{ group.files.length }}</em>
          </button>
          <div
            v-show="!group.dir || !collapsedDirs.has(group.dir)"
            class="lk-tree-files"
          >
            <button
              v-for="file in group.files"
              :key="file.id"
              type="button"
              class="lk-tree-file"
              :class="{ active: String(activeId || '') === String(file.id) }"
              :title="`${file.name} · ${formatSize(file.size)} · v${file.version}`"
              @click="onFileClick(file)"
              @contextmenu.prevent="onFileContext($event, file)"
            >
              <span class="lk-tree-file-icon" :style="{ color: fileColor(file) }">
                <component :is="fileIcon(file)" :size="14" />
              </span>
              <span class="lk-tree-file-name">{{ file.name }}</span>
              <span class="lk-tree-file-meta">{{ extLabel(file.ext) }} · v{{ file.version }}</span>
              <span class="lk-tree-file-eye"><Eye :size="12" /></span>
            </button>
          </div>
        </div>
      </template>
    </div>

    <div
      v-if="contextMenu"
      class="lk-file-context"
      :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }"
      @click.stop
      @contextmenu.prevent
    >
      <div class="lk-file-context-name">{{ contextMenu.file.name }}</div>
      <button type="button" @click="onMenuOpen">{{ t('project.open_file') }}</button>
      <button v-if="isPreviewable(contextMenu.file)" type="button" @click="onMenuPreview">
        {{ t('file.preview') }}
      </button>
      <button type="button" @click="onMenuDownload">{{ t('file.download') }}</button>
    </div>
  </div>
</template>

<style scoped>
.lk-project {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.lk-project-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--lk-border);
}
.lk-project-title {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.lk-project-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  background: rgb(139 92 246 / 12%);
  color: #8b5cf6;
}
.lk-project-name-wrap {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.lk-project-name {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 15px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-project-sub {
  margin-top: 2px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-project-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.lk-p-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  transition: all 0.15s;
}
.lk-p-btn:hover {
  border-color: rgb(139 92 246 / 40%);
  color: #8b5cf6;
}
.lk-p-btn.accent {
  border-color: rgb(139 92 246 / 35%);
  color: #8b5cf6;
}
.lk-p-btn.accent:hover {
  border-color: #8b5cf6;
  background: rgb(139 92 246 / 8%);
}
.lk-tree {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 12px 14px 24px;
}
.lk-tree-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 70px 20px;
  color: var(--lk-text-muted);
  font-size: 13px;
  text-align: center;
}
.lk-tree-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 13px;
  background: rgb(139 92 246 / 10%);
  color: #8b5cf6;
}
.lk-tree-state strong {
  color: var(--lk-text);
  font-size: 14px;
}
.lk-tree-state p {
  margin: 0;
  max-width: 320px;
  font-size: 12px;
  line-height: 1.6;
}
.lk-tree-group {
  margin-bottom: 10px;
}
.lk-tree-group:last-child {
  margin-bottom: 0;
}
.lk-tree-dir {
  display: flex;
  align-items: center;
  gap: 5px;
  width: 100%;
  padding: 6px 8px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 600;
  text-align: left;
}
.lk-tree-dir:hover {
  background: var(--lk-surface-alt);
}
.lk-tree-dir-arrow {
  color: var(--lk-text-muted);
}
.lk-tree-dir-icon {
  color: #8b5cf6;
}
.lk-tree-dir-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-tree-dir em {
  padding: 0 6px;
  border-radius: 999px;
  background: rgb(139 92 246 / 12%);
  color: #8b5cf6;
  font-size: 10px;
  font-style: normal;
  font-weight: 500;
}
.lk-tree-files {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 2px 0 0 18px;
}
.lk-tree-file {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 9px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 12.5px;
  text-align: left;
  transition: background-color 0.14s;
}
.lk-tree-file:hover {
  background: var(--lk-surface-alt);
}
.lk-tree-file.active {
  background: rgb(139 92 246 / 12%);
  color: #8b5cf6;
}
.lk-tree-file-icon {
  display: inline-flex;
  flex: none;
}
.lk-tree-file-name {
  overflow: hidden;
  flex: 1;
  min-width: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-tree-file-meta {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 10.5px;
}
.lk-tree-file-eye {
  display: inline-flex;
  flex: none;
  color: var(--lk-text-muted);
  opacity: 0;
  transition: opacity 0.14s;
}
.lk-tree-file:hover .lk-tree-file-eye,
.lk-tree-file.active .lk-tree-file-eye {
  opacity: 1;
}
.lk-tree-file.active .lk-tree-file-eye {
  color: #8b5cf6;
}
.lk-file-context {
  position: fixed;
  z-index: 200;
  min-width: 168px;
  padding: 6px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface);
  box-shadow: 0 12px 32px rgb(0 0 0 / 24%);
}
.lk-file-context-name {
  overflow: hidden;
  max-width: 220px;
  padding: 5px 8px 7px;
  border-bottom: 1px solid var(--lk-border);
  margin-bottom: 4px;
  color: var(--lk-text-muted);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-file-context button {
  display: block;
  width: 100%;
  padding: 7px 8px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 12px;
  text-align: left;
}
.lk-file-context button:hover {
  background: color-mix(in srgb, var(--lk-accent) 12%, transparent);
  color: var(--lk-accent);
}
</style>

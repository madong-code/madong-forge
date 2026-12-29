<script setup lang="ts">
import type { AiFileItem } from '../../api'
import { AiApi } from '../../api'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElButton, ElDialog, ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'
import {
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Maximize2,
  Menu,
  MessageSquare,
  MessagesSquare,
  Minimize2,
  PanelLeftOpen,
  PanelRight,
  PlugZap,
  Plus,
  Search,
  Sparkles,
  SquarePen,
  X,
} from 'lucide-vue-next'
import { useWorkbench } from '../../composables/use-workbench'
import WorkbenchChat from './workbench-chat.vue'
import WorkbenchConnectors from './workbench-connectors.vue'
import type { DiscoverTab } from './workbench-connectors.vue'
import WorkbenchFileEditor from '../../components/workbench-file-editor.vue'
import WorkbenchFiles from './workbench-files.vue'
import WorkbenchHome from './workbench-home.vue'
import WorkbenchMain from '../../components/workbench-main.vue'
import LoginDialog from '../../components/login-dialog.vue'
import WorkbenchPreview from '../../components/workbench-preview.vue'
import WorkbenchProject from '../../components/workbench-project.vue'
import WorkbenchProjectManager from './workbench-project-manager.vue'
import WorkbenchSidebar from '../../components/workbench-sidebar.vue'
import WorkbenchTasks from './workbench-tasks.vue'
import { resolveAssetUrl } from '../../config'
import { formatDateTime } from '../../utils/format'
import { appearance, saveSidebarMode } from '../../stores/appearance'
import { brand } from '../../stores/brand'
import { logout, session } from '../../stores/session'
import { useI18n } from '../../composables/use-i18n'

defineOptions({ name: 'AiWorkspace' })
const { t } = useI18n()

const router = useRouter()

const loginDialogVisible = ref(false)
const discoverTab = ref<DiscoverTab>('connectors')
const enabledConnectorCount = computed(() => (connectors.value || []).filter((c) => Number(c.status) === 1).length)

function openConnectorsView(tab: 'experts' | 'skills' | 'connectors' = 'connectors') {
  discoverTab.value = tab
  view.value = 'connectors'
  mobileSidebarOpen.value = false
  void reloadConnectors()
}

const {
  activePreviewId,
  activePreviewTab,
  agents,
  attachments,
  boot,
  browserBack,
  browserForward,
  browserReload,
  cancelTask,
  clientOutdated,
  closePreviewTab,
  connectors,
  conversationKeyword,
  conversationsLoading,
  createProject,
  createTask,
  currentConvId,
  currentMode,
  currentProjectId,
  currentSpaceId,
  currentTask,
  currentTaskId,
  decideAction,
  deepThink,
  domain,
  domains,
  downloadFile,
  downloadProjectZip,
  enterProject,
  error,
  fileFilter,
  files,
  filesLoading,
  filesTotal,
  filteredConversations,
  hidePreview,
  init,
  input,
  loadConversations,
  loadFiles,
  loadProjects,
  loadTasks,
  loading,
  messageLoading,
  messages,
  menus,
  mobileSidebarOpen,
  modeKey,
  models,
  moveProject,
  navigateBrowserTab,
  newChat,
  newZcodeTopic,
  onFilePageChange,
  onFileSearch,
  openBrowserInExternal,
  openBrowserTab,
  openBrowserUrlInPanel,
  openClientDownload,
  openConv,
  openPreview,
  openProjectTopic,
  openTask,
  openVersions,
  previewBlobUrl,
  previewData,
  previewError,
  previewFile,
  previewFullscreen,
  previewLoading,
  previewTabs,
  previewVisible,
  projectTopics,
  projects,
  removeAttachment,
  removeConv,
  removeConvs,
  removeFile,
  removeTask,
  removeProject,
  renameConv,
  renameProject,
  reopenPreview,
  reparseFile,
  reloadConnectors,
  retryPreviewTab,
  rollbackVersion,
  selectPreviewTab,
  selectProject,
  selectedAgentId,
  selectedConnectorIds,
  selectedModelId,
  sendMessage,
  sending,
  setDomain,
  setFileFilterKind,
  setMode,
  sidebarMode,
  spaces,
  spacesLoading,
  stopGeneration,
  taskMode,
  taskLoading,
  taskType,
  tasks,
  tasksLoading,
  togglePinConv,
  togglePreviewFullscreen,
  updateBrowserAddress,
  uploadFiles,
  uploading,
  useFileInChat,
  versionPreview,
  versionsCurrent,
  versionsFile,
  versionsItems,
  versionsLoading,
  versionsVisible,
  view,
  webSearch,
  wsStatus,
} = useWorkbench()

const PREVIEW_WIDTH_KEY = 'ai-preview-width'
const previewPanelWidth = ref(480)
const isAuthError = computed(() => {
  const text = String(error.value || '')
  return /登录|auth|sign in|unauthorized|401/i.test(text)
})
let resizingPanel = false

function maxPanelWidth() {
  if (typeof window === 'undefined') return 760
  return Math.min(920, Math.max(360, window.innerWidth - 380))
}

function clampPanelWidth(width: number) {
  const min = 360
  const max = Math.max(min, maxPanelWidth())
  return Math.min(max, Math.max(min, Math.round(width)))
}

function loadPreviewWidth() {
  try {
    const raw = localStorage.getItem(PREVIEW_WIDTH_KEY)
    previewPanelWidth.value = clampPanelWidth(Number(raw) || 480)
  } catch {
    previewPanelWidth.value = 480
  }
}

function resetPreviewWidth() {
  previewPanelWidth.value = clampPanelWidth(480)
  try {
    localStorage.setItem(PREVIEW_WIDTH_KEY, String(previewPanelWidth.value))
  } catch {
    // ignore
  }
}

const previewPanelStyle = computed(() => (
  previewFullscreen.value ? undefined : { width: `${previewPanelWidth.value}px` }
))

const previewTabItems = computed(() => (
  previewTabs.value.map((tab) => ({
    id: tab.id,
    kind: tab.kind,
    name: tab.kind === 'browser'
      ? (tab.title || t('menu.new_tab_name'))
      : (tab.data?.name || tab.file?.name || t('menu.file_preview')),
    loading: tab.loading,
  }))
))

const activePreviewKind = computed<'file' | 'browser'>(() => (
  activePreviewTab.value?.kind === 'browser' ? 'browser' : 'file'
))
const activeBrowserTab = computed(() => (
  activePreviewTab.value?.kind === 'browser' ? activePreviewTab.value : null
))

const previewPanelAllowed = computed(() => view.value === 'chat')
const previewBindings = computed(() => ({
  visible: previewVisible.value,
  fullscreen: previewFullscreen.value,
  loading: previewLoading.value,
  data: previewData.value,
  file: previewFile.value,
  blobUrl: previewBlobUrl.value,
  error: previewError.value,
  tabs: previewTabItems.value,
  activeId: activePreviewId.value,
  activeKind: activePreviewKind.value,
  browserUrl: activeBrowserTab.value?.url || '',
  browserAddress: activeBrowserTab.value?.address || '',
  browserCanBack: !!activeBrowserTab.value && activeBrowserTab.value.historyIndex > 0,
  browserCanForward: !!activeBrowserTab.value && activeBrowserTab.value.historyIndex < activeBrowserTab.value.history.length - 1,
  browserReloadKey: activeBrowserTab.value?.reloadKey || 0,
}))
const previewEvents = {
  close: () => {
    if (view.value === 'zcode') projectPreviewActive.value = false
    hidePreview()
  },
  'toggle-fullscreen': togglePreviewFullscreen,
  download: downloadFile,
  'select-tab': selectPreviewTab,
  'close-tab': closePreviewTab,
  'new-tab': onPreviewTabAdd,
  retry: () => retryPreviewTab(),
  'show-versions': () => openVersions(previewFile.value),
  'update:browser-address': onBrowserAddress,
  'browser-go': onBrowserGo,
  'browser-back': onBrowserBack,
  'browser-forward': onBrowserForward,
  'browser-reload': onBrowserReload,
  'browser-open-external': onBrowserOpenExternal,
}

function onPreviewTabAdd() {
  openBrowserTab()
}

function formatVersionTime(ts?: number): string {
  return formatDateTime(ts)
}

function formatVersionSize(size?: number): string {
  if (!size) return '0 B'
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / 1024 / 1024).toFixed(1)} MB`
}

function onBrowserAddress(value: string) {
  if (activeBrowserTab.value) updateBrowserAddress(activeBrowserTab.value.id, value)
}

function onBrowserGo(value: string) {
  if (activeBrowserTab.value) navigateBrowserTab(activeBrowserTab.value.id, value)
}

function onBrowserBack() {
  if (activeBrowserTab.value) browserBack(activeBrowserTab.value.id)
}

function onBrowserForward() {
  if (activeBrowserTab.value) browserForward(activeBrowserTab.value.id)
}

function onBrowserReload() {
  if (activeBrowserTab.value) browserReload(activeBrowserTab.value.id)
}

function onBrowserOpenExternal() {
  if (activeBrowserTab.value) openBrowserInExternal(activeBrowserTab.value.id)
}

function onResizeMove(event: MouseEvent) {
  if (!resizingPanel || typeof window === 'undefined') return
  previewPanelWidth.value = clampPanelWidth(window.innerWidth - event.clientX)
}

function onResizeEnd() {
  if (!resizingPanel) return
  resizingPanel = false
  if (typeof document !== 'undefined') {
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
  }
  if (typeof window !== 'undefined') {
    window.removeEventListener('mousemove', onResizeMove)
    window.removeEventListener('mouseup', onResizeEnd)
  }
  try {
    localStorage.setItem(PREVIEW_WIDTH_KEY, String(previewPanelWidth.value))
  } catch {
    // ignore
  }
}

function onResizeStart(event: MouseEvent) {
  if (typeof window === 'undefined' || typeof document === 'undefined') return
  if (previewFullscreen.value) return
  resizingPanel = true
  event.preventDefault()
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  window.addEventListener('mousemove', onResizeMove)
  window.addEventListener('mouseup', onResizeEnd)
}

function onWindowResize() {
  previewPanelWidth.value = clampPanelWidth(previewPanelWidth.value)
}

function onWindowKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.shiftKey && event.key.toLowerCase() === 'b') {
    if (!previewPanelAllowed.value) return
    event.preventDefault()
    togglePanel()
    return
  }
  if (event.key !== 'Escape') return
  if (previewFullscreen.value) {
    previewFullscreen.value = false
    return
  }
  if (previewVisible.value) hidePreview()
}

function togglePanel() {
    if (previewVisible.value) {
    hidePreview()
    return
  }
  reopenPreview()
}

const currentConvTitle = computed(() => {
  const conv = filteredConversations.value.find((c) => String(c.id) === String(currentConvId.value))
  return conv?.title || (currentConvId.value ? t('menu.current_conversation') : t('menu.new_conversation'))
})

const disclaimer = computed(() => String(boot.value?.settings?.disclaimer || t('home.disclaimer')))

const currentProject = computed(() =>
  projects.value.find((p) => String(p.id) === String(currentProjectId.value)) || null,
)

const isGuest = computed(() => !session.token)
const displayUserName = computed(() => String(
  session.user?.nickname
  || session.user?.username
  || boot.value?.user?.nickname
  || (isGuest.value ? t('common.guest') : t('setting.default_user')),
))
const displayUserAvatar = computed(() => resolveAssetUrl(String(
  session.user?.avatar || boot.value?.user?.avatar || '',
)))

async function onLogout() {
  try {
    await ElMessageBox.confirm(t('setting.logout_confirm'), t('setting.logout'), {
      type: 'warning',
      confirmButtonText: t('setting.logout'),
      cancelButtonText: t('common.cancel'),
    })
  } catch {
    return
  }
  await logout()
  ElMessage.success(t('setting.logged_out'))
  router.replace('/login')
}

const uploadAccept = computed(() => {
  const raw = String(boot.value?.settings?.upload_ext_allow || '')
  if (!raw) return ''
  return raw
    .split(',')
    .map((ext) => ext.trim())
    .filter(Boolean)
    .map((ext) => `.${ext}`)
    .join(',')
})

function onSelectDomain(key: string, prompt?: string) {
  setDomain(key)
  input.value = prompt || ''
}

function onMenuAction(item: { key: string; action?: string; view?: string; domain?: string }) {
  if (item.view === 'files' || item.view === 'tasks' || item.view === 'projects') {
    view.value = item.view
    if (item.view === 'files') void loadFiles()
    if (item.view === 'tasks') void loadTasks()
    if (item.view === 'projects') void loadProjects()
  } else if (item.action === 'new-chat') {
    newChat(true)
  } else if (item.action === 'select-mode' || item.domain) {
    setMode(item.key)
    if (item.domain) setDomain(item.domain)
  } else {
    setMode(item.key)
  }
}

function onPreviewArtifact(payload: { file_id: string; name: string }) {
  void openPreview({ id: String(payload.file_id), name: payload.name, kind: 'artifact' })
}

function onDownloadArtifact(payload: { file_id: string; name: string }) {
  void downloadFile({ id: String(payload.file_id), name: payload.name })
}

function onPreviewFile(attachment: { id: string; name: string }) {
  void openPreview({ id: String(attachment.id), name: attachment.name, kind: 'upload' })
}

function onUseFile(file: AiFileItem, domainKey: string) {
  useFileInChat(file, domainKey)
  ElMessage.success(t('setting.files_added'))
}

function onCreateTask(goal: string) {
  void createTask(goal)
}

function onFilesUpload(filesList: File[]) {
  void uploadFiles(filesList, view.value !== 'files')
}

function onChatUpload(filesList: File[]) {
  void uploadFiles(filesList, true)
}

function retryInit() {
  if (typeof window !== 'undefined') window.location.reload()
}

const pageScrollEnabled = computed(() => view.value !== 'chat' && view.value !== 'zcode' && view.value !== 'home')

const projectManagerVisible = ref(false)
const projectManagerFullscreen = ref(false)
type ProjectAssistantView = 'badge' | 'dock' | 'float' | 'float-expanded'
// 默认悬浮标 → 点击展开输入框 → 可再展开弹窗或停靠右侧
const projectAssistantView = ref<ProjectAssistantView>('badge')
const assistantDragPos = ref<{ left: number; top: number } | null>(null)
let assistantDragCleanup: (() => void) | null = null
const projectPreviewActive = ref(false)
const editorFileId = ref('')
watch(previewFullscreen, (full) => {
  if (view.value === 'zcode' && full && projectAssistantView.value !== 'badge') {
    projectAssistantView.value = 'badge'
  }
})
const EDITABLE_EXTS = new Set(['html', 'htm', 'css', 'js', 'ts', 'json', 'md', 'txt', 'csv', 'tsv', 'xml', 'yml', 'yaml', 'sql', 'sh', 'py', 'svg'])
const PREVIEWABLE_EXTS = new Set(['html', 'htm', 'pdf', 'png', 'jpg', 'jpeg', 'webp', 'gif', 'bmp', 'svg', 'md', 'csv', 'tsv', 'xlsx', 'xls', 'json', 'mp4', 'webm', 'mov', 'txt'])
const editorName = ref('')
const editorContent = ref('')
const editorSaved = ref('')
const editorEditing = ref(false)
const editorLoading = ref(false)
const editorSaving = ref(false)
const editorError = ref('')
const editableFiles = computed(() =>
  files.value.filter((f) => EDITABLE_EXTS.has(String(f.ext || '').toLowerCase())),
)
const openedFileIds = ref<string[]>([])
const openedFileTabs = computed(() =>
  openedFileIds.value
    .map((id) => files.value.find((f) => String(f.id) === id))
    .filter((f): f is AiFileItem => !!f),
)
watch(files, (list) => {
  const alive = new Set(list.map((f) => String(f.id)))
  const next = openedFileIds.value.filter((id) => alive.has(id))
  if (next.length !== openedFileIds.value.length) openedFileIds.value = next
  if (view.value === 'zcode' && !editorFileId.value && list.length) {
    const first = list.find((f) => EDITABLE_EXTS.has(String(f.ext || '').toLowerCase()))
    if (first) void openInEditor(first)
  }
})
watch(previewVisible, (visible) => {
  if (!visible && view.value === 'zcode') projectPreviewActive.value = false
})
// 切换工作区视图时关闭上一视图的预览，避免项目预览面板残留到项目管理器/文件页
watch(view, (next, prev) => {
  if (next === prev) return
  if (next !== 'zcode') projectPreviewActive.value = false
  if (previewVisible.value) hidePreview()
})
const projectTopicsOpen = ref(false)
const projectTopicKeyword = ref('')
const visibleProjectTopics = computed(() => {
  const kw = projectTopicKeyword.value.trim().toLowerCase()
  return kw
    ? projectTopics.value.filter((c) => String(c.title || '').toLowerCase().includes(kw))
    : projectTopics.value
})
function onEnterProject(id: string) {
  projectTopicsOpen.value = false
  projectAssistantView.value = 'badge'
  assistantDragPos.value = null
  projectPreviewActive.value = false
  hidePreview()
  openedFileIds.value = []
  editorFileId.value = ''
  editorName.value = ''
  editorContent.value = ''
  editorSaved.value = ''
  editorEditing.value = false
  editorError.value = ''
  void enterProject(id)
}
function onFloatSend() {
  projectAssistantView.value = 'float-expanded'
  void sendMessage()
}
function onNewProjectTopic() {
  projectTopicsOpen.value = false
  newZcodeTopic()
}
function onProjectFileOpen(file: AiFileItem) {
  if (EDITABLE_EXTS.has(String(file.ext || '').toLowerCase())) {
    if (view.value === 'zcode') projectPreviewActive.value = false
    void openInEditor(file)
    return
  }
  if (PREVIEWABLE_EXTS.has(String(file.ext || '').toLowerCase())) {
    onProjectPreview(file)
    return
  }
  ElMessage.warning(t('project.unsupported_file'))
}
function onProjectPreview(file: AiFileItem) {
  if (view.value === 'zcode') projectPreviewActive.value = true
  void openPreview(file)
}
function onProjectPreviewArtifact(payload: { file_id: string; name: string }) {
  onPreviewArtifact(payload)
  if (view.value === 'zcode') projectPreviewActive.value = true
}
async function onOpenProjectArtifact(payload: { file_id: string; name: string }) {
  const id = String(payload.file_id)
  const prevView = view.value
  // 归属项目的普通会话点文件产物 → 先进入 zcode（loadFiles 才会按项目过滤）再定位打开文件
  const enterZcode = view.value === 'chat' && !!currentProjectId.value
  if (enterZcode) {
    view.value = 'zcode'
    await nextTick()
  }
  let file = files.value.find((f) => String(f.id) === id)
  if (!file) {
    await loadFiles()
    file = files.value.find((f) => String(f.id) === id)
  }
  if (!file) {
    if (enterZcode) view.value = prevView
    ElMessage.warning(t('project.file_not_found'))
    return
  }
  if (view.value === 'zcode') {
    onProjectFileOpen(file)
  } else {
    void openPreview(file)
  }
}
function onProjectPreviewFile(attachment: { id: string; name: string }) {
  onPreviewFile(attachment)
  if (view.value === 'zcode') projectPreviewActive.value = true
}
async function openInEditor(file: AiFileItem) {
  const id = String(file.id)
  if (!openedFileIds.value.includes(id)) openedFileIds.value.push(id)
  editorFileId.value = id
  editorName.value = String(file.name)
  editorEditing.value = false
  editorError.value = ''
  editorLoading.value = true
  try {
    const res = await AiApi.filePreview(id)
    editorContent.value = String(res?.content || '')
    editorSaved.value = editorContent.value
  } catch (e: any) {
    editorError.value = e?.message || '加载文件内容失败'
  } finally {
    editorLoading.value = false
  }
}
async function closeOpenedFile(id: string) {
  const idx = openedFileIds.value.indexOf(id)
  if (idx < 0) return
  if (editorFileId.value === id && editorContent.value !== editorSaved.value) {
    try {
      await ElMessageBox.confirm(t('file.editor_dirty_close'), t('file.editor_dirty'), { type: 'warning' })
    } catch {
      return
    }
  }
  openedFileIds.value.splice(idx, 1)
  if (editorFileId.value !== id) return
  const nextId = openedFileIds.value[idx] ?? openedFileIds.value[idx - 1] ?? ''
  const nextFile = nextId ? files.value.find((f) => String(f.id) === nextId) : null
  if (nextFile) {
    void openInEditor(nextFile)
    return
  }
  editorFileId.value = ''
  editorName.value = ''
  editorContent.value = ''
  editorSaved.value = ''
  editorEditing.value = false
  editorError.value = ''
}
async function saveEditor() {
  if (!editorFileId.value || editorSaving.value) return
  editorSaving.value = true
  editorError.value = ''
  try {
    const res = await AiApi.fileUpdate(editorFileId.value, editorContent.value)
    editorContent.value = String(res?.content ?? editorContent.value)
    editorSaved.value = editorContent.value
    editorEditing.value = false
    ElMessage.success(t('file.editor_saved'))
    void loadFiles()
    if (activePreviewId.value === editorFileId.value) void retryPreviewTab(activePreviewId.value)
  } catch (e: any) {
    editorError.value = e?.message || '保存文件失败'
  } finally {
    editorSaving.value = false
  }
}
function onEditorRefresh() {
  const current = openedFileTabs.value.find((f) => String(f.id) === editorFileId.value) || editableFiles.value[0]
  if (current) void openInEditor(current)
}
function onEditorPreview() {
  const current = files.value.find((f) => String(f.id) === editorFileId.value)
  if (current) onProjectPreview(current)
}
function onAssistantDragStart(event: MouseEvent) {
  if ((event.target as HTMLElement).closest('button')) return
  const panel = document.querySelector<HTMLElement>('.lk-project-assistant-col.is-floating')
  const host = panel?.parentElement
  if (!panel || !host) return
  const panelRect = panel.getBoundingClientRect()
  const hostRect = host.getBoundingClientRect()
  const startX = event.clientX
  const startY = event.clientY
  const baseLeft = panelRect.left - hostRect.left
  const baseTop = panelRect.top - hostRect.top
  assistantDragPos.value = { left: baseLeft, top: baseTop }
  const onMove = (moveEvent: MouseEvent) => {
    assistantDragPos.value = {
      left: Math.max(0, Math.min(hostRect.width - panelRect.width, baseLeft + moveEvent.clientX - startX)),
      top: Math.max(0, Math.min(hostRect.height - panelRect.height, baseTop + moveEvent.clientY - startY)),
    }
  }
  const onUp = () => {
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    assistantDragCleanup = null
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
  assistantDragCleanup = onUp
}
onBeforeUnmount(() => assistantDragCleanup?.())
function onOpenProjectManager() {
  void loadProjects()
  projectManagerVisible.value = true
}
function onEnterProjectFromDialog(id: string) {
  projectManagerVisible.value = false
  onEnterProject(id)
}
function onOpenProjectTopic(id: string) {
  projectTopicsOpen.value = false
  void openProjectTopic(id)
}

// expanded 不写持久层，appearance.sidebarMode 始终保留展开前的模式：
// 从悬浮模式展开则收起回悬浮，从图标栏展开则收起回图标栏
const sidebarCollapseTarget = computed<'collapsed' | 'hidden'>(() => (
  appearance.sidebarMode === 'hidden' ? 'hidden' : 'collapsed'
))

function setSidebarMode(mode: 'expanded' | 'collapsed' | 'hidden') {
  sidebarMode.value = mode
  // 运行时形态（含临时展开态）单独持久化，刷新后保持展开/收起
  saveSidebarMode(mode)
  // expanded 不写入外观设置的两态基态，避免污染外观选择
  if (mode !== 'expanded') {
    appearance.sidebarMode = mode
  }
}

function openSidebarAndSearch() {
  setSidebarMode('expanded')
  nextTick(() => {
    document.querySelector<HTMLInputElement>('.lk-history-search input')?.focus()
  })
}

function goLogin() {
  loginDialogVisible.value = true
}

function onLoginSuccess() {
  // 游客态切换到会员态后，身份与数据归属发生变化，重建工作台以会员身份重新拉取会话/文件/任务与 WS
  if (typeof window !== 'undefined') window.location.reload()
}

onMounted(() => {
  if (typeof document !== 'undefined') {
    document.body.classList.add('ai-theme')
  }
  loadPreviewWidth()
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', onWindowKeydown)
    window.addEventListener('resize', onWindowResize)
  }
  void init()
})

onBeforeUnmount(() => {
  if (typeof document !== 'undefined') {
    document.body.classList.remove('ai-theme')
  }
  onResizeEnd()
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', onWindowKeydown)
    window.removeEventListener('resize', onWindowResize)
  }
})
</script>

<template>
  <div class="lk-workbench">
    <div v-if="previewPanelAllowed && previewVisible && !previewFullscreen" class="lk-panel-mask" @click="hidePreview" />

    <WorkbenchSidebar
      v-if="sidebarMode !== 'hidden'"
      :mode="sidebarMode"
      :collapse-target="sidebarCollapseTarget"
      :mobile-open="mobileSidebarOpen"
      :user-name="displayUserName"
      :user-avatar="displayUserAvatar"
      :guest="isGuest"
      :view="view"
      :mode-key="modeKey"
      :menus="menus"
      :conversations="filteredConversations"
      :current-conv-id="currentConvId"
      :loading="conversationsLoading"
      :keyword="conversationKeyword"
      :projects="projects"
      :current-project-id="currentProjectId"
      :connector-count="enabledConnectorCount"
      :connectors-tab="discoverTab"
      @set-mode="setSidebarMode"
      @close-mobile="mobileSidebarOpen = false"
      @home="newChat(true)"
      @select-mode="setMode"
      @open-project-manager="onOpenProjectManager"
      @menu-action="onMenuAction"
      @select-conv="openConv"
      @rename-conv="renameConv"
      @remove-conv="removeConv"
      @batch-remove-conv="removeConvs"
      @pin-conv="togglePinConv"
      @update:keyword="conversationKeyword = $event"
      @refresh-conv="loadConversations()"
      @select-project="selectProject"
      @open-project="onEnterProject"
      @rename-project="renameProject"
      @remove-project="removeProject"
      @move-project="moveProject"
      @open-profile="router.push('/profile')"
      @open-appearance="router.push('/appearance')"
      @open-connectors="openConnectorsView"
      @logout="onLogout"
      @login="loginDialogVisible = true"
    />

    <WorkbenchMain
      :view="view"
      :page-scroll="pageScrollEnabled"
      :client-outdated="clientOutdated"
      :show-resize-handle="previewPanelAllowed && previewVisible && !previewFullscreen"
      :show-preview="previewPanelAllowed && previewVisible"
      :preview-fullscreen="previewFullscreen"
      :preview-panel-style="previewPanelStyle"
      :preview-bindings="previewBindings"
      :preview-events="previewEvents"
      @open-client-download="openClientDownload"
      @resize-start="onResizeStart"
      @reset-preview-width="resetPreviewWidth"
    >
      <template #topbar-left>
              <button type="button" class="lk-topbar-btn mobile-only" :title="t('menu.nav_menu')" @click="mobileSidebarOpen = !mobileSidebarOpen">
                <Menu :size="18" />
              </button>
              <div v-if="sidebarMode === 'hidden'" class="lk-float-nav">
                <button type="button" class="lk-float-brand" :title="t('menu.back_home')" @click="newChat(true)">
                  <span class="lk-float-brand-mark">
                    <img v-if="brand.logo" class="lk-brand-logo-img" :src="brand.logo" alt="" />
                    <Sparkles v-else :size="16" />
                  </span>
                  <strong>{{ brand.name }}</strong>
                </button>
                <button type="button" class="lk-float-btn" :title="t('menu.search_sessions')" @click="openSidebarAndSearch">
                  <Search :size="16" />
                </button>
                <button type="button" class="lk-float-btn" :title="t('menu.new_task_or_chat')" @click="newChat(true)">
                  <SquarePen :size="16" />
                </button>
                <button type="button" class="lk-float-btn" :title="t('menu.expand_sidebar')" @click="setSidebarMode('expanded')">
                  <PanelLeftOpen :size="16" />
                </button>
              </div>
              <div v-if="view === 'chat'" class="lk-page-label">
                <span class="lk-space-dot" />
                <span class="lk-page-crumb">{{ t('common.workbench') }}</span>
                <ChevronRight :size="12" class="lk-page-sep" />
                <strong :title="currentConvTitle">{{ currentConvTitle }}</strong>
              </div>
              <div v-else-if="view === 'zcode'" class="lk-page-label">
                <span class="lk-space-dot" />
                <span class="lk-page-crumb">{{ t('menu.project_workspace') }}</span>
                <ChevronRight :size="12" class="lk-page-sep" />
                <strong :title="currentProject?.name || ''">{{ currentProject?.name || t('project.no_project') }}</strong>
              </div>
              <div v-else-if="view === 'projects'" class="lk-page-label">
                <span class="lk-space-dot" />
                <span class="lk-page-crumb">{{ t('menu.project') }}</span>
                <ChevronRight :size="12" class="lk-page-sep" />
                <strong>{{ t('project.manager') }}</strong>
              </div>
      </template>
      <template #topbar-right>
              <div v-if="previewPanelAllowed" class="lk-panel-toggle-wrap">
                <button
                  type="button"
                  class="lk-panel-toggle"
                  :class="{ active: previewVisible }"
                  :aria-label="previewVisible ? t('menu.hide_right_panel') : t('menu.open_right_panel')"
                  :aria-pressed="previewVisible"
                  @click="togglePanel"
                >
                  <PanelRight :size="16" />
                </button>
                <span class="lk-panel-tip" role="tooltip">
                  {{ previewVisible ? t('menu.hide_right_panel') : t('menu.open_right_panel') }}
                  <kbd>Ctrl+Shift+B</kbd>
                </span>
              </div>
      </template>

          <div v-if="loading" class="lk-page-state">
          <span class="lk-loading-spinner" />
          <span>{{ t('common.loading') }}</span>
        </div>

        <div v-else-if="error" class="lk-page-state error">
          <strong>{{ t('setting.loading_failed') }}</strong>
          <p>{{ error }}</p>
          <div class="lk-page-actions">
            <ElButton type="primary" @click="retryInit">{{ t('setting.reload') }}</ElButton>
            <ElButton v-if="isAuthError" @click="goLogin">{{ t('setting.go_login') }}</ElButton>
          </div>
        </div>

        <WorkbenchHome
          v-else-if="view === 'home'"
          :models="models"
          :agents="agents"
          :selected-model-id="selectedModelId"
          :selected-agent-id="selectedAgentId"
          :domain="domain"
          :domains="domains"
          :input="input"
          :attachments="attachments"
          :sending="sending"
          :uploading="uploading"
          :ws-status="wsStatus"
          :task-mode="taskMode"
          :deep-think="deepThink"
          :web-search="webSearch"
          :connectors="connectors"
          :selected-connector-ids="selectedConnectorIds"
          :accept="uploadAccept"
          :projects="projects"
          :current-project-id="currentProjectId"
          :disclaimer="disclaimer"
          @select-domain="onSelectDomain"
          @select-project="selectProject"
          @update:input="input = $event"
          @update:selected-model-id="selectedModelId = $event"
          @update:selected-agent-id="selectedAgentId = $event"
          @update:task-mode="taskMode = $event"
          @update:deep-think="deepThink = $event"
          @update:web-search="webSearch = $event"
          @send="sendMessage"
          @stop="stopGeneration"
          @upload="onFilesUpload"
          @remove-attachment="removeAttachment"
          @update:selected-connector-ids="selectedConnectorIds = $event"
        />

        <WorkbenchChat
          v-else-if="view === 'chat'"
          :messages="messages"
          :loading="messageLoading"
          :input="input"
          :attachments="attachments"
          :models="models"
          :agents="agents"
          :selected-model-id="selectedModelId"
          :selected-agent-id="selectedAgentId"
          :domain="domain"
          :mode="currentMode"
          :sending="sending"
          :uploading="uploading"
          :ws-status="wsStatus"
          :task-mode="taskMode"
          :deep-think="deepThink"
          :web-search="webSearch"
          :project-mode="Boolean(currentProjectId)"
          @update:input="input = $event"
          @update:selected-model-id="selectedModelId = $event"
          @update:selected-agent-id="selectedAgentId = $event"
          @update:domain="setDomain"
          @update:task-mode="taskMode = $event"
          @update:deep-think="deepThink = $event"
          @update:web-search="webSearch = $event"
          @new-chat="newChat(true)"
          @send="sendMessage"
          @stop="stopGeneration"
          @upload="onChatUpload"
          @remove-attachment="removeAttachment"
          @decide="decideAction"
          @preview-artifact="onProjectPreviewArtifact"
          @download-artifact="onDownloadArtifact"
          @open-artifact="onOpenProjectArtifact"
          @preview-file="onProjectPreviewFile"
          @open-url="openBrowserUrlInPanel"
        />

        <WorkbenchConnectors
          v-else-if="view === 'connectors'"
          :tab="discoverTab"
          :agents="agents"
          :domains="domains"
          :connectors="connectors"
          :selected-connector-ids="selectedConnectorIds"
          @update:selected-connector-ids="selectedConnectorIds = $event"
          @select-agent="(id) => { selectedAgentId = id; newChat(true) }"
          @select-domain="(key) => onSelectDomain(key)"
          @change="reloadConnectors"
        />

        <WorkbenchFiles
          v-else-if="view === 'files'"
          :files="files"
          :loading="filesLoading"
          :total="filesTotal"
          :filter="fileFilter"
          :accept="uploadAccept"
          :current-project="currentProject"
          @update:kind="setFileFilterKind"
          @update:keyword="fileFilter.keyword = $event"
          @search="onFileSearch"
          @page-change="onFilePageChange"
          @refresh="loadFiles"
          @upload="onFilesUpload"
          @preview="openPreview"
          @download="downloadFile"
          @remove="removeFile"
          @reparse="reparseFile"
          @use-file="onUseFile"
          @download-project="downloadProjectZip(currentProject || undefined)"
        />

        <WorkbenchTasks
          v-else-if="view === 'tasks'"
          :tasks="tasks"
          :loading="tasksLoading"
          :task-type="taskType"
          :agents="agents"
          :selected-agent-id="selectedAgentId"
          :projects="projects"
          @create="onCreateTask"
          @open-conv="openConv"
          @cancel="cancelTask"
          @remove="removeTask"
          @refresh="loadTasks"
          @update:task-type="taskType = $event"
          @update:selected-agent-id="selectedAgentId = $event"
        />

        <WorkbenchProjectManager
          v-else-if="view === 'projects'"
          :projects="projects"
          :spaces="spaces"
          :loading="spacesLoading"
          @open-project="onEnterProject"
          @create-project="(name, spaceId, category, description) => createProject(name, spaceId, category, description)"
          @rename-project="renameProject"
          @remove-project="removeProject"
          @move-project="moveProject"
        />

        <div v-else-if="view === 'zcode'" class="lk-project-workspace">
          <div
            class="lk-project-body"
            :class="{
              'has-floating-assistant': projectAssistantView !== 'dock',
              'assistant-docked': projectAssistantView === 'dock',
              'content-fullscreen': previewFullscreen,
            }"
          >
          <div class="lk-project-files-col">
            <WorkbenchProject
              :files="files"
              :loading="filesLoading"
              :project="currentProject"
              :active-id="activePreviewId"
              @open="onProjectFileOpen"
              @preview="onProjectPreview"
              @download="downloadFile"
              @download-project="downloadProjectZip(currentProject || undefined)"
              @open-files="view = 'files'"
              @refresh="loadFiles"
            />
          </div>
          <div class="lk-project-preview-col">
            <div v-if="projectPreviewActive" class="lk-project-preview-stage">
              <div class="lk-preview-back-bar">
                <button
                  type="button"
                  class="lk-preview-back-btn"
                  @click="projectPreviewActive = false; hidePreview()"
                >
                  ← {{ t('project.back_to_files') }}
                </button>
                <span>{{ previewData?.name || t('project.file_preview') }}</span>
              </div>
              <WorkbenchPreview v-bind="previewBindings" v-on="previewEvents" />
            </div>
            <WorkbenchFileEditor
              v-else
              :tabs="openedFileTabs"
              :active-id="editorFileId"
              :name="editorName"
              :content="editorContent"
              :saved="editorSaved"
              :editing="editorEditing"
              :loading="editorLoading"
              :saving="editorSaving"
              :error="editorError"
              @select-tab="openInEditor"
              @close-tab="closeOpenedFile"
              @update:editing="editorEditing = $event"
              @update:content="editorContent = $event"
              @save="saveEditor"
              @refresh="onEditorRefresh"
              @download="downloadFile({ id: editorFileId, name: editorName })"
              :expandable="true"
              :expanded="previewFullscreen"
              @toggle-expand="togglePreviewFullscreen"
            />
          </div>
          <div
            v-if="projectAssistantView === 'dock' || projectAssistantView === 'float-expanded'"
            class="lk-project-assistant-col"
            :class="{ 'is-floating': projectAssistantView === 'float-expanded' }"
            :style="assistantDragPos && projectAssistantView === 'float-expanded'
              ? { left: `${assistantDragPos.left}px`, top: `${assistantDragPos.top}px`, right: 'auto', bottom: 'auto' }
              : undefined"
          >
            <div class="lk-assistant-bar" @mousedown="onAssistantDragStart">
              <div class="lk-assistant-title">
                <MessageSquare :size="15" />
                <strong>{{ t('project.assistant_title') }}</strong>
              </div>
              <div class="lk-assistant-bar-actions">
                <button
                  v-if="projectAssistantView === 'float-expanded'"
                  type="button"
                  class="lk-assistant-btn lk-assistant-icon-btn"
                  :title="t('project.assistant_collapse')"
                  @click="projectAssistantView = 'float'"
                >
                  <ChevronDown :size="14" />
                </button>
                <button
                  v-if="projectAssistantView === 'dock'"
                  type="button"
                  class="lk-assistant-btn lk-assistant-icon-btn"
                  :title="t('project.assistant_float')"
                  @click="projectAssistantView = 'float'"
                >
                  <Minimize2 :size="14" />
                </button>
                <button
                  v-else
                  type="button"
                  class="lk-assistant-btn lk-assistant-icon-btn"
                  :title="t('project.assistant_dock')"
                  @click="projectAssistantView = 'dock'"
                >
                  <PanelRight :size="14" />
                </button>
                <button type="button" class="lk-assistant-btn" :title="t('project.new_topic')" @click="onNewProjectTopic">
                  <Plus :size="13" />
                  <span>{{ t('project.new_topic') }}</span>
                </button>
                <button
                  type="button"
                  class="lk-assistant-btn"
                  :class="{ active: projectTopicsOpen }"
                  :title="t('project.topics')"
                  @click="projectTopicsOpen = !projectTopicsOpen"
                >
                  <MessagesSquare :size="13" />
                  <span>{{ t('project.topics') }}</span>
                  <em>{{ projectTopics.length }}</em>
                </button>
              </div>
            </div>
            <div v-if="projectTopicsOpen" class="lk-topic-list">
              <div class="lk-topic-search">
                <Search :size="13" />
                <input v-model="projectTopicKeyword" type="text" :placeholder="t('project.topic_search')" />
              </div>
              <button type="button" class="lk-topic-create" @click="onNewProjectTopic">
                <Plus :size="13" />
                <span>{{ t('project.new_topic') }}</span>
              </button>
              <div class="lk-topic-scroll">
                <div v-if="!visibleProjectTopics.length" class="lk-topic-empty">
                  {{ t('project.no_topics') }}
                </div>
                <button
                  v-for="topic in visibleProjectTopics"
                  :key="topic.id"
                  type="button"
                  class="lk-topic-item"
                  :class="{ active: String(currentConvId) === String(topic.id) }"
                  @click="onOpenProjectTopic(String(topic.id))"
                >
                  <MessageSquare :size="13" />
                  <span class="lk-topic-name">{{ topic.title || t('project.untitled_topic') }}</span>
                  <em>{{ formatDateTime(topic.last_message_at || topic.created_at) }}</em>
                </button>
              </div>
            </div>
            <WorkbenchChat
              v-else
              :messages="messages"
              :loading="messageLoading"
              :input="input"
              :attachments="attachments"
              :models="models"
              :agents="agents"
              :selected-model-id="selectedModelId"
              :selected-agent-id="selectedAgentId"
              :domain="domain"
              :mode="currentMode"
              :sending="sending"
              :uploading="uploading"
              :ws-status="wsStatus"
              :task-mode="taskMode"
              :deep-think="deepThink"
              :web-search="webSearch"
              :project-mode="true"
              @update:input="input = $event"
              @update:selected-model-id="selectedModelId = $event"
              @update:selected-agent-id="selectedAgentId = $event"
              @update:domain="setDomain"
              @update:task-mode="taskMode = $event"
              @update:deep-think="deepThink = $event"
              @update:web-search="webSearch = $event"
              @new-chat="onNewProjectTopic"
              @send="sendMessage"
              @stop="stopGeneration"
              @upload="onChatUpload"
              @remove-attachment="removeAttachment"
              @decide="decideAction"
              @preview-artifact="onProjectPreviewArtifact"
              @download-artifact="onDownloadArtifact"
              @open-artifact="onOpenProjectArtifact"
              @preview-file="onProjectPreviewFile"
              @open-url="openBrowserUrlInPanel"
            />
          </div>
          <div v-else-if="projectAssistantView === 'float'" class="lk-assistant-float-bar">
            <button
              type="button"
              class="lk-assistant-float-action"
              :title="t('project.assistant_collapse')"
              @click="projectAssistantView = 'badge'"
            >
              <ChevronDown :size="15" />
            </button>
            <div class="lk-assistant-float-input">
              <input
                v-model="input"
                type="text"
                :placeholder="t('project.float_placeholder')"
                :disabled="sending"
                @keydown.enter.exact.prevent="onFloatSend"
              />
              <button
                type="button"
                class="lk-assistant-float-send"
                :title="t('chat.send')"
                :disabled="sending || !input.trim()"
                @click="onFloatSend"
              >
                <ArrowUp :size="16" />
              </button>
            </div>
            <button
              type="button"
              class="lk-assistant-float-action"
              :title="t('project.assistant_expand')"
              @click="projectAssistantView = 'float-expanded'"
            >
              <Maximize2 :size="15" />
            </button>
          </div>
          <button
            v-else
            type="button"
            class="lk-assistant-badge"
            :title="t('project.assistant_title')"
            :aria-label="t('project.assistant_title')"
            @click="projectAssistantView = 'float'"
          >
            <svg
              viewBox="0 0 24 24"
              width="20"
              height="20"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M14.6 4.5A8 8 0 1 0 18.6 16.6" />
              <path d="M9.3 19.2 7.2 21.2" />
              <circle cx="17.3" cy="6.7" r="3.1" />
              <path d="M17.3 5.1v1.6l1.2.7" />
            </svg>
          </button>
        </div>
        </div>
    </WorkbenchMain>

    <ElDialog
      v-model="projectManagerVisible"
      width="86%"
      top="6vh"
      :fullscreen="projectManagerFullscreen"
      :show-close="false"
      append-to-body
      class="lk-pm-dialog"
    >
      <template #header>
        <div class="lk-pm-dialog-head">
          <button
            type="button"
            class="lk-pm-dialog-max"
            :title="projectManagerFullscreen ? t('file.exit_fullscreen_hint') : t('file.fullscreen_hint')"
            @click="projectManagerFullscreen = !projectManagerFullscreen"
          >
            <Minimize2 v-if="projectManagerFullscreen" :size="15" />
            <Maximize2 v-else :size="15" />
          </button>
          <button
            type="button"
            class="lk-pm-dialog-max"
            :title="t('common.close')"
            @click="projectManagerVisible = false"
          >
            <X :size="15" />
          </button>
        </div>
      </template>
      <WorkbenchProjectManager
        :projects="projects"
        :spaces="spaces"
        :loading="spacesLoading"
        @open-project="onEnterProjectFromDialog"
        @create-project="(name, spaceId, category, description) => createProject(name, spaceId, category, description)"
        @rename-project="renameProject"
        @remove-project="removeProject"
        @move-project="moveProject"
      />
    </ElDialog>

    <LoginDialog
      v-model:visible="loginDialogVisible"
      @success="onLoginSuccess"
      @continue-guest="loginDialogVisible = false"
    />

    <ElDialog
      v-model="versionsVisible"
      :title="t('file.version_history', { name: versionsFile?.name || '' })"
      width="480px"
      append-to-body
    >
      <div v-if="versionsLoading" class="lk-versions-loading">{{ t('common.loading') }}</div>
      <div v-else-if="!versionsItems.length" class="lk-versions-empty">
        {{ t('file.versions_empty') }}
      </div>
      <div v-else class="lk-versions-list">
        <div class="lk-versions-current">
          {{ t('file.current_version', { version: versionsCurrent }) }}
        </div>
        <div v-for="v in versionsItems" :key="v.id" class="lk-version-item">
          <span class="lk-version-no">v{{ v.version }}</span>
          <span class="lk-version-meta">
            {{ formatVersionTime(v.created_at) }} · {{ v.source === 'rollback' ? t('file.snapshot_rollback') : t('file.snapshot_generate') }} · {{ formatVersionSize(v.size) }}
          </span>
          <span class="lk-version-ops">
            <el-button size="small" text type="primary" @click="versionPreview(v)">{{ t('file.preview') }}</el-button>
            <el-button size="small" text type="warning" @click="rollbackVersion(v)">{{ t('file.rollback') }}</el-button>
          </span>
        </div>
      </div>
    </ElDialog>
  </div>
</template>


<style>
body.ai-theme {
  --el-color-primary: #6366f1;
  --el-color-primary-light-3: #8b8ff5;
  --el-color-primary-light-5: #a5a8f8;
  --el-color-primary-light-7: #c7c9fb;
  --el-color-primary-light-8: #d8dafc;
  --el-color-primary-light-9: #eef0fe;
  --el-color-primary-dark-2: #5558e8;
}
.lk-versions-loading,
.lk-versions-empty {
  padding: 24px 0;
  color: var(--lk-text-muted, #8a93a6);
  font-size: 12.5px;
  text-align: center;
}
.lk-versions-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.lk-versions-current {
  margin-bottom: 4px;
  color: var(--lk-accent, #6366f1);
  font-size: 12px;
  font-weight: 600;
}
.lk-version-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--lk-border, #e8eaf1);
  border-radius: 8px;
  font-size: 12px;
}
.lk-version-no {
  flex: none;
  color: var(--lk-text, #1e2433);
  font-weight: 600;
}
.lk-version-meta {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  color: var(--lk-text-muted, #8a93a6);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-version-ops {
  display: inline-flex;
  flex: none;
  gap: 0;
}
.lk-workbench {
  --lk-bg: #f7f8fa;
  --lk-surface: #ffffff;
  --lk-surface-alt: #f3f4f8;
  --lk-sidebar-bg: #fafafc;
  --lk-border: #e8eaf1;
  --lk-text: #1e2433;
  --lk-text-soft: #4b5568;
  --lk-text-muted: #8a93a6;
  --lk-accent: #6366f1;
  --lk-disabled: #c7cad9;
  display: flex;
  height: 100vh;
  overflow: hidden;
  background: var(--lk-bg);
  color: var(--lk-text);
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC', 'Microsoft YaHei', sans-serif;
  -webkit-font-smoothing: antialiased;
}
.lk-workbench ::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}
.lk-workbench ::-webkit-scrollbar-thumb {
  border-radius: 8px;
  background: rgb(100 116 139 / 22%);
}
.lk-workbench ::-webkit-scrollbar-thumb:hover {
  background: rgb(100 116 139 / 38%);
}
.lk-workbench ::-webkit-scrollbar-track {
  background: transparent;
}
.dark .lk-workbench {
  --lk-bg: #10121a;
  --lk-surface: #171a24;
  --lk-surface-alt: #1e2230;
  --lk-sidebar-bg: #131620;
  --lk-border: #2a2f40;
  --lk-text: #e8eaf2;
  --lk-text-soft: #b7bdcd;
  --lk-text-muted: #7e869b;
  --lk-disabled: #3a4054;
}
.lk-md {
  color: var(--lk-text);
  font-size: 14px;
  line-height: 1.75;
  word-break: break-word;
}
.lk-md > :first-child {
  margin-top: 0;
}
.lk-md > :last-child {
  margin-bottom: 0;
}
.lk-md h1,
.lk-md h2,
.lk-md h3,
.lk-md h4 {
  margin: 16px 0 8px;
  color: var(--lk-text);
  font-weight: 650;
  line-height: 1.4;
}
.lk-md h1 { font-size: 20px; }
.lk-md h2 { font-size: 17px; }
.lk-md h3 { font-size: 15px; }
.lk-md p {
  margin: 8px 0;
}
.lk-md ul,
.lk-md ol {
  margin: 8px 0;
  padding-left: 22px;
}
.lk-md li {
  margin: 3px 0;
}
.lk-md blockquote {
  margin: 10px 0;
  padding: 6px 12px;
  border-left: 3px solid rgb(99 102 241 / 40%);
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
}
.lk-md a {
  color: var(--lk-accent);
  text-decoration: none;
}
.lk-md a:hover {
  text-decoration: underline;
}
.lk-md code {
  padding: 1px 5px;
  border-radius: 5px;
  background: var(--lk-surface-alt);
  color: #c2410c;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 12.5px;
}
.lk-md table {
  display: block;
  max-width: 100%;
  margin: 10px 0;
  overflow-x: auto;
  border-collapse: collapse;
  font-size: 13px;
}
.lk-md th,
.lk-md td {
  padding: 7px 10px;
  border: 1px solid var(--lk-border);
  text-align: left;
}
.lk-md th {
  background: var(--lk-surface-alt);
  font-weight: 600;
}
.lk-md hr {
  margin: 16px 0;
  border: none;
  border-top: 1px solid var(--lk-border);
}
.lk-code-block {
  margin: 10px 0;
  overflow: hidden;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: #0f172a;
}
.lk-code-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 10px;
  background: #1e293b;
  color: #cbd5e1;
  font-size: 11px;
}
.lk-code-dl {
  border: 1px solid rgb(255 255 255 / 20%);
  border-radius: 6px;
  background: transparent;
  color: #cbd5e1;
  cursor: pointer;
  font-size: 11px;
  padding: 2px 8px;
}
.lk-code-dl:hover {
  color: #fff;
}
.lk-code-block pre {
  margin: 0;
  padding: 12px 14px;
  overflow-x: auto;
}
.lk-code-block code {
  padding: 0;
  background: transparent;
  color: #e2e8f0;
  font-size: 12.5px;
}
.lk-spin {
  animation: lk-spin 0.9s linear infinite;
}
@keyframes lk-spin {
  to { transform: rotate(360deg); }
}
@media (prefers-reduced-motion: reduce) {
  .lk-spin {
    animation: none;
  }
}
</style>

<style scoped>
.lk-workbench {
  position: relative;
}
.lk-float-nav {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 5px 3px 8px;
  border: 1px solid var(--lk-border);
  border-radius: 11px;
  background: var(--lk-surface);
  box-shadow: 0 2px 10px rgb(15 23 42 / 6%);
}
.lk-float-brand {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0 6px 0 0;
  border: none;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
}
.lk-float-brand strong {
  font-size: 13px;
  font-weight: 700;
}
.lk-float-brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  color: #fff;
}
.lk-float-brand-mark:has(.lk-brand-logo-img) {
  background: transparent;
}
.lk-float-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
}
.lk-float-btn:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-page-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-page-label strong {
  overflow: hidden;
  color: var(--lk-text);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-space-dot {
  width: 7px;
  height: 7px;
  flex: none;
  border-radius: 50%;
  background: var(--lk-accent);
}
.lk-page-sep {
  flex: none;
  opacity: 0.6;
}
.lk-topbar-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: none;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  transition: background-color 0.15s, color 0.15s;
}
.lk-topbar-btn:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-topbar-btn.active {
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.mobile-only {
  display: none;
}
.lk-panel-toggle-wrap {
  position: relative;
  display: inline-flex;
}
.lk-panel-toggle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex: none;
  border: 1px solid var(--lk-border);
  border-radius: 9px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  transition: border-color 0.15s, background-color 0.15s, color 0.15s, box-shadow 0.15s;
}
.lk-panel-toggle:hover {
  border-color: rgb(99 102 241 / 40%);
  color: var(--lk-accent);
  box-shadow: 0 2px 8px rgb(99 102 241 / 10%);
}
.lk-panel-toggle.active {
  border-color: var(--lk-accent);
  background: rgb(99 102 241 / 8%);
  color: var(--lk-accent);
}
.lk-panel-tip {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  z-index: 60;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 7px;
  background: #1f2430;
  color: #fff;
  font-size: 12px;
  line-height: 1.2;
  white-space: nowrap;
  opacity: 0;
  pointer-events: none;
  transform: translateY(-3px);
  transition: opacity 0.15s, transform 0.15s;
  box-shadow: 0 6px 18px rgb(15 23 42 / 18%);
}
.lk-panel-tip kbd {
  color: rgb(255 255 255 / 60%);
  font-family: inherit;
  font-size: 11px;
}
.lk-panel-toggle-wrap:hover .lk-panel-tip,
.lk-panel-toggle-wrap:has(.lk-panel-toggle:focus-visible) .lk-panel-tip {
  opacity: 1;
  transform: translateY(0);
}
.lk-desktop-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border-radius: 999px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-size: 11px;
}
.lk-ws-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border-radius: 999px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-ws-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #94a3b8;
}
.lk-ws-pill.open {
  color: #059669;
}
.lk-ws-pill.open .lk-ws-dot {
  background: #10b981;
}
.lk-ws-pill.connecting,
.lk-ws-pill.reconnecting {
  color: #b45309;
}
.lk-ws-pill.connecting .lk-ws-dot,
.lk-ws-pill.reconnecting .lk-ws-dot {
  background: #f59e0b;
}
.lk-pm-dialog-head {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  height: 28px;
  font-size: 15px;
  font-weight: 650;
}
.lk-pm-dialog-max {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-pm-dialog-max:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
:global(.lk-pm-dialog) {
  border-radius: 14px;
  overflow: hidden;
}
:global(.lk-pm-dialog.is-fullscreen) {
  border-radius: 0;
}
:global(.lk-pm-dialog .el-dialog__header) {
  margin-right: 0;
  padding: 14px 20px 6px;
}
:global(.lk-pm-dialog .el-dialog__body) {
  height: 74vh;
  padding: 0;
  overflow: hidden;
}
:global(.lk-pm-dialog.is-fullscreen .el-dialog__body) {
  height: calc(100vh - 56px);
}
.lk-project-workspace {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  overflow: hidden;
}
.lk-project-body {
  position: relative;
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  overflow: hidden;
}
.lk-project-files-col {
  display: flex;
  width: clamp(160px, 18vw, 240px);
  min-width: 150px;
  max-width: 300px;
  flex: none;
  flex-direction: column;
  border-right: 1px solid var(--lk-border);
  background: var(--lk-surface);
  overflow: hidden;
}
.lk-project-preview-col {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1 1 0;
  flex-direction: column;
  background: var(--lk-bg);
  overflow: hidden;
}
.lk-project-assistant-col {
  display: flex;
  width: clamp(280px, 30vw, 390px);
  min-width: 270px;
  max-width: 42%;
  flex: none;
  flex-direction: column;
  border-left: 1px solid var(--lk-border);
  background: var(--lk-surface);
  overflow: hidden;
}
/* dock：助手占满右侧内容区，替换代码预览列（左树 + 右全宽助手两栏） */
.lk-project-body.assistant-docked .lk-project-preview-col {
  display: none;
}
.lk-project-body.assistant-docked .lk-project-assistant-col {
  width: auto;
  min-width: 0;
  max-width: none;
  flex: 1 1 0;
}
.lk-project-assistant-col.is-floating {
  position: absolute;
  z-index: 20;
  right: 16px;
  bottom: 16px;
  width: min(460px, calc(100% - 32px));
  height: min(520px, calc(100% - 72px));
  min-width: 0;
  max-width: none;
  border: 1px solid var(--lk-border);
  border-radius: 14px;
  box-shadow: 0 18px 48px rgb(0 0 0 / 28%);
}
.lk-assistant-float-bar {
  position: absolute;
  z-index: 20;
  right: 16px;
  bottom: 16px;
  display: flex;
  width: min(460px, calc(100% - 32px));
  align-items: center;
  gap: 6px;
  padding: 8px 10px;
  border: 1px solid var(--lk-border);
  border-radius: 16px;
  background: var(--lk-surface);
  box-shadow: 0 14px 36px rgb(0 0 0 / 26%);
}
.lk-assistant-badge {
  position: absolute;
  z-index: 20;
  top: 50%;
  right: 16px;
  display: inline-flex;
  width: 40px;
  height: 40px;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 1px solid var(--lk-border);
  border-radius: 50%;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  box-shadow: 0 8px 24px rgb(0 0 0 / 28%);
  cursor: pointer;
  transform: translateY(-50%);
  transition: transform 0.15s, box-shadow 0.15s, border-color 0.15s;
}
.lk-assistant-badge:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
  transform: translateY(-50%) scale(1.06);
  box-shadow: 0 12px 28px rgb(0 0 0 / 36%);
}
.lk-assistant-float-action {
  display: inline-flex;
  width: 30px;
  height: 30px;
  flex: none;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-assistant-float-action:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-assistant-float-grip {
  transform: rotate(180deg);
}
.lk-assistant-float-input {
  display: flex;
  min-width: 0;
  height: 36px;
  flex: 1;
  align-items: center;
  padding: 0 4px 0 12px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  background: var(--lk-surface-alt);
}
.lk-assistant-float-input input {
  min-width: 0;
  flex: 1;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-size: 12.5px;
}
.lk-assistant-float-input input::placeholder {
  color: var(--lk-text-muted);
}
.lk-assistant-float-send {
  display: inline-flex;
  width: 28px;
  height: 28px;
  flex: none;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 8px;
  background: var(--lk-accent);
  color: #fff;
  cursor: pointer;
}
.lk-assistant-float-send:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.lk-project-assistant-col.is-floating .lk-assistant-bar {
  cursor: move;
}
.lk-project-preview-stage {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  background: var(--lk-bg);
  overflow: hidden;
}
.lk-preview-back-bar {
  display: flex;
  min-height: 36px;
  flex: none;
  align-items: center;
  gap: 10px;
  padding: 0 12px;
  border-bottom: 1px solid var(--lk-border);
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 11.5px;
}
.lk-preview-back-bar span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-preview-back-btn {
  flex: none;
  padding: 4px 8px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 11.5px;
}
.lk-preview-back-btn:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-project-body.content-fullscreen .lk-project-files-col {
  display: none;
}
.lk-project-files-col :deep(.lk-tree-file-meta),
.lk-project-files-col :deep(.lk-tree-file-eye) {
  display: none;
}
.lk-project-assistant-col :deep(.lk-artifact-card) {
  flex-wrap: wrap;
  gap: 6px 8px;
}
.lk-project-assistant-col :deep(.lk-artifact-info) {
  flex: 1 1 100px;
  min-width: 0;
}
.lk-project-assistant-col :deep(.lk-artifact-name) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-project-assistant-col :deep(.lk-artifact-ops) {
  flex: 1 0 100%;
  justify-content: flex-end;
}
.lk-assistant-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--lk-border);
  flex: none;
}
.lk-assistant-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--lk-text);
  font-size: 12px;
  white-space: nowrap;
}
.lk-assistant-title svg {
  color: var(--lk-accent);
}
.lk-assistant-bar-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
.lk-assistant-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 6px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 10.5px;
  white-space: nowrap;
}
.lk-assistant-btn:hover,
.lk-assistant-btn.active {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-assistant-icon-btn {
  width: 28px;
  justify-content: center;
  padding: 0;
}
.lk-assistant-btn em {
  font-size: 10px;
  font-style: normal;
  opacity: 0.75;
}
.lk-topic-list {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  padding: 12px;
  gap: 8px;
}
.lk-topic-search {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
}
.lk-topic-search input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-size: 12px;
}
.lk-topic-create {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 32px;
  border: 1px dashed var(--lk-border);
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-topic-create:hover {
  border-color: var(--lk-accent);
  color: var(--lk-accent);
}
.lk-topic-scroll {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  overflow-y: auto;
}
.lk-topic-empty {
  padding: 24px 8px;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
.lk-topic-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 9px 10px;
  border: 1px solid transparent;
  border-radius: 9px;
  background: transparent;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 12px;
  text-align: left;
}
.lk-topic-item:hover {
  background: var(--lk-surface-alt);
}
.lk-topic-item.active {
  border-color: color-mix(in srgb, var(--lk-accent) 35%, transparent);
  background: color-mix(in srgb, var(--lk-accent) 8%, transparent);
  color: var(--lk-accent);
}
.lk-topic-name {
  overflow: hidden;
  flex: 1;
  min-width: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-topic-item em {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 10px;
  font-style: normal;
}
.lk-page-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  height: 100%;
  color: var(--lk-text-muted);
  font-size: 13px;
}
.lk-page-state.error strong {
  color: var(--lk-text);
  font-size: 15px;
}
.lk-page-state.error p {
  margin: 0;
  max-width: 420px;
  text-align: center;
  line-height: 1.6;
}
.lk-page-actions {
  display: flex;
  gap: 8px;
}
.lk-loading-spinner {
  width: 26px;
  height: 26px;
  border: 3px solid var(--lk-border);
  border-top-color: var(--lk-accent);
  border-radius: 50%;
  animation: lk-spin 0.8s linear infinite;
}
.lk-panel-mask {
  display: none;
}
@media (max-width: 1180px) {
  .lk-panel-mask {
    position: fixed;
    inset: 0;
    z-index: 80;
    display: block;
    background: rgb(15 23 42 / 28%);
    animation: lk-fade-in 0.18s ease-out;
  }
}
@keyframes lk-fade-in {
  from { opacity: 0; }
  to { opacity: 1; }
}
@media (max-width: 960px) {
  .mobile-only {
    display: inline-flex;
  }
  .lk-ws-pill {
    display: none;
  }
  .lk-project-files-col {
    width: 150px;
    min-width: 140px;
  }
  .lk-project-assistant-col {
    width: 280px;
    min-width: 250px;
    max-width: 42%;
  }
  .lk-project-assistant-col.is-floating {
    right: 10px;
    bottom: 10px;
    width: min(420px, calc(100% - 20px));
    height: min(460px, calc(100% - 60px));
  }
  .lk-assistant-float-bar {
    right: 10px;
    bottom: 10px;
    width: calc(100% - 20px);
  }
  .lk-assistant-badge {
    right: 10px;
  }
}
@media (max-width: 768px) {
  .lk-project-assistant-col.is-floating {
    right: 8px;
    bottom: 8px;
    width: calc(100% - 16px);
    height: min(460px, calc(100% - 56px));
  }
  .lk-assistant-float-bar {
    right: 8px;
    bottom: 8px;
    width: calc(100% - 16px);
  }
  .lk-assistant-badge {
    right: 8px;
  }
}
</style>

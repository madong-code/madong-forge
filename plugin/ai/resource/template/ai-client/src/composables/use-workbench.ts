/* eslint-disable @typescript-eslint/no-explicit-any */
import type {
  AiAgent,
  AiArtifact,
  AiArtifactVersion,
  AiBootstrap,
  AiConversation,
  AiMcpConnector,
  AiDomain,
  AiFileItem,
  AiFilePreview,
  AiMessage,
  AiModel,
  AiProject,
  AiSpace,
  AiTaskDetail,
  AiTaskItem,
  AiToolCall,
} from '../api'
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useRoute } from 'vue-router'
import { AiApi } from '../api'
import { WORKBENCH_MODES, fallbackMenus, fallbackTemplates, localizedMode } from '../data/workbench'
import type { WorkbenchMenuItem, WorkbenchTemplateItem } from '../data/workbench'
import {
  compareVersion,
  desktopNotify,
  getDesktop,
  openExternalUrl,
  resolveDownloadUrl,
} from '../utils/desktop'
import { extensionOf, formatTime } from '../utils/format'
import { resolveWsBase as resolveClientWsBase } from '../config'
import { loadSidebarMode } from '../stores/appearance'
import type { SidebarMode } from '../stores/appearance'
import { brandTitle } from '../stores/brand'

export type WorkbenchView = 'chat' | 'connectors' | 'files' | 'home' | 'projects' | 'tasks' | 'zcode'
export type WsStatus = 'closed' | 'connecting' | 'open' | 'reconnecting'

export type PreviewTabKind = 'file' | 'browser'

export interface PreviewTab {
  id: string
  kind: PreviewTabKind
  title: string
  file: AiFileItem | null
  data: AiFilePreview | null
  loading: boolean
  error: string
  blobUrl: string
  url: string
  address: string
  history: string[]
  historyIndex: number
  reloadKey: number
}

interface PendingAttachment extends AiFileItem {
  localError?: string
  uploading?: boolean
}

export function useWorkbench() {
  const route = useRoute()

  const boot = ref<AiBootstrap | null>(null)
  const loading = ref(true)
  const error = ref('')
  const view = ref<WorkbenchView>('home')
  const modeKey = ref('general')
  const domain = ref('general')
  const sidebarMode = ref<SidebarMode>(loadSidebarMode())
  const mobileSidebarOpen = ref(false)
  const desktop = ref(getDesktop())
  const clientMinVersion = ref('')

  const agents = ref<AiAgent[]>([])
  const models = ref<AiModel[]>([])
  const toolList = ref<Array<Record<string, any>>>([])
  const domains = ref<AiDomain[]>([])
  const connectors = ref<AiMcpConnector[]>([])
  const selectedConnectorIds = ref<string[]>([])

  const conversations = ref<AiConversation[]>([])
  const conversationsLoading = ref(false)
  const conversationKeyword = ref('')
  const currentConvId = ref('')
  const messages = ref<AiMessage[]>([])
  const messageLoading = ref(false)
  const sending = ref(false)

  // 空间 / 项目（层级：空间 > 项目 > 会话/产物；project_id=0 表示未归属）
  const spaces = ref<AiSpace[]>([])
  const projects = ref<AiProject[]>([])
  const spacesLoading = ref(false)
  const currentSpaceId = ref('')
  const currentProjectId = ref('')

  const input = ref('')
  const attachments = ref<PendingAttachment[]>([])
  const uploading = ref(false)
  const selectedAgentId = ref('')
  const selectedModelId = ref('')
  const deepThink = ref(false)
  const webSearch = ref(false)
  const taskMode = ref(false)
  const taskType = ref('general')

  const files = ref<AiFileItem[]>([])
  const filesTotal = ref(0)
  const filesLoading = ref(false)
  const fileFilter = reactive({
    kind: '',
    keyword: '',
    page: 1,
    limit: 20,
  })

  const tasks = ref<AiTaskItem[]>([])
  const tasksLoading = ref(false)
  const currentTaskId = ref('')
  const currentTask = ref<AiTaskDetail | null>(null)
  const taskLoading = ref(false)

  const previewVisible = ref(false)
  const previewFullscreen = ref(false)
  const previewTabs = ref<PreviewTab[]>([])
  const activePreviewId = ref('')
  const activePreviewTab = computed<PreviewTab | null>(() => {
    const list = previewTabs.value
    if (!list.length) return null
    return list.find((tab) => tab.id === activePreviewId.value) || list[list.length - 1] || null
  })
  const previewLoading = computed(() => activePreviewTab.value?.loading ?? false)
  const previewData = computed(() => (
    activePreviewTab.value?.kind === 'file' ? activePreviewTab.value.data : null
  ))
  const previewFile = computed(() => (
    activePreviewTab.value?.kind === 'file' ? activePreviewTab.value.file : null
  ))
  const previewBlobUrl = computed(() => (
    activePreviewTab.value?.kind === 'file' ? activePreviewTab.value.blobUrl : ''
  ))
  const previewError = computed(() => (
    activePreviewTab.value?.kind === 'file' ? activePreviewTab.value.error : ''
  ))

  const wsStatus = ref<WsStatus>('closed')
  let ws: WebSocket | null = null
  let pingTimer: ReturnType<typeof setInterval> | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let retryCount = 0
  let manualClose = false
  const activeStreams = new Map<string, number>()
  let taskPollTimer: ReturnType<typeof setInterval> | null = null
  let desktopNavUnsub: null | (() => void) = null
  let initialized = false
  const disposed = ref(false)

  const menus = computed<WorkbenchMenuItem[]>(() => {
    const raw = (boot.value as any)?.menus
    if (!Array.isArray(raw) || !raw.length) return fallbackMenus()
    return raw
      // 项目管理器入口统一放在空间区/工作区，不再占用左侧主菜单
      .filter((m: any) => m && m.enabled !== 0 && m.enabled !== false && typeof m.key === 'string' && m.view !== 'projects')
      .map((m: any) => ({
        key: String(m.key),
        label: String(m.label || m.key),
        label_i18n: m.label_i18n && typeof m.label_i18n === 'object' ? m.label_i18n : undefined,
        icon: String(m.icon || 'Sparkles'),
        domain: m.domain ? String(m.domain) : undefined,
        view: m.view ? String(m.view) : undefined,
        action: m.action ? String(m.action) : undefined,
        priority: Number(m.priority ?? 100),
        enabled: true,
        group: m.group ? String(m.group) : undefined,
      }))
      .sort((a: WorkbenchMenuItem, b: WorkbenchMenuItem) => a.priority - b.priority)
  })
  const templates = computed<WorkbenchTemplateItem[]>(() => {
    const raw = (boot.value as any)?.templates
    if (!Array.isArray(raw) || !raw.length) return fallbackTemplates()
    return raw
      .filter((t: any) => t && t.enabled !== 0 && t.enabled !== false && typeof t.key === 'string')
      .map((t: any) => ({
        key: String(t.key),
        label: String(t.label || t.key),
        label_i18n: t.label_i18n && typeof t.label_i18n === 'object' ? t.label_i18n : undefined,
        prompt: String(t.prompt || ''),
        prompt_i18n: t.prompt_i18n && typeof t.prompt_i18n === 'object' ? t.prompt_i18n : undefined,
        desc: t.desc ? String(t.desc) : undefined,
        desc_i18n: t.desc_i18n && typeof t.desc_i18n === 'object' ? t.desc_i18n : undefined,
        domain: String(t.domain || 'general'),
        icon: t.icon ? String(t.icon) : undefined,
        color: t.color ? String(t.color) : undefined,
        group: t.group ? String(t.group) : undefined,
        priority: Number(t.priority ?? 100),
        enabled: true,
      }))
      .sort((a: WorkbenchTemplateItem, b: WorkbenchTemplateItem) => a.priority - b.priority)
  })
  const currentMode = computed(() => localizedMode(WORKBENCH_MODES.find((m) => m.key === modeKey.value) || WORKBENCH_MODES[0]!))
  const currentAgent = computed(() => agents.value.find((a) => String(a.id) === String(selectedAgentId.value)) || null)
  const currentModel = computed(() => models.value.find((m) => String(m.id) === String(selectedModelId.value)) || null)
  const filteredConversations = computed(() => {
    const kw = conversationKeyword.value.trim().toLowerCase()
    let list = conversationKeyword.value.trim()
      ? conversations.value.filter((c) => String(c.title || '').toLowerCase().includes(kw))
      : conversations.value
    // 选中项目时按项目过滤（"全部"回退 = currentProjectId 为空）
    if (currentProjectId.value) {
      list = list.filter((c) => String(c.project_id || '') === String(currentProjectId.value))
    }
    return [...list].sort((a, b) => {
      const pinDiff = Number(b.pinned || 0) - Number(a.pinned || 0)
      if (pinDiff !== 0) return pinDiff
      return Number(b.last_message_at || b.created_at || 0) - Number(a.last_message_at || a.created_at || 0)
    })
  })
  /** 项目工作区的「话题」：归属当前项目的会话，按最近活动倒序 */
  const projectTopics = computed<AiConversation[]>(() => {
    if (!currentProjectId.value) return []
    return conversations.value
      .filter((c) => String(c.project_id || '') === String(currentProjectId.value))
      .sort((a, b) => Number(b.last_message_at || b.created_at || 0) - Number(a.last_message_at || a.created_at || 0))
  })
  const hasMessages = computed(() => messages.value.length > 0)
  const uploadingAttachments = computed(() => attachments.value.some((a) => a.uploading))
  const downloadableClientUrl = computed(() =>
    resolveDownloadUrl(boot.value?.client?.downloads, desktop.value?.platform),
  )
  const clientOutdated = computed(() => {
    const v = String(desktop.value?.version || '')
    const min = String(clientMinVersion.value || boot.value?.client?.min_version || '')
    if (!v || !min) return false
    return compareVersion(v, min) < 0
  })
  const sessionArtifacts = computed<AiArtifact[]>(() => {
    const list: AiArtifact[] = []
    for (const m of messages.value) {
      if (Array.isArray(m.artifacts)) list.push(...m.artifacts)
    }
    return list
  })

  function modeOf(key: string) {
    return WORKBENCH_MODES.find((m) => m.key === key) || WORKBENCH_MODES[0]!
  }

  function setMode(key: string) {
    if (view.value === 'zcode') {
      // zcode 模式锁定 domain=project，不允许模式切换稀释项目上下文
      mobileSidebarOpen.value = false
      return
    }
    const mode = modeOf(key)
    modeKey.value = mode.key
    domain.value = mode.domain
    if (!hasMessages.value) {
      view.value = 'home'
    }
    mobileSidebarOpen.value = false
  }

  function setDomain(value: string) {
    if (view.value === 'zcode') {
      domain.value = 'project'
      modeKey.value = 'project'
      return
    }
    domain.value = value || 'general'
    const found = WORKBENCH_MODES.find((m) => m.domain === domain.value)
    if (found) modeKey.value = found.key
  }

  function setSelectedAgent(id: string) {
    selectedAgentId.value = String(id || '')
  }

  function setSelectedModel(id: string) {
    selectedModelId.value = String(id || '')
  }

  function goHome() {
    newChat(true)
    view.value = 'home'
  }

  function newChat(resetMode = true) {
    currentConvId.value = ''
    messages.value = []
    attachments.value = []
    input.value = ''
    sending.value = false
    error.value = ''
    closePreview()
    if (resetMode) {
      modeKey.value = 'general'
      domain.value = 'general'
      taskMode.value = false
    }
    view.value = 'home'
    mobileSidebarOpen.value = false
  }

  function applyTemplate(prompt: string, domainKey?: string) {
    if (domainKey) {
      domain.value = domainKey
      const found = WORKBENCH_MODES.find((m) => m.domain === domainKey)
      if (found) modeKey.value = found.key
    }
    input.value = prompt
    view.value = 'home'
    closePreview()
    if (currentConvId.value) {
      currentConvId.value = ''
      messages.value = []
    }
    mobileSidebarOpen.value = false
  }

  function normalizeMessage(raw: any): AiMessage {
    return {
      id: String(raw.id),
      conversation_id: raw.conversation_id ? String(raw.conversation_id) : undefined,
      role: raw.role || 'assistant',
      content: String(raw.content ?? ''),
      reasoning_content: String(raw.reasoning_content ?? ''),
      status: String(raw.status || 'completed'),
      tool_calls: Array.isArray(raw.tool_calls) ? raw.tool_calls : [],
      citations: Array.isArray(raw.citations) ? raw.citations : [],
      attachments: Array.isArray(raw.attachments) ? raw.attachments : [],
      artifacts: [],
      created_at: raw.created_at,
      reasoningOpen: false,
      streaming: raw.status === 'streaming',
    }
  }

  async function loadConversations() {
    conversationsLoading.value = true
    try {
      const res: any = await AiApi.conversations({ page: 1, limit: 100 })
      conversations.value = res?.items || []
    } catch {
      // 会话列表失败不阻塞工作台
    } finally {
      conversationsLoading.value = false
    }
  }

  // ---------------- 空间 / 项目 ----------------
  async function loadSpaces() {
    spacesLoading.value = true
    try {
      const res: any = await AiApi.spaceList()
      spaces.value = res?.items || []
    } catch {
      // 空间加载失败不阻塞（侧栏显示空态）
    } finally {
      spacesLoading.value = false
    }
  }

  async function loadProjects() {
    try {
      const res: any = await AiApi.projectList({})
      projects.value = res?.items || []
    } catch {
      // ignore
    }
  }

  function selectSpace(id: string) {
    currentSpaceId.value = String(id || '')
    // 切换空间后重置项目选择，避免跨空间过滤悬空
    if (currentProjectId.value) {
      const project = projects.value.find((p) => String(p.id) === String(currentProjectId.value))
      if (!project || String(project.space_id || '') !== String(currentSpaceId.value)) {
        currentProjectId.value = ''
      }
    }
  }

  function selectProject(id: string) {
    currentProjectId.value = String(id || '')
    const project = projects.value.find((p) => String(p.id) === String(currentProjectId.value))
    if (project) currentSpaceId.value = String(project.space_id || '')
  }

  /** 打开项目下的某个话题（会话），保持 zcode 三栏形态 */
  async function openProjectTopic(id: string) {
    if (!id) return
    if (String(currentConvId.value) !== String(id)) closePreview()
    currentConvId.value = String(id)
    view.value = 'zcode'
    domain.value = 'project'
    modeKey.value = 'project'
    messageLoading.value = true
    try {
      const res: any = await AiApi.messages({ conversation_id: id, limit: 200 })
      messages.value = (res?.items || []).map(normalizeMessage)
      await loadConversationArtifacts(String(id))
    } catch (e: any) {
      ElMessage.error(e?.message || '加载话题消息失败')
    } finally {
      messageLoading.value = false
    }
    await loadFiles()
    const preferred =
      files.value.find((f) => String(f.name).toLowerCase() === 'index.html') || files.value[0]
    if (preferred) void openPreview(preferred)
  }

  /** zcode 助手内开启新话题：保持三栏形态，不清空项目与文件树 */
  function newZcodeTopic() {
    currentConvId.value = ''
    messages.value = []
    attachments.value = []
    input.value = ''
    sending.value = false
    error.value = ''
    view.value = 'zcode'
    domain.value = 'project'
    modeKey.value = 'project'
    const preferred =
      files.value.find((f) => String(f.name).toLowerCase() === 'index.html') || files.value[0]
    if (preferred) void openPreview(preferred)
  }

  /** 右键项目打开整个项目：进入左目录树 + 右内容预览/编辑的项目工作区 */
  async function enterProject(id: string) {
    selectProject(id)
    view.value = 'zcode'
    mobileSidebarOpen.value = false
    fileFilter.page = 1
    fileFilter.limit = 100
    await loadConversations()
    await loadFiles()
  }

  function openProjectManager() {
    view.value = 'projects'
    mobileSidebarOpen.value = false
    void loadProjects()
  }

  async function createSpace(name: string, description = '') {
    const trimmed = String(name || '').trim()
    if (!trimmed) return
    try {
      await AiApi.spaceCreate({ name: trimmed, description })
      await loadSpaces()
      ElMessage.success('空间已创建')
    } catch (e: any) {
      ElMessage.error(e?.message || '创建空间失败')
    }
  }

  async function renameSpace(space: AiSpace) {
    try {
      const { value } = await ElMessageBox.prompt('请输入新的空间名称', '重命名空间', {
        inputValue: space.name || '',
        confirmButtonText: '保存',
        cancelButtonText: '取消',
        inputValidator: (v: string) => (String(v || '').trim() ? true : '名称不能为空'),
      })
      await AiApi.spaceUpdate({ id: String(space.id), name: String(value).trim() })
      await loadSpaces()
      ElMessage.success('已重命名')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  async function removeSpace(space: AiSpace) {
    if (Number(space.is_default || 0) === 1) {
      ElMessage.warning('默认空间不可删除')
      return
    }
    try {
      await ElMessageBox.confirm(
        `确认删除空间「${space.name}」吗？其下项目及其文件将一并删除，会话仅解除归属、保留历史。`,
        '删除空间',
        { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
      )
      await AiApi.spaceDelete(String(space.id))
      if (String(currentSpaceId.value) === String(space.id)) {
        currentSpaceId.value = ''
        currentProjectId.value = ''
      }
      await Promise.all([loadSpaces(), loadProjects(), loadConversations()])
      ElMessage.success('已删除空间')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  async function createProject(name: string, spaceId = '', category = 'project', description = '') {
    const trimmed = String(name || '').trim()
    if (!trimmed) return
    try {
      await AiApi.projectCreate({
        name: trimmed,
        space_id: spaceId || currentSpaceId.value || '0',
        category: category || 'project',
        description: description || '',
      })
      await Promise.all([loadProjects(), loadSpaces()])
      ElMessage.success('项目已创建')
    } catch (e: any) {
      ElMessage.error(e?.message || '创建项目失败')
    }
  }

  async function renameProject(project: AiProject) {
    try {
      const { value } = await ElMessageBox.prompt('请输入新的项目名称', '重命名项目', {
        inputValue: project.name || '',
        confirmButtonText: '保存',
        cancelButtonText: '取消',
        inputValidator: (v: string) => (String(v || '').trim() ? true : '名称不能为空'),
      })
      await AiApi.projectUpdate({ id: String(project.id), name: String(value).trim() })
      await loadProjects()
      ElMessage.success('已重命名')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  async function removeProject(project: AiProject) {
    try {
      await ElMessageBox.confirm(
        `确认删除项目「${project.name}」吗？项目内文件将一并删除，会话仅解除归属、保留历史。`,
        '删除项目',
        { type: 'warning', confirmButtonText: '删除', cancelButtonText: '取消' },
      )
      await AiApi.projectDelete(String(project.id))
      if (String(currentProjectId.value) === String(project.id)) currentProjectId.value = ''
      await Promise.all([loadProjects(), loadSpaces(), loadConversations()])
      ElMessage.success('已删除项目')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  async function moveProject(project: AiProject, spaceId: string) {
    try {
      await AiApi.projectMove({ id: String(project.id), space_id: String(spaceId || '0') })
      await loadProjects()
      await loadSpaces()
      ElMessage.success('项目已移动')
    } catch (e: any) {
      ElMessage.error(e?.message || '移动项目失败')
    }
  }

  async function loadConversationArtifacts(convId: string) {
    if (!convId) return
    try {
      const res: any = await AiApi.files({ conversation_id: convId, kind: 'artifact', page: 1, limit: 100 })
      const items: AiFileItem[] = res?.items || []
      if (!items.length) return
      const artifacts: AiArtifact[] = items.map((f) => ({
        file_id: String(f.id),
        name: f.name,
        artifact_type: f.artifact_type,
        ext: f.ext,
        size: f.size,
      }))
      const target = [...messages.value].reverse().find((m) => m.role === 'assistant')
      if (target) {
        target.artifacts = artifacts
      }
    } catch {
      // ignore
    }
  }

  async function openConv(id: string) {
    if (!id) return
    if (String(currentConvId.value) !== String(id)) closePreview()
    currentConvId.value = String(id)
    view.value = 'chat'
    messageLoading.value = true
    mobileSidebarOpen.value = false
    try {
      const res: any = await AiApi.messages({ conversation_id: id, limit: 200 })
      messages.value = (res?.items || []).map(normalizeMessage)
      await loadConversationArtifacts(String(id))
      const conv = conversations.value.find((c) => String(c.id) === String(id))
      if (conv) {
        // 保持会话标题同步
        conv.title = res?.conversation?.title || conv.title
        // 同步会话归属的项目，使项目产物卡片与工具上下文一致
        selectProject(conv.project_id ? String(conv.project_id) : '')
      }
    } catch (e: any) {
      ElMessage.error(e?.message || '加载消息失败')
    } finally {
      messageLoading.value = false
    }
  }

  async function renameConv(conv: AiConversation) {
    try {
      const { value } = await ElMessageBox.prompt('请输入新的会话标题', '重命名会话', {
        inputValue: conv.title || '',
        confirmButtonText: '保存',
        cancelButtonText: '取消',
        inputValidator: (v: string) => (String(v || '').trim() ? true : '标题不能为空'),
      })
      await AiApi.renameConversation({ conversation_id: String(conv.id), title: String(value).trim() })
      conv.title = String(value).trim()
      ElMessage.success('已重命名')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) {
        ElMessage.error(e.message)
      }
    }
  }

  async function togglePinConv(conv: AiConversation) {
    try {
      await AiApi.pinConversation({ conversation_id: String(conv.id) })
      await loadConversations()
    } catch (e: any) {
      ElMessage.error(e?.message || '操作失败')
    }
  }

  async function removeConv(conv: AiConversation) {
    try {
      await ElMessageBox.confirm(`确认删除会话「${conv.title || '新对话'}」吗？删除后聊天记录不可恢复。`, '删除会话', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
      await AiApi.removeConversation(String(conv.id))
      if (String(currentConvId.value) === String(conv.id)) {
        newChat(false)
      }
      await loadConversations()
      ElMessage.success('已删除会话')
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) {
        ElMessage.error(e.message)
      }
    }
  }

  async function removeConvs(ids: string[]) {
    const targets = [...new Set(ids.map(String))].filter(Boolean)
    if (!targets.length) return
    try {
      await ElMessageBox.confirm(`确认删除选中的 ${targets.length} 条会话吗？删除后聊天记录不可恢复。`, '批量删除会话', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
      const results = await Promise.allSettled(targets.map((id) => AiApi.removeConversation(id)))
      const deleted = results.filter((r) => r.status === 'fulfilled').length
      if (targets.includes(String(currentConvId.value))) {
        newChat(false)
      }
      await loadConversations()
      if (deleted) ElMessage.success(`已删除 ${deleted} 条会话`)
      if (deleted < targets.length) ElMessage.warning(`${targets.length - deleted} 条会话删除失败`)
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) {
        ElMessage.error(e.message)
      }
    }
  }

  // ---------------- WebSocket ----------------
  function resolveWsBase(): string {
    const cfg = String(boot.value?.ws_url || boot.value?.settings?.ws_url || '').trim()
    if (cfg) return cfg
    return resolveClientWsBase()
  }

  function clearReconnectTimer() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function scheduleReconnect() {
    if (disposed.value || manualClose) return
    clearReconnectTimer()
    const delay = Math.min(30000, 1000 * 2 ** Math.min(retryCount++, 5))
    wsStatus.value = 'reconnecting'
    reconnectTimer = setTimeout(() => {
      void connectWs()
    }, delay)
  }

  async function connectWs() {
    if (disposed.value) return
    if (ws && (ws.readyState === 0 || ws.readyState === 1)) return
    manualClose = false
    wsStatus.value = 'connecting'
    try {
      const ticketRes: any = await AiApi.ticket()
      if (!ticketRes?.ticket) {
        wsStatus.value = 'closed'
        scheduleReconnect()
        return
      }
      const base = resolveWsBase()
      const sep = base.includes('?') ? '&' : '?'
      const socket = new WebSocket(`${base}${sep}ticket=${encodeURIComponent(String(ticketRes.ticket))}`)
      ws = socket
      socket.onopen = () => {
        wsStatus.value = 'open'
        retryCount = 0
        if (pingTimer) clearInterval(pingTimer)
        pingTimer = setInterval(() => {
          try {
            socket.send(JSON.stringify({ a: 'ping' }))
          } catch {
            // ignore
          }
        }, 25000)
        for (const [sid, lastSeq] of activeStreams) {
          try {
            socket.send(JSON.stringify({ a: 'resume', stream_id: sid, last_seq: lastSeq }))
          } catch {
            // ignore
          }
        }
        // 重连后对账当前会话/任务快照
        if (currentConvId.value && view.value === 'chat' && !sending.value) {
          void resyncCurrentConversation()
        }
      }
      socket.onmessage = (event) => {
        let frame: any
        try {
          frame = JSON.parse(event.data)
        } catch {
          return
        }
        if (frame.e === 'pong') return
        if (frame.stream_id && typeof frame.seq === 'number') {
          const prev = activeStreams.get(String(frame.stream_id)) || 0
          activeStreams.set(String(frame.stream_id), Math.max(prev, Number(frame.seq)))
          if (frame.e === 'completed') activeStreams.delete(String(frame.stream_id))
        }
        handleFrame(frame)
      }
      socket.onerror = () => {
        // onclose 会负责重连
      }
      socket.onclose = () => {
        if (pingTimer) {
          clearInterval(pingTimer)
          pingTimer = null
        }
        if (ws === socket) ws = null
        if (manualClose || disposed.value) {
          wsStatus.value = 'closed'
          return
        }
        scheduleReconnect()
      }
    } catch {
      wsStatus.value = 'closed'
      scheduleReconnect()
    }
  }

  async function resyncCurrentConversation() {
    if (!currentConvId.value) return
    try {
      const res: any = await AiApi.messages({ conversation_id: currentConvId.value, limit: 200 })
      const serverItems: AiMessage[] = (res?.items || []).map(normalizeMessage)
      if (serverItems.length >= messages.value.length) {
        messages.value = serverItems
        sending.value = false
        await loadConversationArtifacts(currentConvId.value)
      }
    } catch {
      // ignore
    }
  }

  function lastStreamingAssistant(): AiMessage | undefined {
    return [...messages.value].reverse().find((m) => m.role === 'assistant' && (m.streaming || m.status === 'streaming'))
  }

  function fallbackStreamingAssistant(): AiMessage {
    const found = lastStreamingAssistant()
    if (found) return found
    const created: AiMessage = {
      id: `local-${Date.now()}`,
      role: 'assistant',
      content: '',
      status: 'streaming',
      streaming: true,
      tool_calls: [],
      artifacts: [],
      reasoning_content: '',
      created_at: Math.floor(Date.now() / 1000),
    }
    messages.value.push(created)
    return created
  }

  function ensureStreamingAssistant(id?: string): AiMessage {
    if (id) {
      const existing = messages.value.find((m) => String(m.id) === String(id))
      if (existing) {
        existing.streaming = true
        existing.status = 'streaming'
        return existing
      }
      const created: AiMessage = {
        id: String(id),
        role: 'assistant',
        content: '',
        status: 'streaming',
        streaming: true,
        tool_calls: [],
        artifacts: [],
        reasoning_content: '',
        created_at: Math.floor(Date.now() / 1000),
      }
      messages.value.push(created)
      return created
    }
    return fallbackStreamingAssistant()
  }

  function upsertToolCall(target: AiMessage, payload: any): AiToolCall {
    if (!Array.isArray(target.tool_calls)) target.tool_calls = []
    const id = String(payload.id || '')
    const code = String(payload.code || payload.name || '')
    let call = target.tool_calls.find((c) => (id && String(c.id || '') === id) || (!id && String(c.code || '') === code && !c.status))
    if (!call) {
      call = {
        id,
        code,
        name: String(payload.name || code),
        args: payload.args || {},
        risk_level: Number(payload.risk_level || 0),
        requires_confirm: Boolean(payload.requires_confirm),
        status: 'running',
      }
      target.tool_calls.push(call)
    } else {
      call.args = payload.args || call.args || {}
      call.risk_level = Number(payload.risk_level ?? call.risk_level ?? 0)
      call.requires_confirm = Boolean(payload.requires_confirm ?? call.requires_confirm)
      if (payload.requires_confirm) call.status = 'pending'
    }
    return call
  }

  function updateTaskFromFrame(type: string, d: any) {
    const task = currentTask.value
    if (!task) return
    if (d?.scope === 'task' && d?.id && String(d.id) !== String(task.task.id)) return
    if (type === 'status' && d?.scope === 'task' && d?.status) {
      task.task.status = String(d.status)
    }
    if (type === 'plan' && Array.isArray(d?.steps)) {
      const existing = new Map(task.steps.map((s) => [Number(s.seq), s]))
      task.steps = d.steps.map((s: any) => {
        const prev = existing.get(Number(s.seq))
        return {
          seq: Number(s.seq),
          title: String(s.title || prev?.title || ''),
          status: String(s.status || prev?.status || 'pending'),
          summary: prev?.summary || '',
          error_msg: prev?.error_msg || '',
          goal: prev?.goal || '',
        }
      })
    }
    if (type === 'step') {
      const seq = Number(d?.seq || 0)
      if (seq > 0) {
        const cur = task.steps.find((s) => Number(s.seq) === seq)
        if (cur) {
          cur.title = String(d.title || cur.title)
          cur.status = String(d.status || cur.status)
          if (d.summary) cur.summary = String(d.summary)
          if (d.error) cur.error_msg = String(d.error)
        } else {
          task.steps.push({
            seq,
            title: String(d.title || `步骤 ${seq}`),
            status: String(d.status || 'pending'),
            summary: d.summary || '',
            error_msg: d.error || '',
          })
        }
      }
    }
  }

  function handleFrame(frame: any) {
    const evt = String(frame?.e || '')
    const d = frame?.d
    if (evt === 'stream' && d) {
      const type = String(d.type || '')
      if (type === 'start') {
        const msg = ensureStreamingAssistant(d.assistant_message_id ? String(d.assistant_message_id) : undefined)
        if (!sending.value && view.value === 'chat') {
          // 其他标签页/任务续跑场景
        }
        void msg
        return
      }
      if (type === 'content') {
        const target = fallbackStreamingAssistant()
        target.content = (target.content || '') + String(d.delta || '')
        return
      }
      if (type === 'reasoning') {
        const target = fallbackStreamingAssistant()
        target.reasoning_content = (target.reasoning_content || '') + String(d.delta || '')
        return
      }
      if (type === 'tool_call') {
        const target = fallbackStreamingAssistant()
        upsertToolCall(target, d)
        return
      }
      if (type === 'tool_result') {
        const target = fallbackStreamingAssistant()
        if (!Array.isArray(target.tool_calls)) target.tool_calls = []
        const id = String(d.id || '')
        const code = String(d.code || '')
        const call = target.tool_calls.find((c) => (id && String(c.id || '') === id) || (!id && String(c.code || '') === code && c.status !== 'success'))
        if (call) {
          call.status = d.status === 'failed' ? 'failed' : 'success'
          call.preview = String(d.preview || '')
        } else {
          target.tool_calls.push({
            id,
            code,
            name: code,
            status: d.status === 'failed' ? 'failed' : 'success',
            preview: String(d.preview || ''),
          })
        }
        return
      }
      if (type === 'artifact') {
        const target = fallbackStreamingAssistant()
        if (!Array.isArray(target.artifacts)) target.artifacts = []
        const artifact: AiArtifact = {
          file_id: String(d.file_id || ''),
          name: String(d.name || '产物'),
          artifact_type: d.artifact_type,
          ext: d.ext,
          size: Number(d.size || 0),
        }
        if (artifact.file_id && !target.artifacts.some((a) => a.file_id === artifact.file_id)) {
          target.artifacts.push(artifact)
        }
        return
      }
      if (type === 'action_required') {
        const target = fallbackStreamingAssistant()
        target.action_token = String(d.token || '')
        target.action_pending = true
        const call = upsertToolCall(target, {
          id: d.call_id || target.tool_calls?.[target.tool_calls.length - 1]?.id,
          code: d.tool_code,
          name: d.tool_code,
          args: d.args,
          risk_level: d.risk_level || 2,
          requires_confirm: true,
        })
        call.status = 'pending'
        return
      }
      if (['plan', 'step', 'status'].includes(type)) {
        updateTaskFromFrame(type, d)
        return
      }
      return
    }
    if (evt === 'completed' && d) {
      const target = lastStreamingAssistant() || [...messages.value].reverse().find((m) => m.role === 'assistant')
      if (target) {
        const status = String(d.status || 'success')
        target.streaming = false
        target.status = status === 'success' ? 'completed' : status
        if (d.action_pending) {
          target.action_pending = true
          target.action_token = String(d.action_token || target.action_token || '')
        }
        if (d.error) target.error = String(d.error)
      }
      sending.value = false
      if (d.kind === 'task') {
        void handleTaskCompleted(d)
      }
      if (currentConvId.value) {
        void loadConversations()
        void loadConversationArtifacts(currentConvId.value)
      }
      void loadFiles()
      if ((view.value === 'zcode' || view.value === 'chat') && activePreviewId.value) {
        // AI 改完文件后同步刷新当前预览（HTML/CSS 等）
        setTimeout(() => retryPreviewTab(activePreviewId.value), 300)
      }
      return
    }
    if (evt === 'notify' && d) {
      if (d.type === 'conversation_title') void loadConversations()
      return
    }
  }

  async function handleTaskCompleted(d: any) {
    const id = String(d.task_id || currentTaskId.value || '')
    if (id) {
      if (String(currentTaskId.value) === id) {
        await refreshCurrentTask(id)
      }
      await loadTasks()
      const status = String(d.status || '')
      const task = tasks.value.find((t) => String(t.id) === id) || currentTask.value?.task
      if (status === 'success' || status === 'failed' || status === 'aborted') {
        const ok = status === 'success'
        desktopNotify({
          title: brandTitle(ok ? '任务完成' : '任务未完成'),
          body: (task?.title || '你提交的任务') + (ok ? ' 已执行完成' : ' 执行失败或被取消'),
          route: `/ai/workspace?view=tasks&id=${id}`,
        })
        ElMessage({
          type: ok ? 'success' : 'warning',
          message: ok ? '任务已完成' : (d.error || '任务未完成'),
        })
      }
    }
  }

  // ---------------- Chat actions ----------------
  async function uploadFiles(fileList: FileList | File[], addToComposer = true) {
    const list = Array.from(fileList || [])
    if (!list.length) return
    const maxMb = Number(boot.value?.settings?.upload_max_mb || 20)
    const videoMaxMb = Number(boot.value?.settings?.upload_video_max_mb || 100)
    const videoExts = ['mp4', 'webm', 'mov', 'm4v', 'avi', 'mkv']
    uploading.value = true
    try {
      for (const file of list) {
        const ext = extensionOf(file.name)
        const isVideo = videoExts.includes(ext)
        const limitMb = isVideo ? videoMaxMb : maxMb
        if (file.size > limitMb * 1024 * 1024) {
          ElMessage.warning(`文件「${file.name}」超过 ${limitMb}MB 限制`)
          continue
        }
        const tempId = `upload-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
        const temp: PendingAttachment = {
          id: tempId,
          name: file.name,
          size: file.size,
          ext: extensionOf(file.name),
          kind: 'upload',
          uploading: true,
          parse_status: 'pending',
        }
        if (addToComposer) attachments.value.push(temp)
        try {
          const projectScope = view.value === 'zcode'
          const res: any = await AiApi.upload(
            file,
            projectScope && currentProjectId.value ? currentProjectId.value : undefined,
            projectScope && currentSpaceId.value ? currentSpaceId.value : undefined,
          )
          if (addToComposer) {
            const idx = attachments.value.findIndex((a) => a.id === tempId)
            if (idx >= 0) {
              attachments.value[idx] = {
                id: String(res.id),
                name: res.name || file.name,
                ext: res.ext || extensionOf(file.name),
                size: Number(res.size || file.size),
                mime: res.mime,
                kind: 'upload',
                parse_status: res.parse_status || 'pending',
                uploading: false,
              }
            }
          }
          if (!addToComposer) {
            ElMessage.success(`文件「${res.name || file.name}」上传成功`)
          }
          if (view.value === 'files' || view.value === 'zcode') void loadFiles()
        } catch (e: any) {
          if (addToComposer) {
            const idx = attachments.value.findIndex((a) => a.id === tempId)
            if (idx >= 0) {
              attachments.value[idx] = { ...attachments.value[idx]!, uploading: false, localError: e?.message || '上传失败' }
            }
          }
          ElMessage.error(e?.message || `文件「${file.name}」上传失败`)
        }
      }
    } finally {
      uploading.value = uploadingAttachments.value
    }
  }

  function removeAttachment(id: string) {
    attachments.value = attachments.value.filter((a) => String(a.id) !== String(id))
  }

  function clearAttachments() {
    attachments.value = []
  }

  async function sendMessage() {
    if (sending.value) return
    if (uploadingAttachments.value) {
      ElMessage.warning('附件正在上传，请稍候')
      return
    }
    const content = input.value.trim()
    const readyAttachments = attachments.value.filter((a) => !a.uploading && !a.localError && !String(a.id).startsWith('upload-'))
    if (!content && readyAttachments.length === 0) {
      ElMessage.warning('请输入内容或上传附件')
      return
    }
    if (taskMode.value) {
      if (content.length < 10) {
        ElMessage.warning('任务目标至少 10 个字')
        return
      }
      const ok = await createTask(content)
      if (ok) {
        input.value = ''
        attachments.value = []
      }
      return
    }
    if (wsStatus.value !== 'open') {
      ElMessage.warning('实时连接已断开，正在重连…')
      return
    }
    // 模型参数校验：无选中模型时先自动回落默认首个模型；完全无可用模型则阻断发送
    if (!selectedModelId.value && models.value.length) {
      selectedModelId.value = String(models.value[0]!.id)
    }
    if (!selectedModelId.value) {
      ElMessage.warning('模型未配置，请先在后台「模型管理」添加接入点与模型')
      return
    }
    sending.value = true
    const pendingAttachments = readyAttachments.map((a) => ({
      id: String(a.id),
      name: a.name,
      ext: a.ext,
      size: a.size,
    }))
    const payload = {
      content,
      conversation_id: currentConvId.value || undefined,
      agent_id: selectedAgentId.value || undefined,
      model_id: selectedModelId.value || undefined,
      attachments: pendingAttachments.map((a) => a.id),
      deep_think: deepThink.value,
      web_search: webSearch.value,
      connector_ids: selectedConnectorIds.value.map((id) => String(id)),
      domain: view.value === 'zcode' || currentProjectId.value ? 'project' : domain.value,
      // 新会话归属当前项目（zcode 与项目绑定会话强制归属；0/空 = 不归属）
      project_id: (view.value === 'zcode' || !currentConvId.value) && currentProjectId.value
        ? currentProjectId.value
        : undefined,
      page_path: typeof location !== 'undefined' ? location.pathname : '',
    }
    input.value = ''
    attachments.value = []
    try {
      const res: any = await AiApi.send(payload)
      currentConvId.value = String(res.conversation_id)
      if (res.stream_id) activeStreams.set(String(res.stream_id), 0)
      if (!messages.value.some((m) => String(m.id) === String(res.user_message_id))) {
        messages.value.push({
          id: String(res.user_message_id),
          role: 'user',
          content,
          attachments: pendingAttachments,
          status: 'completed',
          created_at: Math.floor(Date.now() / 1000),
        })
      }
      if (!messages.value.some((m) => String(m.id) === String(res.assistant_message_id))) {
        messages.value.push({
          id: String(res.assistant_message_id),
          role: 'assistant',
          content: '',
          status: 'streaming',
          streaming: true,
          tool_calls: [],
          artifacts: [],
          reasoning_content: '',
          created_at: Math.floor(Date.now() / 1000),
        })
      }
      // zcode 保持三栏形态，其余发送后进入普通聊天页
      if (view.value !== 'zcode') view.value = 'chat'
      void loadConversations()
    } catch (e: any) {
      sending.value = false
      input.value = content
      if (pendingAttachments.length) attachments.value = readyAttachments
      ElMessage.error(e?.message || e?.msg || '发送失败')
    }
  }

  async function stopGeneration() {
    try {
      await AiApi.stop({ conversation_id: currentConvId.value || undefined })
    } catch (e: any) {
      ElMessage.error(e?.message || '停止失败')
    }
  }

  async function decideAction(message: AiMessage, decision: string) {
    if (!message.action_token) return
    try {
      await AiApi.decide({ token: message.action_token, decision })
      message.action_pending = false
      const res: any = await AiApi.continueChat({
        conversation_id: currentConvId.value,
        action_token: message.action_token,
      })
      if (res?.stream_id) activeStreams.set(String(res.stream_id), 0)
      if (res?.assistant_message_id && !messages.value.some((m) => String(m.id) === String(res.assistant_message_id))) {
        messages.value.push({
          id: String(res.assistant_message_id),
          role: 'assistant',
          content: '',
          status: 'streaming',
          streaming: true,
          tool_calls: [],
          artifacts: [],
          reasoning_content: '',
          created_at: Math.floor(Date.now() / 1000),
        })
      }
      sending.value = true
    } catch (e: any) {
      ElMessage.error(e?.message || '操作失败')
    }
  }

  // ---------------- Files ----------------
  async function loadFiles() {
    filesLoading.value = true
    try {
      const params: Record<string, any> = {
        page: fileFilter.page,
        limit: fileFilter.limit,
      }
      if (fileFilter.kind) params.kind = fileFilter.kind
      if (fileFilter.keyword.trim()) params.keyword = fileFilter.keyword.trim()
      // 仅项目工作区按项目过滤；全局文件与产物页不携带项目，避免项目文件混入
      if (view.value === 'zcode' && currentProjectId.value) {
        params.project_id = currentProjectId.value
      }
      const res: any = await AiApi.files(params)
      files.value = res?.items || []
      filesTotal.value = Number(res?.total || 0)
    } catch (e: any) {
      ElMessage.error(e?.message || '加载文件列表失败')
    } finally {
      filesLoading.value = false
    }
  }

  function setFileFilterKind(kind: string) {
    fileFilter.kind = kind
    fileFilter.page = 1
    void loadFiles()
  }

  function onFileSearch() {
    fileFilter.page = 1
    void loadFiles()
  }

  function onFilePageChange(page: number) {
    fileFilter.page = page
    void loadFiles()
  }

  async function reparseFile(id: string) {
    try {
      await AiApi.fileReparse(id)
      ElMessage.success('已重新提交解析')
      setTimeout(() => {
        void loadFiles()
      }, 1500)
    } catch (e: any) {
      ElMessage.error(e?.message || '重新解析失败')
    }
  }

  async function removeFile(item: { id: string; name?: string }) {
    try {
      await ElMessageBox.confirm(`确认删除文件「${item.name || item.id}」吗？`, '删除文件', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
      await AiApi.fileDelete(String(item.id))
      if (previewTabs.value.some((tab) => tab.id === String(item.id))) closePreviewTab(String(item.id))
      ElMessage.success('文件已删除')
      await loadFiles()
      if (view.value === 'chat' && currentConvId.value) await loadConversationArtifacts(currentConvId.value)
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  /** 解析 HTML 内相对引用（基于所在文件路径），返回项目内规范路径 */
  function resolveHtmlRefPath(baseName: string, ref: string): string {
    const clean = String(ref || '').split(/[?#]/)[0]
    if (!clean || /^(https?:|data:|blob:|\/\/|#|[a-z]+:)/i.test(clean)) return ''
    const baseParts = String(baseName || '').split('/')
    baseParts.pop()
    const stack = [...baseParts]
    for (const seg of clean.split('/')) {
      if (!seg || seg === '.') continue
      if (seg === '..') stack.pop()
      else stack.push(seg)
    }
    return stack.join('/')
  }

  function findProjectFileByPath(path: string): AiFileItem | undefined {
    const lower = path.toLowerCase()
    if (!lower) return undefined
    return (
      files.value.find((f) => String(f.name || '').toLowerCase() === lower)
      || files.value.find((f) => {
        const n = String(f.name || '').toLowerCase()
        return n.endsWith('/' + lower) || lower.endsWith('/' + n)
      })
    )
  }

  /**
   * 多文件项目 HTML 预览内联：srcdoc 单文件渲染无法解析相对路径引用，
   * 将同项目内被引用的 js/css 内容内联进 HTML，保证脚本可运行。
   * 仅作用于预览渲染，编辑器/下载仍取原始内容。
   */
  async function inlineProjectHtmlAssets(html: string, htmlName: string): Promise<string> {
    const contentCache = new Map<string, string>()
    const fetchContent = async (refPath: string): Promise<string> => {
      const cached = contentCache.get(refPath)
      if (cached !== undefined) return cached
      const target = findProjectFileByPath(refPath)
      if (!target) return ''
      try {
        const res: any = await AiApi.filePreview(String(target.id))
        const content = String(res?.content ?? '')
        if (content) contentCache.set(refPath, content)
        return content
      } catch {
        return ''
      }
    }
    let result = html
    // <script src="..."> → 内联脚本
    const scriptRe = /<script\b[^>]*\bsrc\s*=\s*(['"])([^'"]+)\1[^>]*>\s*<\/script>/gi
    const scriptMatches = [...result.matchAll(scriptRe)]
    for (const m of scriptMatches) {
      const refPath = resolveHtmlRefPath(htmlName, m[2])
      if (!refPath) continue
      const code = await fetchContent(refPath)
      if (!code) continue
      result = result.replace(m[0], `<script>\n${code}\n</script>`)
    }
    // <link rel="stylesheet" href="..."> → 内联样式
    const linkRe = /<link\b[^>]*>/gi
    const linkMatches = [...result.matchAll(linkRe)]
    for (const m of linkMatches) {
      const tag = m[0]
      if (!/rel\s*=\s*(['"]?)stylesheet\1/i.test(tag)) continue
      const hrefMatch = tag.match(/\bhref\s*=\s*(['"])([^'"]+)\1/i)
      if (!hrefMatch) continue
      const refPath = resolveHtmlRefPath(htmlName, hrefMatch[2])
      if (!refPath) continue
      const css = await fetchContent(refPath)
      if (!css) continue
      result = result.replace(tag, `<style>\n${css}\n</style>`)
    }
    return result
  }

  function revokeTabBlob(tab: PreviewTab | null | undefined) {
    if (!tab) return
    if (tab.blobUrl && typeof URL !== 'undefined') {
      try {
        URL.revokeObjectURL(tab.blobUrl)
      } catch {
        // ignore
      }
    }
    tab.blobUrl = ''
  }

  function revokePreviewBlob() {
    for (const tab of previewTabs.value) revokeTabBlob(tab)
  }

  async function loadPreviewTab(tab: PreviewTab) {
    tab.loading = true
    tab.error = ''
    tab.data = null
    revokeTabBlob(tab)
    try {
      const data: any = await AiApi.filePreview(tab.id)
      if (!previewTabs.value.some((t) => t.id === tab.id)) return
      if (data?.preview_type === 'html' && typeof data.content === 'string' && data.content) {
        try {
          data.content = await inlineProjectHtmlAssets(data.content, String(tab.file?.name || data.name || ''))
          if (!previewTabs.value.some((t) => t.id === tab.id)) return
        } catch {
          // 内联失败保持原始内容（维持原有 srcdoc 行为）
        }
      }
      tab.data = data
      if (data?.name) {
        tab.title = data.name
        tab.file = { ...(tab.file || { id: tab.id, name: data.name, kind: 'artifact' }), name: data.name }
      }
      if (data?.preview_type === 'image') {
        try {
          const blob: any = await AiApi.fileDownload(tab.id)
          if (!previewTabs.value.some((t) => t.id === tab.id)) return
          const blobData = blob instanceof Blob ? blob : new Blob([blob])
          revokeTabBlob(tab)
          tab.blobUrl = URL.createObjectURL(blobData)
        } catch (e: any) {
          tab.error = e?.message || '图片预览加载失败'
          ElMessage.error(tab.error)
        }
      }
    } catch (e: any) {
      if (!previewTabs.value.some((t) => t.id === tab.id)) return
      tab.error = e?.message || e?.msg || '预览加载失败'
      ElMessage.error(tab.error)
    } finally {
      tab.loading = false
    }
  }

  let browserTabSeq = 0
  const BLOCKED_URL_SCHEME = /^(javascript|data|file|vbscript|blob|about|chrome|edge|mailto|tel):/i

  function normalizeBrowserInput(raw: string): string {
    const text = String(raw || '').trim()
    if (!text) return ''
    if (/^https?:\/\//i.test(text)) return text
    if (/^\/\//.test(text)) return `https:${text}`
    if (BLOCKED_URL_SCHEME.test(text)) return ''
    if (/^(localhost|127\.0\.0\.1|(\d{1,3}\.){3}\d{1,3})(:\d+)?([/?#]|$)/i.test(text)) {
      return `http://${text}`
    }
    if (/\s/.test(text) || !/\.[a-z]{2,}(:\d+)?([/?#]|$)/i.test(text)) {
      return `https://www.baidu.com/s?wd=${encodeURIComponent(text)}`
    }
    return `https://${text}`
  }

  function browserTitleFromUrl(url: string): string {
    if (!url) return '新标签页'
    try {
      const parsed = new URL(url)
      if (/baidu\.com$/i.test(parsed.hostname) && parsed.pathname.startsWith('/s')) {
        const wd = parsed.searchParams.get('wd')
        if (wd) return `${wd} - 搜索`
      }
      return parsed.hostname.replace(/^www\./i, '') || url
    } catch {
      return url
    }
  }

  function applyBrowserUrl(tab: PreviewTab, url: string, pushHistory: boolean) {
    if (pushHistory) {
      const nextHistory = tab.history.slice(0, tab.historyIndex + 1)
      nextHistory.push(url)
      tab.history = nextHistory
      tab.historyIndex = nextHistory.length - 1
    }
    tab.url = url
    tab.address = url
    tab.title = browserTitleFromUrl(url)
    tab.error = ''
    tab.reloadKey += 1
  }

  function createBrowserTab(url = ''): string {
    const normalized = url ? normalizeBrowserInput(url) : ''
    browserTabSeq += 1
    const id = `browser:${Date.now()}-${browserTabSeq}`
    previewTabs.value.push({
      id,
      kind: 'browser',
      title: normalized ? browserTitleFromUrl(normalized) : '新标签页',
      file: null,
      data: null,
      loading: false,
      error: '',
      blobUrl: '',
      url: normalized,
      address: normalized,
      history: normalized ? [normalized] : [],
      historyIndex: normalized ? 0 : -1,
      reloadKey: 0,
    })
    activePreviewId.value = id
    previewVisible.value = true
    previewFullscreen.value = false
    mobileSidebarOpen.value = false
    return id
  }

  function openBrowserTab(url = ''): string {
    const trimmed = String(url || '').trim()
    if (trimmed && !normalizeBrowserInput(trimmed)) {
      ElMessage.warning('仅支持 http/https 网址')
      return ''
    }
    return createBrowserTab(trimmed)
  }

  function openBrowserUrlInPanel(raw: string) {
    const url = normalizeBrowserInput(raw)
    if (!url) {
      ElMessage.warning('仅支持打开 http/https 链接')
      return
    }
    const existing = previewTabs.value.find((tab) => tab.kind === 'browser' && tab.url === url)
    if (existing) {
      activePreviewId.value = existing.id
      previewVisible.value = true
      previewFullscreen.value = false
      return
    }
    const active = activePreviewTab.value
    if (active && active.kind === 'browser' && !active.url) {
      applyBrowserUrl(active, url, true)
      previewVisible.value = true
      previewFullscreen.value = false
      return
    }
    createBrowserTab(url)
  }

  function navigateBrowserTab(id: string, raw?: string) {
    const tab = previewTabs.value.find((t) => t.id === String(id) && t.kind === 'browser')
    if (!tab) return
    const input = String(raw ?? tab.address ?? '').trim()
    if (!input) return
    const url = normalizeBrowserInput(input)
    if (!url) {
      ElMessage.warning('仅支持 http/https 网址')
      return
    }
    applyBrowserUrl(tab, url, true)
  }

  function updateBrowserAddress(id: string, value: string) {
    const tab = previewTabs.value.find((t) => t.id === String(id) && t.kind === 'browser')
    if (tab) tab.address = value
  }

  function browserHistoryGo(id: string, delta: number) {
    const tab = previewTabs.value.find((t) => t.id === String(id) && t.kind === 'browser')
    if (!tab) return
    const nextIndex = tab.historyIndex + delta
    if (nextIndex < 0 || nextIndex >= tab.history.length) return
    tab.historyIndex = nextIndex
    applyBrowserUrl(tab, tab.history[nextIndex]!, false)
  }

  function browserBack(id: string) {
    browserHistoryGo(id, -1)
  }

  function browserForward(id: string) {
    browserHistoryGo(id, 1)
  }

  function browserReload(id: string) {
    const tab = previewTabs.value.find((t) => t.id === String(id) && t.kind === 'browser')
    if (tab && tab.url) tab.reloadKey += 1
  }

  function openBrowserInExternal(id: string) {
    const tab = previewTabs.value.find((t) => t.id === String(id) && t.kind === 'browser')
    if (tab?.url) openExternalUrl(tab.url)
  }

  async function openPreview(item: AiFileItem | AiArtifact | string) {
    const id = typeof item === 'string' ? item : String((item as any).id || (item as any).file_id)
    if (!id) return
    const file: AiFileItem = typeof item === 'string'
      ? (files.value.find((f) => String(f.id) === id) || { id, name: '文件预览', kind: 'artifact' })
      : (item as AiFileItem)
    previewVisible.value = true
    previewFullscreen.value = false
    mobileSidebarOpen.value = false
    const existing = previewTabs.value.find((tab) => tab.kind === 'file' && tab.id === id)
    if (existing) {
      activePreviewId.value = id
      // 文件内容可能已被服务端更新（AI 增量改文件/补齐文件），重新打开时始终拉取最新
      void loadPreviewTab(existing)
      return
    }
    previewTabs.value.push({
      id,
      kind: 'file',
      title: file.name || '文件预览',
      file,
      data: null,
      loading: true,
      error: '',
      blobUrl: '',
      url: '',
      address: '',
      history: [],
      historyIndex: -1,
      reloadKey: 0,
    })
    activePreviewId.value = id
    const reactiveTab = previewTabs.value.find((tab) => tab.id === id)
    if (reactiveTab) void loadPreviewTab(reactiveTab)
  }

  function selectPreviewTab(id: string) {
    if (!previewTabs.value.some((tab) => tab.id === id)) return
    activePreviewId.value = String(id)
    previewVisible.value = true
  }

  function closePreviewTab(id: string) {
    const idx = previewTabs.value.findIndex((tab) => tab.id === String(id))
    if (idx < 0) return
    const [removed] = previewTabs.value.splice(idx, 1)
    revokeTabBlob(removed)
    if (activePreviewId.value === String(id)) {
      const next = previewTabs.value[idx] || previewTabs.value[idx - 1] || null
      activePreviewId.value = next?.id || ''
    }
    if (!previewTabs.value.length) {
      previewVisible.value = false
      previewFullscreen.value = false
      activePreviewId.value = ''
    }
  }

  function retryPreviewTab(id?: string) {
    const targetId = id ? String(id) : activePreviewId.value
    const tab = previewTabs.value.find((t) => t.id === targetId && t.kind === 'file')
    if (tab && !tab.loading) void loadPreviewTab(tab)
  }

  function hidePreview() {
    previewVisible.value = false
    previewFullscreen.value = false
  }

  function reopenPreview() {
    if (previewVisible.value) return
    if (!previewTabs.value.length) {
      createBrowserTab()
      return
    }
    previewVisible.value = true
  }

  function togglePreviewFullscreen() {
    previewFullscreen.value = !previewFullscreen.value
  }

  function closePreview() {
    revokePreviewBlob()
    previewTabs.value = []
    activePreviewId.value = ''
    previewVisible.value = false
    previewFullscreen.value = false
  }

  async function downloadFile(item: { id: string; name?: string }) {
    const id = String(item?.id || '')
    if (!id) return
    try {
      const res: any = await AiApi.fileDownload(id)
      const blob = res instanceof Blob ? res : new Blob([res])
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      // 带目录的产物名（css/style.css）下载时取 basename，避免 a.download 含路径分隔符
      const rawName = String(item.name || previewData.value?.name || previewFile.value?.name || `file-${id}`)
      a.download = rawName.includes('/') ? rawName.split('/').pop() || rawName : rawName
      document.body.appendChild(a)
      a.click()
      a.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
      ElMessage.success('开始下载')
    } catch (e: any) {
      ElMessage.error(e?.message || e?.msg || '下载失败')
    }
  }

  /** 项目文件树整包 ZIP 下载（失败时后端返回 JSON，需识别报错） */
  async function downloadProjectZip(project?: { id?: string | number; name?: string }) {
    const id = String(project?.id || currentProjectId.value || '')
    if (!id) {
      ElMessage.warning('请先选择一个项目')
      return
    }
    const name = String(project?.name || projects.value.find((p) => String(p.id) === id)?.name || 'project')
    try {
      const res: any = await AiApi.projectDownloadZip(id)
      const blob = res instanceof Blob ? res : new Blob([res])
      if (blob.type && blob.type.includes('application/json')) {
        const text = await blob.text()
        let msg = '打包下载失败'
        try {
          const j = JSON.parse(text)
          msg = j?.msg || j?.message || j?.error || msg
        } catch {}
        ElMessage.error(String(msg))
        return
      }
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `${name}.zip`
      document.body.appendChild(a)
      a.click()
      a.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
      ElMessage.success('项目整包下载已开始')
    } catch (e: any) {
      ElMessage.error(e?.message || e?.msg || '项目整包下载失败')
    }
  }

  // ---------------- 产物历史版本 ----------------
  const versionsVisible = ref(false)
  const versionsLoading = ref(false)
  const versionsItems = ref<AiArtifactVersion[]>([])
  const versionsCurrent = ref(0)
  const versionsFile = ref<AiFileItem | null>(null)

  async function openVersions(file: AiFileItem | null) {
    if (!file?.id) return
    versionsFile.value = file
    versionsLoading.value = true
    versionsVisible.value = true
    try {
      const res: any = await AiApi.fileVersions(String(file.id))
      versionsItems.value = res?.items || []
      versionsCurrent.value = Number(res?.current_version || 0)
    } catch (e: any) {
      ElMessage.error(e?.message || '加载版本历史失败')
    } finally {
      versionsLoading.value = false
    }
  }

  async function previewVersion(version: AiArtifactVersion) {
    const file = versionsFile.value
    if (!file) return
    const tabId = `version:${version.id}`
    let tab = previewTabs.value.find((t) => t.id === tabId)
    if (!tab) {
      previewTabs.value.push({
        id: tabId,
        kind: 'file',
        title: `${file.name} v${version.version}`,
        file: { id: String(file.id), name: file.name, kind: 'artifact' },
        data: null,
        loading: true,
        error: '',
        blobUrl: '',
        url: '',
        address: '',
        history: [],
        historyIndex: -1,
        reloadKey: 0,
      })
      tab = previewTabs.value.find((t) => t.id === tabId)
    }
    if (tab) {
      activePreviewId.value = tabId
      previewVisible.value = true
      tab.loading = true
      tab.error = ''
      try {
        const data: any = await AiApi.fileVersionPreview(String(file.id), String(version.id))
        tab.data = data
        tab.title = `${file.name} v${version.version}`
      } catch (e: any) {
        tab.error = e?.message || '版本预览失败'
      } finally {
        tab.loading = false
      }
    }
  }

  async function rollbackVersion(version: AiArtifactVersion) {
    const file = versionsFile.value
    if (!file) return
    try {
      await ElMessageBox.confirm(
        `确认把「${file.name}」回滚到 v${version.version} 吗？当前内容会先自动快照，版本链只增不改。`,
        '回滚版本',
        { type: 'warning', confirmButtonText: '回滚', cancelButtonText: '取消' },
      )
      const res: any = await AiApi.fileVersionRollback(String(file.id), String(version.id))
      ElMessage.success(`已回滚（当前 v${Number(res?.version || 0)}）`)
      versionsVisible.value = false
      const tab = previewTabs.value.find((t) => t.id === String(file.id))
      if (tab) void loadPreviewTab(tab)
      await loadFiles()
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  function useFileInChat(file: AiFileItem, domainKey = 'report') {
    const mode = WORKBENCH_MODES.find((m) => m.domain === domainKey) || WORKBENCH_MODES[0]!
    modeKey.value = mode.key
    domain.value = mode.domain
    if (!attachments.value.some((a) => String(a.id) === String(file.id))) {
      attachments.value.push({
        id: String(file.id),
        name: file.name,
        ext: file.ext,
        size: file.size,
        mime: file.mime,
        kind: file.kind,
        parse_status: file.parse_status,
        artifact_type: file.artifact_type,
      })
    }
    input.value =
      domainKey === 'report'
        ? `请分析我上传的「${file.name}」，输出数据规模、字段统计、主要发现与建议，并生成一份报表产物。`
        : `请阅读我上传的「${file.name}」，提取核心要点并整理成结构化摘要。`
    currentConvId.value = ''
    messages.value = []
    closePreview()
    view.value = 'home'
    mobileSidebarOpen.value = false
  }

  // ---------------- Tasks ----------------
  async function loadTasks() {
    tasksLoading.value = true
    try {
      const res: any = await AiApi.tasks({ page: 1, limit: 50 })
      tasks.value = res?.items || []
    } catch (e: any) {
      ElMessage.error(e?.message || '加载任务失败')
    } finally {
      tasksLoading.value = false
    }
  }

  function stopTaskPoll() {
    if (taskPollTimer) {
      clearInterval(taskPollTimer)
      taskPollTimer = null
    }
  }

  function isActiveTask(status?: string) {
    return ['queued', 'planning', 'running'].includes(String(status || ''))
  }

  function startTaskPoll() {
    stopTaskPoll()
    taskPollTimer = setInterval(async () => {
      if (!currentTaskId.value) {
        stopTaskPoll()
        return
      }
      const task = currentTask.value?.task
      if (task && !isActiveTask(task.status)) {
        stopTaskPoll()
        return
      }
      await refreshCurrentTask(currentTaskId.value)
    }, 2500)
  }

  async function refreshCurrentTask(id: string) {
    try {
      const detail: any = await AiApi.taskDetail(String(id))
      if (String(currentTaskId.value) !== String(id)) return
      currentTask.value = detail as AiTaskDetail
      if (detail?.task && !isActiveTask(detail.task.status)) {
        stopTaskPoll()
        if (view.value === 'tasks') void loadTasks()
      }
    } catch {
      // ignore polling error
    }
  }

  async function openTask(id: string) {
    currentTaskId.value = String(id)
    view.value = 'tasks'
    mobileSidebarOpen.value = false
    taskLoading.value = true
    try {
      await refreshCurrentTask(String(id))
      if (currentTask.value?.task && isActiveTask(currentTask.value.task.status)) {
        startTaskPoll()
      } else {
        stopTaskPoll()
      }
    } finally {
      taskLoading.value = false
    }
  }

  async function createTask(goal: string) {
    if (goal.trim().length < 10) {
      ElMessage.warning('任务目标至少 10 个字')
      return false
    }
    try {
      const res: any = await AiApi.taskCreate({
        goal: goal.trim(),
        agent_id: selectedAgentId.value || undefined,
        model_id: selectedModelId.value || undefined,
        task_type: taskType.value || 'general',
        project_id: currentProjectId.value || undefined,
        conversation_id: currentConvId.value || undefined,
      })
      ElMessage.success('任务已创建，正在规划执行')
      currentTaskId.value = String(res.task_id)
      input.value = ''
      taskMode.value = false
      await loadTasks()
      // 直接进入任务会话，实时查看规划与执行过程
      await openConv(String(res.conversation_id))
      return true
    } catch (e: any) {
      ElMessage.error(e?.message || e?.msg || '创建任务失败')
      return false
    }
  }

  async function cancelTask(id: string) {
    try {
      await ElMessageBox.confirm('确认取消该任务吗？已完成的步骤和产物会保留。', '取消任务', {
        type: 'warning',
        confirmButtonText: '取消任务',
        cancelButtonText: '再想想',
      })
      await AiApi.taskCancel(String(id))
      ElMessage.success('已提交取消')
      await refreshCurrentTask(String(id))
      await loadTasks()
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  async function removeTask(id: string) {
    try {
      await ElMessageBox.confirm('删除后任务将从任务中心移除，其会话与产物仍会保留。', '删除任务', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '再想想',
      })
      await AiApi.taskDelete(String(id))
      ElMessage.success('已删除')
      if (String(currentTaskId.value) === String(id)) {
        stopTaskPoll()
        currentTaskId.value = ''
        currentTask.value = null
      }
      await loadTasks()
    } catch (e: any) {
      if (e !== 'cancel' && e !== 'close' && e?.message) ElMessage.error(e.message)
    }
  }

  // ---------------- Client / desktop ----------------
  function openClientDownload() {
    if (!downloadableClientUrl.value) {
      ElMessage.info('管理员尚未配置对应平台的客户端下载地址')
      return
    }
    openExternalUrl(downloadableClientUrl.value)
  }

  function bindDesktop() {
    const d = getDesktop()
    if (!d) return
    desktop.value = d
    if (typeof d.onNavigate === 'function') {
      try {
        desktopNavUnsub = d.onNavigate((target: string) => {
          if (!target) return
          if (target.includes('new=1')) {
            newChat(true)
            return
          }
          const [pathPart = '', queryPart = ''] = target.split('?')
          if (queryPart) {
            const params = new URLSearchParams(queryPart)
            const taskId = params.get('id')
            const convId = params.get('c')
            const viewParam = params.get('view')
            if (viewParam === 'tasks') {
              view.value = 'tasks'
              void loadTasks()
              if (taskId) void openTask(taskId)
              return
            }
            if (convId) {
              void openConv(convId)
              return
            }
          }
          if (pathPart.includes('/ai/workspace') || pathPart === '/workspace' || pathPart === '/') {
            view.value = 'home'
            mobileSidebarOpen.value = false
          }
        })
      } catch {
        // ignore
      }
    }
  }

  async function reloadConnectors() {
    try {
      const res = await AiApi.mcpConnectorList()
      connectors.value = res?.items || []
      const valid = new Set(connectors.value.filter((c) => Number(c.status) === 1).map((c) => String(c.id)))
      selectedConnectorIds.value = selectedConnectorIds.value.filter((id) => valid.has(String(id)))
    } catch (e: any) {
      ElMessage.error(e?.message || e?.msg || '加载 MCP 连接器失败')
    }
  }

  async function init() {
    if (initialized) return
    initialized = true
    loading.value = true
    error.value = ''
    bindDesktop()
    try {
      const res: any = await AiApi.bootstrap()
      boot.value = res || {}
      agents.value = res?.agents || []
      models.value = res?.models || []
      toolList.value = res?.tools || []
      domains.value = res?.domains || []
      connectors.value = res?.connectors || []
      clientMinVersion.value = String(res?.client?.min_version || '')
      if (!selectedModelId.value && models.value.length) {
        selectedModelId.value = String(models.value[0]!.id)
      }
      await Promise.all([loadConversations(), loadFiles(), loadSpaces(), loadProjects()])
      const query = route.query || {}
      const viewParam = String(query.view || '')
      if (viewParam === 'files') {
        view.value = 'files'
        await loadFiles()
      } else if (viewParam === 'tasks') {
        view.value = 'tasks'
        await loadTasks()
        if (query.id) await openTask(String(query.id))
      } else if (query.c) {
        await openConv(String(query.c))
      } else if (query.mode && WORKBENCH_MODES.some((m) => m.key === String(query.mode))) {
        setMode(String(query.mode))
      }
      void connectWs()
    } catch (e: any) {
      error.value = e?.message || e?.msg || '加载工作台失败'
      if (String(error.value).includes('登录')) {
        // 由页面展示登录引导
      }
    } finally {
      loading.value = false
    }
  }

  function destroy() {
    disposed.value = true
    manualClose = true
    clearReconnectTimer()
    if (pingTimer) {
      clearInterval(pingTimer)
      pingTimer = null
    }
    stopTaskPoll()
    try {
      ws?.close()
    } catch {
      // ignore
    }
    ws = null
    if (desktopNavUnsub) {
      try {
        desktopNavUnsub()
      } catch {
        // ignore
      }
      desktopNavUnsub = null
    }
    revokePreviewBlob()
  }

  onBeforeUnmount(destroy)

  return {
    activePreviewId,
    activePreviewTab,
    agents,
    applyTemplate,
    attachments,
    boot,
    browserBack,
    browserForward,
    browserReload,
    cancelTask,
    clientMinVersion,
    clientOutdated,
    closePreview,
    closePreviewTab,
    connectors,
    conversationKeyword,
    conversations,
    conversationsLoading,
    createProject,
    createSpace,
    createTask,
    currentAgent,
    currentConvId,
    currentMode,
    currentModel,
    currentProjectId,
    currentSpaceId,
    currentTask,
    currentTaskId,
    decideAction,
    deepThink,
    desktop,
    destroy,
    domain,
    domains,
    downloadFile,
    downloadProjectZip,
    enterProject,
    downloadableClientUrl,
    error,
    fileFilter,
    files,
    filesLoading,
    filesTotal,
    filteredConversations,
    formatTime,
    goHome,
    hasMessages,
    hidePreview,
    init,
    input,
    loadConversations,
    loadFiles,
    loadProjects,
    loadSpaces,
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
    onFilePageChange,
    onFileSearch,
    openBrowserInExternal,
    openBrowserTab,
    openBrowserUrlInPanel,
    openClientDownload,
    openConv,
    openPreview,
    openProjectManager,
    openProjectTopic,
    newZcodeTopic,
    projectTopics,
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
    projects,
    removeAttachment,
    removeConv,
    removeConvs,
    removeFile,
    removeTask,
    removeProject,
    removeSpace,
    renameConv,
    renameProject,
    renameSpace,
    reopenPreview,
    reparseFile,
    reloadConnectors,
    retryPreviewTab,
    rollbackVersion,
    selectPreviewTab,
    selectProject,
    selectedConnectorIds,
    selectSpace,
    selectedAgentId,
    selectedModelId,
    sendMessage,
    sending,
    sessionArtifacts,
    setDomain,
    setFileFilterKind,
    setMode,
    setSelectedAgent,
    setSelectedModel,
    sidebarMode,
    spaces,
    spacesLoading,
    stopGeneration,
    taskLoading,
    taskMode,
    taskType,
    tasks,
    tasksLoading,
    templates,
    togglePinConv,
    togglePreviewFullscreen,
    toolList,
    updateBrowserAddress,
    uploadFiles,
    uploading,
    uploadingAttachments,
    useFileInChat,
    versionPreview: previewVersion,
    versionRollback: rollbackVersion,
    versionsCurrent,
    versionsFile,
    versionsItems,
    versionsLoading,
    versionsVisible,
    view,
    webSearch,
    wsStatus,
    clearAttachments,
  }
}

/* eslint-disable @typescript-eslint/no-explicit-any */
import request from './request'

export interface AiAttachment {
  id: string
  name: string
  ext?: string
  size?: number
  mime?: string
  parse_status?: string
  kind?: string
  artifact_type?: string
}

export interface AiToolCall {
  id?: string
  code?: string
  name?: string
  args?: Record<string, any>
  risk_level?: number
  requires_confirm?: boolean
  status?: string
  preview?: string
}

export interface AiAgent {
  id: string
  code: string
  name: string
  avatar?: string
  description?: string
  greeting?: string
  suggestions?: string[]
  mode?: string
  model_id?: number
}

export interface AiModel {
  id: string
  name: string
  model_code?: string
  capabilities?: Record<string, number>
}

export interface AiDomain {
  key: string
  label: string
  description?: string
  suggestions?: Array<{ key: string; label: string; prompt: string }>
}

export interface AiConversation {
  id: string
  title: string
  message_count?: number
  pinned?: number
  project_id?: string
  space_id?: string
  last_message_at?: number
  created_at?: number
}

export interface AiSpace {
  id: string
  name: string
  description?: string
  icon?: string
  is_default?: number
  sort?: number
  project_count?: number
  created_at?: number
}

export interface AiProject {
  id: string
  space_id: string
  name: string
  category?: string
  description?: string
  status?: number
  sort?: number
  file_count?: number
  conversation_count?: number
  last_active_at?: number
  created_at?: number
}

export interface AiArtifactVersion {
  id: string
  file_id: string
  version: number
  size: number
  sha256?: string
  change_note?: string
  source?: string
  created_at?: number
}

export interface AiArtifact {
  file_id: string
  name: string
  artifact_type?: string
  ext?: string
  size?: number
}

export interface AiMessage {
  id: string
  conversation_id?: string
  role: 'assistant' | 'system' | 'tool' | 'user'
  content: string
  reasoning_content?: string
  status?: string
  tool_calls?: AiToolCall[]
  citations?: any[]
  attachments?: AiAttachment[]
  artifacts?: AiArtifact[]
  created_at?: number
  error?: string
  action_pending?: boolean
  action_token?: string
  reasoningOpen?: boolean
  streaming?: boolean
}

export interface AiFileItem {
  id: string
  name: string
  kind: 'artifact' | 'upload' | 'frame' | string
  artifact_type?: string
  ext?: string
  mime?: string
  size?: number
  parse_status?: string
  conversation_id?: string
  task_id?: string
  project_id?: string
  space_id?: string
  version?: number
  created_at?: number
  updated_at?: number
  meta_json?: string
}

export interface AiPreviewTable {
  headers: string[]
  rows: string[][]
  total_rows: number
  truncated?: boolean
}

export interface AiFilePreview {
  id: string
  name: string
  ext: string
  kind: string
  artifact_type: string
  mime: string
  size: number
  parse_status: string
  preview_type: 'html' | 'image' | 'json' | 'markdown' | 'table' | 'text' | 'pdf' | 'video'
  content: string
  truncated: boolean
  table?: AiPreviewTable | null
  url?: string
  version?: number
}

export interface AiTaskStep {
  id?: string
  seq: number
  title: string
  goal?: string
  status: string
  summary?: string
  error_msg?: string
  detail?: Record<string, any>
}

export interface AiTaskItem {
  id: string
  title: string
  goal?: string
  task_type?: string
  status: string
  step_done?: number
  step_total?: number
  result_summary?: string
  error_msg?: string
  conversation_id?: string
  space_id?: number
  project_id?: number
  created_at?: number
  started_at?: number
  finished_at?: number
  duration_ms?: number
}

export interface AiTaskDetail {
  task: AiTaskItem
  steps: AiTaskStep[]
}

export interface AiMcpTool {
  name: string
  description?: string
  inputSchema?: Record<string, any>
}

export interface AiMcpConnector {
  id: string
  name: string
  url: string
  transport: string
  has_headers: boolean
  status: number
  tool_count: number
  tools: AiMcpTool[]
  last_error: string
  last_checked_at: number
  created_at: number
}

export interface AiMcpConnectorTestResult {
  ok: boolean
  tools: AiMcpTool[]
  tool_count: number
  server_info?: Record<string, any>
  error?: string
  connector?: AiMcpConnector | null
}

export interface AiBootstrap {
  user: {
    id?: string
    nickname?: string
    avatar?: string
  }
  settings: Record<string, any>
  agents: AiAgent[]
  models: AiModel[]
  tools: Array<Record<string, any>>
  domains?: AiDomain[]
  connectors?: AiMcpConnector[]
  client?: {
    min_version?: string
    downloads?: Record<string, string> | Array<Record<string, any>>
  }
  ws_url?: string
  member_id?: number
}

export interface AiClientConfig {
  name?: string
  version?: string
  min_version?: string
  downloads?: Record<string, string> | Array<Record<string, any>>
  ws_url?: string
  start_path?: string
  announcement?: string
}

export const AiApi = {
  bootstrap: () => request.get<AiBootstrap>('/ai/workspace/bootstrap'),
  publicConfig: () => request.get<Record<string, any>>('/ai/setting/public'),
  clientConfig: () => request.get<AiClientConfig>('/ai/client/config'),
  ticket: () => request.post<{ ticket: string; expires_in?: number }>('/ai/ws/ticket'),
  conversations: (params?: Record<string, any>) =>
    request.get<{ items: AiConversation[]; total: number }>('/ai/chat/conversations', params || {}),
  messages: (params: Record<string, any>) =>
    request.get<{ items: AiMessage[]; conversation?: AiConversation }>('/ai/chat/messages', params),
  send: (data: Record<string, any>) =>
    request.post<{
      conversation_id: string
      user_message_id: string
      assistant_message_id: string
      stream_id: string
      title?: string
    }>('/ai/chat/send', data),
  stop: (data: Record<string, any>) => request.post('/ai/chat/stop', data),
  renameConversation: (data: { conversation_id: string; title: string }) => request.post('/ai/chat/rename', data),
  pinConversation: (data: { conversation_id: string; pinned?: number }) => request.post('/ai/chat/pin', data),
  removeConversation: (id: string) => request.delete(`/ai/chat/conversation/${id}`),
  agents: () => request.get<{ items?: AiAgent[] } | AiAgent[]>('/ai/agent/list'),
  decide: (data: Record<string, any>) => request.post('/ai/action/decide', data),
  continueChat: (data: Record<string, any>) =>
    request.post<{ assistant_message_id?: string; stream_id?: string }>('/ai/chat/continue', data),
  upload: (file: File, projectId?: string, spaceId?: string) => {
    const fd = new FormData()
    fd.append('file', file)
    if (projectId) fd.append('project_id', String(projectId))
    if (spaceId) fd.append('space_id', String(spaceId))
    return request.upload<AiAttachment>('/ai/file/upload', fd)
  },
  files: (params?: Record<string, any>) =>
    request.get<{ items: AiFileItem[]; total: number }>('/ai/file/list', params || {}),
  filePreview: (id: string) => request.get<AiFilePreview>('/ai/file/preview', { id }),
  fileUpdate: (id: string, content: string) =>
    request.post<{ id: string; name: string; version: number; size: number; content: string }>(
      '/ai/file/update',
      { id, content },
    ),
  fileAnalyze: (id: string) =>
    request.post<{ id: string; name: string; ext: string; summary: string; table?: AiPreviewTable }>(
      '/ai/file/analyze',
      { id },
    ),
  fileReparse: (id: string) => request.post('/ai/file/reparse', { id }),
  fileDelete: (id: string) => request.delete(`/ai/file/delete?id=${encodeURIComponent(id)}`),
  fileDownload: (id: string) =>
    request.get<Blob>(`/ai/file/download/${id}`, {}, { responseType: 'blob' }),
  tasks: (params?: Record<string, any>) =>
    request.get<{ items: AiTaskItem[]; total: number }>('/ai/task/list', params || {}),
  taskCreate: (data: Record<string, any>) =>
    request.post<{ task_id: string; conversation_id: string; stream_id: string }>('/ai/task/create', data),
  taskDetail: (id: string) => request.get<AiTaskDetail>('/ai/task/detail', { id }),
  taskCancel: (id: string) => request.post('/ai/task/cancel', { id }),
  taskDelete: (id: string) => request.post('/ai/task/delete', { id }),
  // 空间
  spaceList: () => request.get<{ items: AiSpace[] }>('/ai/space/list'),
  spaceCreate: (data: Record<string, any>) => request.post<AiSpace>('/ai/space/create', data),
  spaceUpdate: (data: Record<string, any>) => request.post<AiSpace>('/ai/space/update', data),
  spaceDelete: (id: string) => request.post('/ai/space/delete', { id }),
  // 项目
  projectList: (params?: Record<string, any>) =>
    request.get<{ items: AiProject[] }>('/ai/project/list', params || {}),
  projectCreate: (data: Record<string, any>) => request.post<AiProject>('/ai/project/create', data),
  projectUpdate: (data: Record<string, any>) => request.post<AiProject>('/ai/project/update', data),
  projectDelete: (id: string) => request.post('/ai/project/delete', { id }),
  projectMove: (data: Record<string, any>) => request.post<AiProject>('/ai/project/move', data),
  projectDownloadZip: (id: string) =>
    request.get<Blob>(`/ai/project/download/${id}`, {}, { responseType: 'blob' }),
  // 外部 MCP 连接器
  mcpConnectorList: () => request.get<{ items: AiMcpConnector[] }>('/ai/mcp/connector/list'),
  mcpConnectorCreate: (data: Record<string, any>) =>
    request.post<AiMcpConnector>('/ai/mcp/connector/create', data),
  mcpConnectorUpdate: (data: Record<string, any>) =>
    request.post<AiMcpConnector>('/ai/mcp/connector/update', data),
  mcpConnectorDelete: (id: string) => request.post('/ai/mcp/connector/delete', { id }),
  mcpConnectorTest: (data: Record<string, any>) =>
    request.post<AiMcpConnectorTestResult>('/ai/mcp/connector/test', data),
  // 产物历史版本
  fileVersions: (id: string) =>
    request.get<{ items: AiArtifactVersion[]; current_version: number }>('/ai/file/versions', { id }),
  fileVersionPreview: (id: string, versionId: string) =>
    request.get<AiFilePreview>('/ai/file/version/preview', { id, version_id: versionId }),
  fileVersionRollback: (id: string, versionId: string) =>
    request.post<{ file_id: string; version: number }>('/ai/file/version/rollback', { id, version_id: versionId }),
}

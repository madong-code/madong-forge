<script setup lang="ts">
import type { AiMcpConnector, AiMcpConnectorTestResult, AiMcpTool } from '../api'

import { computed, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Check,
  ChevronRight,
  Loader2,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-vue-next'

import { AiApi } from '../api'
import { t } from '../composables/use-i18n'

interface ConnectorForm {
  id: string
  name: string
  url: string
  headers: string
}

const props = withDefaults(defineProps<{
  connectors: AiMcpConnector[]
  manage?: boolean
  selectedIds?: string[]
}>(), {
  manage: false,
})
const emit = defineEmits<{ change: []; 'update:selectedIds': [value: string[]] }>()

function isSelected(id: string) {
  return (props.selectedIds || []).some((x) => String(x) === String(id))
}

function toggleSelected(item: AiMcpConnector) {
  if (props.selectedIds === undefined || Number(item.status) !== 1) return
  const key = String(item.id)
  const current = props.selectedIds.map((x) => String(x))
  const next = current.includes(key) ? current.filter((x) => x !== key) : [...current, key]
  emit('update:selectedIds', next)
}

const form = ref<ConnectorForm | null>(null)
const expandedId = ref('')
const testing = ref(false)
const saving = ref(false)
const probingId = ref('')
const testResult = ref<AiMcpConnectorTestResult | null>(null)
const testTools = ref<AiMcpTool[]>([])

const enabledCount = computed(() => (props.connectors || []).filter((c) => Number(c.status) === 1).length)

function openCreate() {
  form.value = { id: '', name: '', url: '', headers: '' }
  testResult.value = null
  testTools.value = []
}

function openEdit(item: AiMcpConnector) {
  form.value = { id: item.id, name: item.name, url: item.url, headers: '' }
  testResult.value = null
  testTools.value = []
}

function closeForm() {
  form.value = null
  testResult.value = null
  testTools.value = []
}

function parseHeaders(): null | Record<string, string> | undefined {
  const raw = (form.value?.headers || '').trim()
  if (!raw) return undefined
  try {
    const obj = JSON.parse(raw)
    if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
      ElMessage.warning(t('home.connector_headers'))
      return null
    }
    const out: Record<string, string> = {}
    for (const [k, v] of Object.entries(obj)) {
      if (typeof v === 'string' && k.trim()) out[k.trim()] = v.trim()
    }
    return out
  } catch {
    ElMessage.warning(t('home.connector_headers'))
    return null
  }
}

function payload(): null | Record<string, any> {
  const f = form.value
  if (!f) return null
  const name = f.name.trim()
  const url = f.url.trim()
  if (!name || !url) {
    ElMessage.warning(`${t('home.connector_name')} / ${t('home.connector_url')}`)
    return null
  }
  const headers = parseHeaders()
  if (headers === null) return null
  const data: Record<string, any> = { name, url }
  if (f.id) data.id = f.id
  if (headers !== undefined) data.headers = headers
  return data
}

async function onTest() {
  const data = payload()
  if (!data || testing.value) return
  testing.value = true
  testResult.value = null
  testTools.value = []
  try {
    const result: AiMcpConnectorTestResult = await AiApi.mcpConnectorTest(data)
    testResult.value = result
    testTools.value = result?.tools || []
    if (result?.ok) {
      ElMessage.success(t('home.connector_test_ok', { count: Number(result.tool_count || 0) }))
    } else {
      ElMessage.error(`${t('home.connector_test_fail')}：${result?.error || ''}`)
    }
  } catch (error: any) {
    testResult.value = { ok: false, tools: [], tool_count: 0, error: error?.message || error?.msg || '' }
    ElMessage.error(`${t('home.connector_test_fail')}：${testResult.value.error}`)
  } finally {
    testing.value = false
  }
}

async function onSave() {
  const data = payload()
  if (!data || saving.value) return
  saving.value = true
  try {
    const saved = data.id
      ? await AiApi.mcpConnectorUpdate(data)
      : await AiApi.mcpConnectorCreate(data)
    closeForm()
    saving.value = false
    emit('change')
    ElMessage.success(t('home.connector_saved'))
    const id = String(saved?.id || data.id || '')
    if (id) {
      probingId.value = id
      try {
        const result = await AiApi.mcpConnectorTest({ id })
        if (result?.ok) {
          ElMessage.success(t('home.connector_test_ok', { count: Number(result.tool_count || 0) }))
        } else {
          ElMessage.warning(`${t('home.connector_test_fail')}：${result?.error || ''}`)
        }
      } catch (error: any) {
        ElMessage.warning(`${t('home.connector_test_fail')}：${error?.message || error?.msg || ''}`)
      } finally {
        probingId.value = ''
        emit('change')
      }
    }
  } catch (error: any) {
    ElMessage.error(error?.message || error?.msg || t('home.connector_test_fail'))
  } finally {
    saving.value = false
  }
}

async function onToggleStatus(item: AiMcpConnector) {
  try {
    await AiApi.mcpConnectorUpdate({ id: item.id, status: Number(item.status) === 1 ? 0 : 1 })
    emit('change')
  } catch (error: any) {
    ElMessage.error(error?.message || error?.msg || '')
  }
}

async function onDelete(item: AiMcpConnector) {
  try {
    await ElMessageBox.confirm(item.name, t('home.connector_delete'), {
      confirmButtonText: t('home.connector_delete'),
      cancelButtonText: t('home.connector_cancel'),
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await AiApi.mcpConnectorDelete(item.id)
    if (expandedId.value === item.id) expandedId.value = ''
    emit('change')
  } catch (error: any) {
    ElMessage.error(error?.message || error?.msg || '')
  }
}

function toggleExpand(item: AiMcpConnector) {
  expandedId.value = expandedId.value === item.id ? '' : item.id
}
</script>

<template>
  <div class="lk-mcp">
    <div class="lk-mcp-head">
      <div v-if="!props.manage">
        <div class="lk-mcp-title">{{ t('home.connector') }}</div>
        <div class="lk-mcp-sub">{{ t('home.connector_desc') }}</div>
      </div>
      <div v-else class="lk-mcp-sub">{{ t('home.connector_desc') }}</div>
      <button v-if="!form" type="button" class="lk-mcp-add" @click="openCreate">
        <Plus :size="13" />
        <span>{{ t('home.connector_add') }}</span>
      </button>
    </div>

    <div v-if="form" class="lk-mcp-form">
      <div class="lk-mcp-form-head">
        <strong>{{ form.id ? t('home.connector_edit') : t('home.connector_add') }}</strong>
        <button type="button" class="lk-mcp-icon" :title="t('home.connector_cancel')" @click="closeForm">
          <X :size="13" />
        </button>
      </div>
      <label class="lk-mcp-field">
        <span>{{ t('home.connector_name') }}</span>
        <input v-model="form.name" type="text" maxlength="128" />
      </label>
      <label class="lk-mcp-field">
        <span>{{ t('home.connector_url') }}</span>
        <input v-model="form.url" type="text" :placeholder="t('home.connector_url_placeholder')" />
      </label>
      <label class="lk-mcp-field">
        <span>{{ t('home.connector_headers') }}</span>
        <textarea
          v-model="form.headers"
          rows="3"
          :placeholder="t('home.connector_headers_placeholder')"
        ></textarea>
      </label>
      <div class="lk-mcp-actions">
        <button type="button" class="lk-mcp-btn" :disabled="testing || saving" @click="onTest">
          <Loader2 v-if="testing" :size="12" class="lk-mcp-spin" />
          <span>{{ testing ? t('home.connector_testing') : t('home.connector_test') }}</span>
        </button>
        <button type="button" class="lk-mcp-btn primary" :disabled="testing || saving" @click="onSave">
          <Loader2 v-if="saving" :size="12" class="lk-mcp-spin" />
          <span>{{ saving ? t('home.connector_saving') : t('home.connector_save') }}</span>
        </button>
      </div>
      <div v-if="testResult" class="lk-mcp-result" :class="testResult.ok ? 'ok' : 'err'">
        <template v-if="testResult.ok">
          {{ t('home.connector_test_ok', { count: Number(testResult.tool_count || 0) }) }}
          <div v-if="testTools.length > 0" class="lk-mcp-tools">
            <div v-for="tool in testTools" :key="tool.name" class="lk-mcp-tool">
              <span>{{ tool.name }}</span>
              <small v-if="tool.description">{{ tool.description }}</small>
            </div>
          </div>
        </template>
        <template v-else>{{ testResult.error || t('home.connector_test_fail') }}</template>
      </div>
    </div>

    <template v-else>
      <div v-if="connectors.length === 0" class="lk-mcp-empty">{{ t('home.connector_empty') }}</div>
      <div v-for="item in connectors" :key="item.id" class="lk-mcp-item">
        <div class="lk-mcp-item-row" @click="toggleExpand(item)">
          <ChevronRight :size="13" class="lk-mcp-chevron" :class="{ open: expandedId === item.id }" />
          <span class="lk-mcp-dot" :class="Number(item.status) === 1 ? 'on' : 'off'"></span>
          <div class="lk-mcp-item-main">
            <div class="lk-mcp-item-name">{{ item.name }}</div>
            <div class="lk-mcp-item-url" :title="item.url">{{ item.url }}</div>
          </div>
          <button
            v-if="selectedIds !== undefined"
            type="button"
            class="lk-mcp-pick"
            :class="{ active: isSelected(item.id) }"
            :disabled="Number(item.status) !== 1"
            :title="t('home.connector_select')"
            @click.stop="toggleSelected(item)"
          >
            <Check v-if="isSelected(item.id)" :size="11" />
          </button>
          <span v-if="probingId === item.id" class="lk-mcp-probe">{{ t('home.connector_discovering') }}</span>
          <span v-else class="lk-mcp-count">{{ t('home.connector_tool_count', { count: Number(item.tool_count || 0) }) }}</span>
        </div>
        <div v-if="expandedId === item.id" class="lk-mcp-item-detail">
          <div v-if="item.last_error" class="lk-mcp-error">
            {{ t('home.connector_last_error') }}：{{ item.last_error }}
          </div>
          <div v-if="item.tools?.length" class="lk-mcp-tools">
            <div v-for="tool in item.tools" :key="tool.name" class="lk-mcp-tool">
              <span>{{ tool.name }}</span>
              <small v-if="tool.description">{{ tool.description }}</small>
            </div>
          </div>
          <div v-else class="lk-mcp-no-tools">{{ t('home.connector_no_tools') }}</div>
          <div class="lk-mcp-item-actions">
            <button type="button" class="lk-mcp-btn" @click="onToggleStatus(item)">
              <Check v-if="Number(item.status) === 1" :size="12" />
              <span>{{ Number(item.status) === 1 ? t('home.connector_disable') : t('home.connector_enable') }}</span>
            </button>
            <button type="button" class="lk-mcp-btn" @click="openEdit(item)">
              <Pencil :size="12" />
              <span>{{ t('home.connector_edit') }}</span>
            </button>
            <button type="button" class="lk-mcp-btn danger" @click="onDelete(item)">
              <Trash2 :size="12" />
              <span>{{ t('home.connector_delete') }}</span>
            </button>
          </div>
        </div>
      </div>
      <div class="lk-mcp-foot">
        <span>{{ t('home.connector_tip') }}</span>
        <span v-if="enabledCount">{{ t('home.connector_enabled') }} · {{ enabledCount }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.lk-mcp {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.lk-mcp-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  padding: 2px 4px 4px;
}
.lk-mcp-title {
  color: var(--lk-text);
  font-size: 12px;
  font-weight: 600;
}
.lk-mcp-sub,
.lk-mcp-foot {
  color: var(--lk-text-muted);
  font-size: 10px;
  line-height: 1.4;
}
.lk-mcp-foot {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 4px 2px;
  border-top: 1px solid var(--lk-border);
}
.lk-mcp-add,
.lk-mcp-btn,
.lk-mcp-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  flex: none;
  padding: 4px 8px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 11px;
  transition: background-color 0.15s, color 0.15s;
}
.lk-mcp-add:hover,
.lk-mcp-btn:hover,
.lk-mcp-icon:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-mcp-btn:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}
.lk-mcp-btn.primary {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
  color: #fff;
}
.lk-mcp-btn.danger:hover {
  color: var(--el-color-danger);
}
.lk-mcp-icon {
  width: 22px;
  height: 22px;
  padding: 0;
  border: none;
}
.lk-mcp-empty {
  padding: 16px 8px;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
.lk-mcp-form {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 4px;
}
.lk-mcp-form-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: var(--lk-text);
  font-size: 12px;
}
.lk-mcp-field {
  display: flex;
  flex-direction: column;
  gap: 3px;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-mcp-field input,
.lk-mcp-field textarea {
  width: 100%;
  padding: 6px 8px;
  border: 1px solid var(--lk-border);
  border-radius: 7px;
  outline: none;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-family: inherit;
  font-size: 12px;
  resize: vertical;
}
.lk-mcp-field input:focus,
.lk-mcp-field textarea:focus {
  border-color: var(--lk-accent);
}
.lk-mcp-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}
.lk-mcp-result {
  padding: 7px 8px;
  border-radius: 7px;
  font-size: 11px;
  line-height: 1.5;
  word-break: break-all;
}
.lk-mcp-result.ok {
  background: rgb(16 185 129 / 10%);
  color: var(--el-color-success);
}
.lk-mcp-result.err {
  background: rgb(239 68 68 / 10%);
  color: var(--el-color-danger);
}
.lk-mcp-item {
  border: 1px solid var(--lk-border);
  border-radius: 9px;
}
.lk-mcp-item-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 8px;
  cursor: pointer;
}
.lk-mcp-item-row:hover {
  background: var(--lk-surface-alt);
}
.lk-mcp-chevron {
  flex: none;
  color: var(--lk-text-muted);
  transition: transform 0.15s;
}
.lk-mcp-chevron.open {
  transform: rotate(90deg);
}
.lk-mcp-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.lk-mcp-dot.on {
  background: var(--el-color-success);
}
.lk-mcp-dot.off {
  background: var(--lk-text-muted);
}
.lk-mcp-item-main {
  flex: 1;
  min-width: 0;
}
.lk-mcp-item-name {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 12px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-mcp-item-url {
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-mcp-pick {
  display: inline-flex;
  width: 18px;
  height: 18px;
  flex: none;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 1px solid var(--lk-border);
  border-radius: 5px;
  background: var(--lk-surface);
  color: #fff;
  cursor: pointer;
}
.lk-mcp-pick.active {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
}
.lk-mcp-pick:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.lk-mcp-count {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 10px;
}
.lk-mcp-probe {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  color: var(--lk-accent);
  font-size: 10px;
}
.lk-mcp-probe::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentcolor;
  animation: lk-mcp-pulse 1s ease-in-out infinite;
}
@keyframes lk-mcp-pulse {
  50% {
    opacity: 0.25;
  }
}
.lk-mcp-item-detail {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 0 8px 8px 24px;
}
.lk-mcp-error {
  color: var(--el-color-danger);
  font-size: 11px;
  line-height: 1.4;
  word-break: break-all;
}
.lk-mcp-tools {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 150px;
  overflow-y: auto;
}
.lk-mcp-tool {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 4px 6px;
  border-radius: 6px;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-size: 11px;
}
.lk-mcp-tool small {
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-mcp-no-tools {
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-mcp-item-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.lk-mcp-spin {
  animation: lk-mcp-rotate 0.9s linear infinite;
}
@keyframes lk-mcp-rotate {
  to {
    transform: rotate(360deg);
  }
}
</style>

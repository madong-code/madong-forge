<script setup lang="ts">
import type { AiAgent, AiProject, AiTaskItem } from '../../api'
import { computed, ref } from 'vue'
import { ElOption, ElSelect } from 'element-plus'
import {
  ListChecks,
  Loader2,
  Plus,
  RefreshCw,
  Trash2,
  XCircle,
} from 'lucide-vue-next'
import { formatRelativeTime, taskStatusText, taskStatusType } from '../../utils/format'
import { t } from '../../composables/use-i18n'

const props = defineProps<{
  tasks: AiTaskItem[]
  loading: boolean
  taskType: string
  agents: AiAgent[]
  selectedAgentId: string
  projects?: AiProject[]
}>()

const emit = defineEmits<{
  create: [goal: string]
  openConv: [id: string]
  cancel: [id: string]
  remove: [id: string]
  refresh: []
  'update:taskType': [value: string]
  'update:selectedAgentId': [value: string]
}>()

const goal = ref('')
const typeProxy = computed({
  get: () => props.taskType || 'general',
  set: (value: string) => emit('update:taskType', value),
})
const agentProxy = computed({
  get: () => props.selectedAgentId,
  set: (value: string) => emit('update:selectedAgentId', value),
})

const taskTypes = computed(() => [
  { label: t('task.type_general'), value: 'general' },
  { label: t('task.type_research'), value: 'research' },
  { label: t('task.type_writing'), value: 'writing' },
  { label: t('task.type_data'), value: 'data' },
])

// 项目归属仅作展示（卡片标签），任务中心始终显示全部任务
function projectNameOf(task: AiTaskItem): string {
  if (!task.project_id) return ''
  const project = props.projects?.find((p) => String(p.id) === String(task.project_id))
  return project?.name || ''
}

function taskTypeLabelOf(task: AiTaskItem): string {
  return taskTypes.value.find((item) => item.value === (task.task_type || 'general'))?.label || task.task_type || t('task.type_general')
}

function isTaskActive(status?: string): boolean {
  return ['queued', 'planning', 'running'].includes(String(status || ''))
}

function progressPct(task: AiTaskItem): number {
  const total = Math.max(1, task.step_total || 0)
  return Math.min(100, Math.round(((task.step_done || 0) / total) * 100))
}

function openCard(task: AiTaskItem) {
  if (task.conversation_id) emit('openConv', String(task.conversation_id))
}

function submit() {
  const text = goal.value.trim()
  if (text.length < 10) return
  emit('create', text)
  goal.value = ''
}
</script>

<template>
  <div class="lk-tasks">
    <div class="lk-tasks-inner">
      <div class="lk-tasks-head">
        <div>
          <h2 class="lk-tasks-title">{{ t('task.center') }}</h2>
          <p class="lk-tasks-sub">{{ t('task.sub') }}</p>
        </div>
        <button type="button" class="lk-btn" @click="emit('refresh')">
          <RefreshCw :size="14" :class="{ 'lk-spin': props.loading }" />
          {{ t('common.refresh') }}
        </button>
      </div>

      <div class="lk-task-create">
        <div class="lk-task-create-head">
          <span class="lk-task-create-icon"><Plus :size="16" /></span>
          <div>
            <strong>{{ t('task.create_title') }}</strong>
            <span>{{ t('task.create_hint') }}</span>
          </div>
        </div>
        <textarea
          v-model="goal"
          class="lk-task-textarea"
          rows="3"
          :placeholder="t('task.goal_long_placeholder')"
          @keydown.ctrl.enter.prevent="submit"
        />
        <div class="lk-task-create-bar">
          <ElSelect v-model="typeProxy" size="small" class="lk-task-select">
            <ElOption v-for="item in taskTypes" :key="item.value" :label="item.label" :value="item.value" />
          </ElSelect>
          <ElSelect v-model="agentProxy" size="small" class="lk-task-select" :placeholder="t('task.default_expert')">
            <ElOption :label="t('task.default_expert')" value="" />
            <ElOption v-for="a in props.agents" :key="a.id" :label="a.name" :value="String(a.id)" />
          </ElSelect>
          <span class="lk-task-hint">{{ t('task.submit_hint') }}</span>
          <button type="button" class="lk-btn primary" :disabled="goal.trim().length < 10" @click="submit">
            <ListChecks :size="14" />
            {{ t('task.start') }}
          </button>
        </div>
      </div>

      <div class="lk-task-cards-head">
        <span>{{ t('task.list') }}</span>
        <em>{{ props.tasks.length }}</em>
      </div>
      <div v-if="props.loading && !props.tasks.length" class="lk-task-empty">{{ t('common.loading') }}</div>
      <div v-else-if="!props.tasks.length" class="lk-task-empty">
        <span class="lk-task-empty-icon"><ListChecks :size="22" /></span>
        <strong>{{ t('task.no_tasks') }}</strong>
        <p>{{ t('task.empty_hint') }}</p>
      </div>
      <div v-else class="lk-task-cards">
        <div
          v-for="task in props.tasks"
          :key="task.id"
          class="lk-task-card"
          role="button"
          tabindex="0"
          @click="openCard(task)"
          @keydown.enter.prevent="openCard(task)"
        >
          <div class="lk-task-card-top">
            <span class="lk-task-badge" :class="taskStatusType(task.status)">
              <Loader2 v-if="isTaskActive(task.status)" :size="10" class="lk-spin" />
              {{ taskStatusText(task.status) }}
            </span>
            <span class="lk-task-card-actions">
              <button
                v-if="isTaskActive(task.status)"
                type="button"
                class="lk-card-icon-btn"
                :title="t('task.cancel')"
                @click.stop="emit('cancel', String(task.id))"
              >
                <XCircle :size="14" />
              </button>
              <button
                v-else
                type="button"
                class="lk-card-icon-btn danger"
                :title="t('task.delete')"
                @click.stop="emit('remove', String(task.id))"
              >
                <Trash2 :size="14" />
              </button>
            </span>
          </div>
          <div class="lk-task-card-title" :title="task.title">
            {{ task.title || t('task.unnamed') }}
          </div>
          <div v-if="task.step_total" class="lk-task-card-progress">
            <div class="lk-progress-bar">
              <span :style="{ width: `${progressPct(task)}%` }" />
            </div>
            <em>{{ t('task.step_unit', { done: task.step_done || 0, total: task.step_total }) }}</em>
          </div>
          <div class="lk-task-card-meta">
            <span>{{ taskTypeLabelOf(task) }}</span>
            <span v-if="projectNameOf(task)" class="lk-task-meta-project">{{ projectNameOf(task) }}</span>
            <time>{{ formatRelativeTime(task.created_at) }}</time>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lk-tasks {
  height: 100%;
  overflow-y: auto;
}
.lk-tasks-inner {
  width: 100%;
  max-width: 1120px;
  margin: 0 auto;
  padding: 24px 28px 40px;
  box-sizing: border-box;
}
.lk-tasks-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.lk-tasks-title {
  margin: 0;
  color: var(--lk-text);
  font-size: 20px;
  font-weight: 700;
}
.lk-tasks-sub {
  margin: 4px 0 0;
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 32px;
  padding: 0 11px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
}
.lk-btn:hover:not(:disabled) {
  border-color: rgb(99 102 241 / 35%);
  color: var(--lk-accent);
}
.lk-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}
.lk-btn.primary {
  border-color: var(--lk-accent);
  background: var(--lk-accent);
  color: #fff;
}
.lk-task-create {
  padding: 14px 16px;
  margin-bottom: 18px;
  border: 1px solid var(--lk-border);
  border-radius: 14px;
  background: var(--lk-surface);
}
.lk-task-create-head {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-bottom: 10px;
}
.lk-task-create-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-task-create-head strong {
  display: block;
  color: var(--lk-text);
  font-size: 13px;
}
.lk-task-create-head span {
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-task-textarea {
  display: block;
  width: 100%;
  padding: 10px 12px;
  border: 1px solid var(--lk-border);
  border-radius: 10px;
  outline: none;
  background: var(--lk-surface-alt);
  color: var(--lk-text);
  font-family: inherit;
  font-size: 13px;
  line-height: 1.6;
  resize: vertical;
  box-sizing: border-box;
}
.lk-task-textarea:focus {
  border-color: var(--lk-accent);
  background: var(--lk-surface);
}
.lk-task-create-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
}
.lk-task-select {
  width: 130px;
}
.lk-task-select :deep(.el-select__wrapper) {
  min-height: 32px;
  border-radius: 8px;
  font-size: 12px;
}
.lk-task-hint {
  margin-left: auto;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-task-cards-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 2px 10px;
  color: var(--lk-text-muted);
  font-size: 12px;
  font-weight: 600;
}
.lk-task-cards-head em {
  padding: 0 7px;
  border-radius: 999px;
  background: var(--lk-surface-alt);
  font-style: normal;
  font-weight: 500;
}
.lk-task-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 10px;
  border: 1px dashed var(--lk-border);
  border-radius: 14px;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
.lk-task-empty strong {
  color: var(--lk-text);
  font-size: 14px;
}
.lk-task-empty p {
  margin: 0;
}
.lk-task-empty-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 46px;
  height: 46px;
  border-radius: 13px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-task-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
  gap: 12px;
  align-items: start;
}
.lk-task-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding: 13px 14px;
  border: 1px solid var(--lk-border);
  border-radius: 14px;
  background: var(--lk-surface);
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
}
.lk-task-card:hover {
  border-color: rgb(99 102 241 / 40%);
  box-shadow: 0 6px 18px rgb(99 102 241 / 12%);
  transform: translateY(-1px);
}
.lk-task-card:focus-visible {
  outline: 2px solid rgb(99 102 241 / 45%);
  outline-offset: 1px;
}
.lk-task-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.lk-task-card-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  opacity: 0;
  transition: opacity 0.15s;
}
.lk-task-card:hover .lk-task-card-actions,
.lk-task-card:focus-within .lk-task-card-actions {
  opacity: 1;
}
.lk-card-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 7px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-card-icon-btn:hover {
  background: rgb(99 102 241 / 12%);
  color: var(--lk-accent);
}
.lk-card-icon-btn.danger:hover {
  background: rgb(239 68 68 / 12%);
  color: #dc2626;
}
.lk-task-card-title {
  display: -webkit-box;
  overflow: hidden;
  color: var(--lk-text);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.55;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  word-break: break-all;
}
.lk-task-card-progress {
  display: flex;
  align-items: center;
  gap: 8px;
}
.lk-task-card-progress em {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 10px;
  font-style: normal;
  white-space: nowrap;
}
.lk-progress-bar {
  flex: 1;
  height: 5px;
  border-radius: 6px;
  background: var(--lk-surface-alt);
  overflow: hidden;
}
.lk-progress-bar span {
  display: block;
  height: 100%;
  border-radius: 6px;
  background: linear-gradient(90deg, #6366f1, #8b5cf6);
  transition: width 0.3s;
}
.lk-task-card-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--lk-text-muted);
  font-size: 10px;
}
.lk-task-card-meta time {
  margin-left: auto;
  white-space: nowrap;
}
.lk-task-meta-project {
  flex: none;
  max-width: 88px;
  overflow: hidden;
  padding: 1px 6px;
  border-radius: 5px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-task-badge {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 3px;
  padding: 2px 7px;
  border-radius: 999px;
  font-size: 10px;
  white-space: nowrap;
}
.lk-task-badge.info {
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
}
.lk-task-badge.primary {
  background: rgb(99 102 241 / 12%);
  color: var(--lk-accent);
}
.lk-task-badge.success {
  background: rgb(16 185 129 / 12%);
  color: #059669;
}
.lk-task-badge.warning {
  background: rgb(245 158 11 / 14%);
  color: #b45309;
}
.lk-task-badge.danger {
  background: rgb(239 68 68 / 12%);
  color: #dc2626;
}
@media (max-width: 720px) {
  .lk-tasks-inner {
    padding: 16px 14px 30px;
  }
}
</style>

<script setup lang="ts">
import type { AiProject, AiSpace } from '../../api'
import { computed, ref, watch } from 'vue'
import { ElMessageBox, ElPagination } from 'element-plus'
import {
  Box,
  Bot,
  Code2,
  FolderGit2,
  FolderOpen,
  Grid2x2,
  LayoutGrid,
  List,
  Mic,
  Palette,
  PenTool,
  Plus,
  Search,
  Share2,
  Sparkles,
  Trash2,
} from 'lucide-vue-next'
import { formatRelativeTime } from '../../utils/format'
import { useI18n } from '../../composables/use-i18n'

const props = defineProps<{
  projects: AiProject[]
  spaces: AiSpace[]
  loading?: boolean
}>()

const emit = defineEmits<{
  'open-project': [id: string]
  'create-project': [name: string, spaceId: string, category: string, description: string]
  'rename-project': [project: AiProject]
  'remove-project': [project: AiProject]
  'move-project': [project: AiProject, spaceId: string]
}>()

const { t } = useI18n()

const CATEGORIES = [
  { key: 'all', labelKey: 'project.all', icon: LayoutGrid },
  { key: 'project', labelKey: 'project.recent_projects', icon: FolderGit2 },
  { key: 'workspace', labelKey: 'project.workspace', icon: FolderOpen },
  { key: 'shared', labelKey: 'project.shared', icon: Share2 },
  { key: 'app', labelKey: 'project.app', icon: Code2 },
  { key: 'agent', labelKey: 'project.agent', icon: Bot },
  { key: 'skill', labelKey: 'project.skill', icon: Sparkles },
  { key: 'recording', labelKey: 'project.recording', icon: Mic },
  { key: 'canvas', labelKey: 'project.canvas', icon: Palette },
  { key: 'research', labelKey: 'project.research', icon: PenTool },
] as const

const category = ref<string>('all')
const keyword = ref('')
const sort = ref<'recent' | 'name'>('recent')
const viewMode = ref<'grid' | 'list'>('grid')
const PAGE_SIZE = 24
const page = ref(1)

function categoryLabel(key: string): string {
  const found = CATEGORIES.find((c) => c.key === key)
  return found ? t(found.labelKey) : t(key)
}

function countOf(key: string): number {
  if (key === 'all') return props.projects.length
  return props.projects.filter((p) => String(p.category || 'project') === key).length
}

/** 空分类隐藏（保留 all / project 始终可达） */
const visibleCategories = computed(() =>
  CATEGORIES.filter((c) => c.key === 'all' || c.key === 'project' || countOf(c.key) > 0),
)

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return props.projects
    .filter((p) => category.value === 'all' || String(p.category || 'project') === category.value)
    .filter((p) => !kw || String(p.name || '').toLowerCase().includes(kw) || String(p.description || '').toLowerCase().includes(kw))
    .sort((a, b) => sort.value === 'name'
      ? String(a.name || '').localeCompare(String(b.name || ''))
      : Number(b.last_active_at || b.created_at || 0) - Number(a.last_active_at || a.created_at || 0))
})
const paged = computed(() => filtered.value.slice((page.value - 1) * PAGE_SIZE, page.value * PAGE_SIZE))
watch([keyword, category, sort], () => { page.value = 1 })

async function promptCreate() {
  try {
    const { value } = await ElMessageBox.prompt(t('project.create_prompt'), t('project.new_project'), {
      confirmButtonText: t('common.create'),
      cancelButtonText: t('common.cancel'),
      inputValidator: (v: string) => (String(v || '').trim() ? true : t('project.create_prompt')),
    })
    const name = String(value || '').trim()
    if (!name) return
    const cat = category.value !== 'all' ? category.value : 'project'
    emit('create-project', name, '', cat, '')
  } catch {
    // 取消
  }
}

function onRemove(project: AiProject) {
  emit('remove-project', project)
}

function onMove(project: AiProject) {
  emit('move-project', project, '0')
}
</script>

<template>
  <div class="lk-pm">
    <header class="lk-pm-head">
      <div class="lk-pm-title">
        <FolderGit2 :size="18" />
        <h2>{{ t('project.manager') }}</h2>
        <span class="lk-pm-count">{{ t('common.total', { count: props.projects.length }) }}</span>
      </div>
      <button type="button" class="lk-pm-primary" @click="promptCreate">
        <Plus :size="14" />
        {{ t('project.new_project') }}
      </button>
    </header>

    <div class="lk-pm-body">
      <section class="lk-pm-main">
        <div class="lk-pm-toolbar">
          <div class="lk-pm-search">
            <Search :size="14" />
            <input v-model="keyword" type="text" :placeholder="t('project.search_placeholder')">
          </div>
          <select v-model="category" class="lk-pm-select" :aria-label="t('project.category')">
            <option v-for="c in visibleCategories" :key="c.key" :value="c.key">{{ categoryLabel(c.key) }}</option>
          </select>
          <select v-model="sort" class="lk-pm-select" :aria-label="t('common.sort')">
            <option value="recent">{{ t('project.sort_recent') }}</option>
            <option value="name">{{ t('project.sort_name') }}</option>
          </select>
          <div class="lk-pm-view-switch">
            <button type="button" :class="{ active: viewMode === 'grid' }" :title="t('project.grid_view')" @click="viewMode = 'grid'">
              <Grid2x2 :size="14" />
            </button>
            <button type="button" :class="{ active: viewMode === 'list' }" :title="t('project.list_view')" @click="viewMode = 'list'">
              <List :size="14" />
            </button>
          </div>
        </div>

        <div v-if="loading" class="lk-pm-state">{{ t('common.loading') }}</div>
        <div v-else-if="!filtered.length" class="lk-pm-state">
          <Box :size="30" />
          <strong>{{ t('project.empty') }}</strong>
          <p>{{ t('project.empty_hint') }}</p>
          <button type="button" class="lk-pm-primary" @click="promptCreate">
            <Plus :size="14" /> {{ t('project.new_project') }}
          </button>
        </div>

        <div v-else class="lk-pm-items" :class="viewMode">
          <article
            v-for="p in paged"
            :key="p.id"
            class="lk-pm-card"
            :title="t('project.open_workspace')"
            @click="emit('open-project', String(p.id))"
          >
            <div class="lk-pm-card-top">
              <span class="lk-pm-card-icon"><FolderGit2 :size="17" /></span>
              <span class="lk-pm-card-badge">{{ categoryLabel(String(p.category || 'project')) }}</span>
              <span class="lk-pm-card-ops" @click.stop>
                <button type="button" :title="t('common.rename')" @click="emit('rename-project', p)">
                  <PenTool :size="12" />
                </button>
                <button type="button" :title="t('project.move')" @click="onMove(p)">
                  <FolderOpen :size="12" />
                </button>
                <button type="button" :title="t('common.delete')" @click="onRemove(p)">
                  <Trash2 :size="12" />
                </button>
              </span>
            </div>
            <h3 :title="p.name">{{ p.name }}</h3>
            <p class="lk-pm-desc">{{ p.description || '—' }}</p>
            <div class="lk-pm-meta">
              <span>{{ t('project.file_count', { count: Number(p.file_count || 0) }) }}</span>
              <span>{{ t('project.conversation_count', { count: Number(p.conversation_count || 0) }) }}</span>
              <time>{{ formatRelativeTime(p.last_active_at || p.created_at) }}</time>
            </div>
          </article>
        </div>

        <div v-if="filtered.length > PAGE_SIZE" class="lk-pm-pager">
          <ElPagination
            :current-page="page"
            :page-size="PAGE_SIZE"
            :total="filtered.length"
            background
            layout="total, prev, pager, next"
            @current-change="page = $event"
          />
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.lk-pm {
  display: flex;
  height: 100%;
  min-height: 0;
  flex-direction: column;
  padding: 20px 24px;
  box-sizing: border-box;
  gap: 16px;
}
.lk-pm-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.lk-pm-title {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--lk-text);
}
.lk-pm-title h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}
.lk-pm-count {
  color: var(--lk-text-muted);
  font-size: 12px;
}
.lk-pm-primary {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border: none;
  border-radius: 8px;
  background: var(--lk-accent, #6366f1);
  color: #fff;
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 600;
}
.lk-pm-primary:hover { filter: brightness(1.08); }
.lk-pm-body {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
}
.lk-pm-main { display: flex; min-width: 0; min-height: 0; flex: 1; flex-direction: column; gap: 14px; }
.lk-pm-pager { display: flex; justify-content: flex-end; padding-top: 4px; }
.lk-pm-toolbar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.lk-pm-search {
  display: flex;
  min-width: 200px;
  flex: 1;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-muted);
}
.lk-pm-search input {
  width: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--lk-text);
  font-size: 12.5px;
}
.lk-pm-select {
  height: 32px;
  padding: 0 8px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  font-size: 12px;
}
.lk-pm-view-switch { display: inline-flex; padding: 2px; border-radius: 8px; background: var(--lk-surface-alt); }
.lk-pm-view-switch button {
  display: inline-flex;
  width: 28px;
  height: 26px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-pm-view-switch button.active { background: var(--lk-surface); color: var(--lk-accent, #6366f1); }
.lk-pm-state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--lk-text-muted);
  font-size: 13px;
}
.lk-pm-state strong { color: var(--lk-text-soft); font-size: 15px; }
.lk-pm-state p { margin: 0 0 8px; font-size: 12px; }
.lk-pm-items { overflow-y: auto; min-height: 0; flex: 1; }
.lk-pm-items.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 12px; align-content: start; }
.lk-pm-items.list { display: flex; flex-direction: column; gap: 8px; }
.lk-pm-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  cursor: pointer;
  transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
}
.lk-pm-card:hover { border-color: rgb(99 102 241 / 45%); box-shadow: 0 6px 18px rgb(15 23 42 / 8%); transform: translateY(-1px); }
.lk-pm-card h3 { margin: 0; overflow: hidden; color: var(--lk-text); font-size: 14px; text-overflow: ellipsis; white-space: nowrap; }
.lk-pm-desc { margin: 0; overflow: hidden; color: var(--lk-text-muted); font-size: 11.5px; text-overflow: ellipsis; white-space: nowrap; }
.lk-pm-card-top { display: flex; align-items: center; gap: 8px; }
.lk-pm-card-icon { display: inline-flex; color: var(--lk-accent, #6366f1); }
.lk-pm-card-badge {
  padding: 2px 7px;
  border-radius: 6px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent, #6366f1);
  font-size: 10px;
}
.lk-pm-card-ops { display: none; margin-left: auto; gap: 2px; }
.lk-pm-card:hover .lk-pm-card-ops { display: inline-flex; }
.lk-pm-card-ops button {
  display: inline-flex;
  width: 22px;
  height: 22px;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-pm-card-ops button:hover { background: var(--lk-surface-alt); color: var(--lk-accent, #6366f1); }
.lk-pm-meta { display: flex; align-items: center; gap: 10px; color: var(--lk-text-muted); font-size: 10.5px; }
.lk-pm-meta time { margin-left: auto; }
.lk-pm-items.list .lk-pm-card { flex-direction: row; align-items: center; }
.lk-pm-items.list .lk-pm-card h3 { width: 180px; flex: none; }
.lk-pm-items.list .lk-pm-desc { flex: 1; }
.lk-pm-items.list .lk-pm-meta { flex: none; }
@media (max-width: 960px) {
  .lk-pm { padding: 14px; }
}
</style>

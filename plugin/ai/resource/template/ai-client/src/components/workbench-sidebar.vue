<script setup lang="ts">
import type { Component } from 'vue'
import type { AiConversation, AiProject } from '../api'
import type { SidebarMode } from '../stores/appearance'
import type { WorkbenchMenuItem } from '../data/workbench'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  CheckCheck,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  FolderOpen,
  LayoutGrid,
  ListChecks,
  MessageSquare,
  LogIn,
  LogOut,
  Palette,
  PanelLeftClose,
  PanelLeftOpen,
  PenLine,
  PlugZap,
  Plus,
  RotateCw,
  Search,
  Sparkles,
  SquarePen,
  Trash2,
  UserRound,
  X,
} from 'lucide-vue-next'
import { iconOf } from '../data/workbench'
import { brand } from '../stores/brand'
import { formatRelativeTime } from '../utils/format'
import { pickI18n, useI18n } from '../composables/use-i18n'

const props = defineProps<{
  mode: SidebarMode
  collapseTarget: 'collapsed' | 'hidden'
  mobileOpen: boolean
  userName: string
  userAvatar?: string
  guest?: boolean
  view: string
  modeKey: string
  connectorsTab?: string
  menus: WorkbenchMenuItem[]
  conversations: AiConversation[]
  currentConvId: string
  loading: boolean
  keyword: string
  projects: AiProject[]
  currentProjectId: string
  connectorCount?: number
}>()

const emit = defineEmits<{
  'set-mode': [mode: SidebarMode]
  'close-mobile': []
  home: []
  'select-mode': [key: string]
  'menu-action': [item: WorkbenchMenuItem]
  'select-conv': [id: string]
  'rename-conv': [conv: AiConversation]
  'remove-conv': [conv: AiConversation]
  'pin-conv': [conv: AiConversation]
  'update:keyword': [value: string]
  'refresh-conv': []
  'batch-remove-conv': [ids: string[]]
  'select-project': [id: string]
  'open-project': [id: string]
  'open-project-manager': []
  'rename-project': [project: AiProject]
  'remove-project': [project: AiProject]
  'open-profile': []
  'open-appearance': []
  'open-connectors': [tab?: 'experts' | 'skills' | 'connectors']
  logout: []
  login: []
}>()

const { t } = useI18n()
const searchOpen = ref(false)
const userMenuOpen = ref(false)
const historyTab = ref<'recent' | 'project'>('recent')

const footRef = ref<HTMLElement | null>(null)
const collapsed = computed(() => props.mode === 'collapsed')

// 项目目录展开状态：当前项目默认展开，可直接看到其下的会话
const expandedProjects = ref(new Set<string>())
watch(
  () => props.currentProjectId,
  (id) => {
    if (id && !expandedProjects.value.has(String(id))) {
      const set = new Set(expandedProjects.value)
      set.add(String(id))
      expandedProjects.value = set
    }
  },
  { immediate: true },
)
function toggleProjectExpand(id: string) {
  const key = String(id)
  const set = new Set(expandedProjects.value)
  if (set.has(key)) set.delete(key)
  else set.add(key)
  expandedProjects.value = set
}
function conversationsOf(projectId: string) {
  return props.conversations.filter((c) => String(c.project_id || '') === String(projectId))
}
// 首次拿到项目与会话后自动展开有会话的项目，用户后续手动折叠不再被覆盖
const treeReady = ref(false)
watch(
  () => [props.projects.length, props.conversations.length],
  () => {
    if (treeReady.value || !props.projects.length || !props.conversations.length) return
    treeReady.value = true
    const set = new Set(expandedProjects.value)
    for (const p of props.projects) {
      if (conversationsOf(String(p.id)).length) set.add(String(p.id))
    }
    expandedProjects.value = set
  },
  { immediate: true },
)

// 项目右键菜单
const projectMenu = ref<{ x: number; y: number; project: AiProject } | null>(null)
function openProjectMenu(event: MouseEvent, project: AiProject) {
  const menuWidth = 176
  const menuHeight = 112
  projectMenu.value = {
    x: Math.min(event.clientX, window.innerWidth - menuWidth - 8),
    y: Math.min(event.clientY, window.innerHeight - menuHeight - 8),
    project,
  }
}
function onProjectMenuAction(action: 'open' | 'rename' | 'remove') {
  const menu = projectMenu.value
  projectMenu.value = null
  if (!menu) return
  if (action === 'open') emit('open-project', String(menu.project.id))
  else if (action === 'rename') emit('rename-project', menu.project)
  else emit('remove-project', menu.project)
}

// 上半段导航始终来自后端元数据数组，超出高度时纵向滚动
const navItems = computed(() => props.menus || [])

function onDocumentClick(event: MouseEvent) {
  const target = event.target as Node | null
  if (projectMenu.value) projectMenu.value = null
  if (userMenuOpen.value && target && footRef.value && !footRef.value.contains(target)) {
    userMenuOpen.value = false
  }
}
function onEscape(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    projectMenu.value = null
    userMenuOpen.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onEscape)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onEscape)
})

function onUserMenuAction(action: 'open-profile' | 'open-appearance' | 'logout' | 'login') {
  userMenuOpen.value = false
  if (action === 'open-profile') emit('open-profile')
  else if (action === 'open-appearance') emit('open-appearance')
  else if (action === 'login') emit('login')
  else emit('logout')
}

function menuIcon(item: WorkbenchMenuItem): Component {
  return iconOf(item.icon)
}

function menuLabel(item: WorkbenchMenuItem): string {
  return pickI18n(item.label_i18n, item.label)
}

function onMenuClick(item: WorkbenchMenuItem) {
  emit('menu-action', item)
}

// 最近列表默认只显示 5 条，超出由「更多」展开；搜索或批量管理时显示全部
const recentLimit = 5
const recentExpanded = ref(false)
const batchMode = ref(false)
const selectedConvIds = ref(new Set<string>())
const visibleRecentConversations = computed(() =>
  recentExpanded.value || batchMode.value || props.keyword.trim()
    ? props.conversations
    : props.conversations.slice(0, recentLimit),
)
const isAllSelected = computed(
  () => props.conversations.length > 0 && props.conversations.every((c) => selectedConvIds.value.has(String(c.id))),
)

function exitBatchMode() {
  batchMode.value = false
  recentExpanded.value = false
  selectedConvIds.value = new Set()
}
function toggleBatchMode() {
  if (batchMode.value) {
    exitBatchMode()
    return
  }
  batchMode.value = true
  recentExpanded.value = true
  selectedConvIds.value = new Set()
}
function toggleConvSelect(id: string) {
  const key = String(id)
  const next = new Set(selectedConvIds.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  selectedConvIds.value = next
}
function toggleSelectAll() {
  selectedConvIds.value = isAllSelected.value
    ? new Set()
    : new Set(props.conversations.map((c) => String(c.id)))
}
function confirmBatchDelete() {
  if (!selectedConvIds.value.size) return
  emit('batch-remove-conv', [...selectedConvIds.value])
  exitBatchMode()
}

function onHistoryTab(tab: 'recent' | 'project') {
  historyTab.value = tab
  if (tab !== 'recent') exitBatchMode()
}

function toggleSearch() {
  searchOpen.value = !searchOpen.value
  if (!searchOpen.value) emit('update:keyword', '')
}

function openConv(id: string) {
  emit('select-conv', id)
  emit('close-mobile')
}

function onToolbarPlus() {
  if (historyTab.value === 'project') emit('open-project-manager')
  else emit('home')
}

function projectNameOf(conv: AiConversation): string {
  if (!conv.project_id) return ''
  const project = props.projects.find((p) => String(p.id) === String(conv.project_id))
  return project?.name || ''
}
</script>

<template>
  <aside class="lk-sidebar" :class="{ collapsed: collapsed, 'mobile-open': props.mobileOpen }">
    <div class="lk-sidebar-head" :class="{ 'is-collapsed': collapsed }">
      <button v-if="!collapsed" type="button" class="lk-brand" :title="t('menu.back_home')" @click="emit('home')">
        <span class="lk-brand-mark">
          <img v-if="brand.logo" class="lk-brand-logo-img" :src="brand.logo" alt="" />
          <Sparkles v-else :size="17" />
        </span>
        <span class="lk-brand-text">
          <strong>{{ brand.name }}</strong>
          <em>{{ brand.subtitle }}</em>
        </span>
      </button>
      <template v-if="!collapsed">
        <button
          type="button"
          class="lk-collapse-btn"
          :title="collapseTarget === 'hidden' ? t('menu.collapse_sidebar') : t('menu.collapse_icons')"
          @click="emit('set-mode', collapseTarget)"
        >
          <PanelLeftClose :size="16" />
        </button>
        <button type="button" class="lk-mobile-close" :title="t('common.close')" @click="emit('close-mobile')">
          <X :size="16" />
        </button>
      </template>
      <button
        v-else
        type="button"
        class="lk-collapsed-logo"
        :title="t('menu.expand_sidebar')"
        @click="emit('set-mode', 'expanded')"
      >
        <span class="lk-collapsed-logo-mark">
          <img v-if="brand.logo" class="lk-brand-logo-img" :src="brand.logo" alt="" />
          <Sparkles v-else :size="17" />
        </span>
        <span class="lk-collapsed-logo-expand"><PanelLeftOpen :size="17" /></span>
      </button>
    </div>

    <div class="lk-sidebar-scroll">
      <div class="lk-sidebar-top">
      <div class="lk-nav-wrap">
        <nav class="lk-nav">
          <button
            v-for="item in navItems"
            :key="item.key"
            type="button"
            class="lk-nav-item"
            :class="{
              active: item.action === 'new-chat'
                ? (props.view === 'home' && props.modeKey === 'general')
                : item.view
                  ? props.view === item.view
                  : (props.view === 'home' && props.modeKey === item.key),
            }"
            :title="collapsed ? menuLabel(item) : undefined"
            @click="onMenuClick(item)"
          >
            <component :is="menuIcon(item)" :size="16" />
            <span v-if="!collapsed">{{ menuLabel(item) }}</span>
          </button>
        </nav>
      </div>

      <div v-if="!collapsed" class="lk-connector-section">
        <button
          type="button"
          class="lk-nav-item"
          :class="{ active: props.view === 'connectors' && props.connectorsTab === 'experts' }"
          :title="t('home.experts')"
          @click="emit('open-connectors', 'experts')"
        >
          <UserRound :size="16" />
          <span>{{ t('home.experts') }}</span>
        </button>
        <button
          type="button"
          class="lk-nav-item"
          :class="{ active: props.view === 'connectors' && props.connectorsTab === 'skills' }"
          :title="t('home.skills')"
          @click="emit('open-connectors', 'skills')"
        >
          <Sparkles :size="16" />
          <span>{{ t('home.skills') }}</span>
        </button>
        <button
          type="button"
          class="lk-nav-item"
          :class="{ active: props.view === 'connectors' && props.connectorsTab === 'connectors' }"
          :title="t('home.connector_manage')"
          @click="emit('open-connectors', 'connectors')"
        >
          <PlugZap :size="16" />
          <span>{{ t('home.connector') }}</span>
          <span v-if="Number(props.connectorCount || 0) > 0" class="lk-connector-badge">
            {{ props.connectorCount }}
          </span>
        </button>
      </div>
      </div>

      <div v-if="!collapsed" class="lk-history">
        <div class="lk-history-tabs">
          <div class="lk-history-segment">
            <button type="button" :class="{ active: historyTab === 'recent' }" @click="onHistoryTab('recent')">
              {{ t('common.recent') }}
            </button>
            <button type="button" :class="{ active: historyTab === 'project' }" @click="onHistoryTab('project')">
              {{ t('menu.project') }}
            </button>
          </div>
          <button
            type="button"
            class="lk-history-cal"
            :title="t('project.manager')"
            @click="emit('open-project-manager')"
          >
            <LayoutGrid :size="15" />
          </button>
        </div>

        <div class="lk-history-toolbar" :class="{ 'is-batch': batchMode }">
          <template v-if="batchMode">
            <span>{{ t('menu.batch_selected', { n: selectedConvIds.size, total: props.conversations.length }) }}</span>
            <div class="lk-history-tools">
              <button
                type="button"
                :title="isAllSelected ? t('menu.deselect_all') : t('menu.select_all')"
                @click="toggleSelectAll"
              >
                <CheckCheck :size="14" />
              </button>
              <button type="button" :title="t('common.cancel')" @click="exitBatchMode">
                <X :size="14" />
              </button>
              <button
                type="button"
                class="danger"
                :disabled="!selectedConvIds.size"
                :title="t('menu.batch_delete')"
                @click="confirmBatchDelete"
              >
                <Trash2 :size="14" />
              </button>
            </div>
          </template>
          <template v-else>
            <span>{{ historyTab === 'project' ? t('project.recent_projects') : t('menu.sorted_recent') }}</span>
            <div class="lk-history-tools">
              <button
                v-if="historyTab === 'recent'"
                type="button"
                :title="t('menu.batch_manage')"
                @click="toggleBatchMode"
              >
                <ListChecks :size="14" />
              </button>
              <button
                v-if="historyTab === 'recent'"
                type="button"
                :title="t('menu.search_sessions')"
                :class="{ active: searchOpen }"
                @click="toggleSearch"
              >
                <Search :size="14" />
              </button>
              <button type="button" :title="t('menu.refresh_list')" @click="emit('refresh-conv')">
                <RotateCw :size="14" />
              </button>
              <button
                type="button"
                :title="historyTab === 'project' ? t('project.manager') : t('common.new_chat')"
                @click="onToolbarPlus"
              >
                <Plus :size="14" />
              </button>
            </div>
          </template>
        </div>

        <div v-if="searchOpen" class="lk-history-search">
          <input
            :value="props.keyword"
            type="text"
            :placeholder="t('menu.search_sessions')"
            @input="emit('update:keyword', ($event.target as HTMLInputElement).value)"
          >
        </div>

        <div class="lk-history-list">
          <template v-if="historyTab === 'recent'">
            <div v-if="props.loading && !props.conversations.length" class="lk-history-empty">{{ t('common.loading') }}</div>
            <div v-else-if="!props.conversations.length" class="lk-history-empty">
              {{ props.keyword ? t('menu.no_matching_sessions') : t('menu.no_conversations') }}
            </div>
            <div
              v-for="conv in visibleRecentConversations"
              :key="conv.id"
              class="lk-conv-item"
              :class="{
                active: !batchMode && props.view === 'chat' && String(props.currentConvId) === String(conv.id),
                'is-selected': batchMode && selectedConvIds.has(String(conv.id)),
              }"
              :title="projectNameOf(conv) ? t('menu.project_prefix', { name: projectNameOf(conv) }) : undefined"
              @click="batchMode ? toggleConvSelect(String(conv.id)) : openConv(String(conv.id))"
            >
              <input
                v-if="batchMode"
                type="checkbox"
                class="lk-conv-check"
                :checked="selectedConvIds.has(String(conv.id))"
                :aria-label="conv.title || t('menu.new_conversation')"
                @click.stop="toggleConvSelect(String(conv.id))"
              >
              <SquarePen :size="13" class="lk-conv-icon" />
              <span class="lk-conv-title" :title="conv.title || t('menu.new_conversation')">{{ conv.title || t('menu.new_conversation') }}</span>
              <time class="lk-conv-time">{{ formatRelativeTime(conv.last_message_at || conv.created_at) }}</time>
              <span v-if="!batchMode" class="lk-conv-ops" @click.stop>
                <button
                  type="button"
                  :title="t('menu.pin')"
                  :class="{ pinned: Number(conv.pinned || 0) === 1 }"
                  @click="emit('pin-conv', conv)"
                >
                  <Sparkles :size="12" />
                </button>
                <button type="button" :title="t('common.rename')" @click="emit('rename-conv', conv)">
                  <PenLine :size="12" />
                </button>
                <button type="button" :title="t('common.delete')" @click="emit('remove-conv', conv)">
                  <Trash2 :size="12" />
                </button>
              </span>
            </div>
            <button
              v-if="!batchMode && !props.keyword.trim() && props.conversations.length > recentLimit"
              type="button"
              class="lk-history-more"
              @click="recentExpanded = !recentExpanded"
            >
              <ChevronDown v-if="recentExpanded" :size="13" />
              <ChevronRight v-else :size="13" />
              <span>{{ recentExpanded ? t('common.collapse') : t('menu.more') }}</span>
            </button>
          </template>
          <template v-else-if="historyTab === 'project'">
            <button
              type="button"
              class="lk-conv-item lk-space-all"
              :class="{ active: !props.currentProjectId }"
              @click="emit('select-project', '')"
            >
              <ListChecks :size="13" class="lk-conv-icon" />
              <span class="lk-conv-title">{{ t('menu.all_conversations') }}</span>
            </button>
            <div v-if="!props.projects.length" class="lk-history-empty">
              {{ t('menu.no_projects') }}
            </div>
            <div v-for="project in props.projects" :key="project.id" class="lk-space-project-wrap">
              <div
                class="lk-conv-item lk-project-item"
                :class="{ active: String(props.currentProjectId) === String(project.id) }"
                :title="t('menu.open_project_workspace')"
                @click="emit('select-project', String(project.id)); toggleProjectExpand(String(project.id))"
                @contextmenu.prevent="openProjectMenu($event, project)"
              >
                <span class="lk-project-arrow-hit" @click.stop="toggleProjectExpand(String(project.id))">
                  <component
                    :is="expandedProjects.has(String(project.id)) ? ChevronDown : ChevronRight"
                    :size="11"
                    class="lk-conv-icon lk-project-arrow"
                  />
                </span>
                <FolderOpen :size="13" class="lk-conv-icon" />
                <span class="lk-conv-title" :title="project.name || project.id">{{ project.name }}</span>
                <span v-if="conversationsOf(String(project.id)).length" class="lk-space-count">
                  {{ conversationsOf(String(project.id)).length }}
                </span>
                <span class="lk-conv-ops" @click.stop>
                  <button type="button" :title="t('project.rename')" @click="emit('rename-project', project)">
                    <PenLine :size="12" />
                  </button>
                  <button type="button" :title="t('project.remove')" @click="emit('remove-project', project)">
                    <Trash2 :size="12" />
                  </button>
                </span>
              </div>
              <template v-if="expandedProjects.has(String(project.id))">
                <div class="lk-tree-children lk-project-children">
                  <div
                    v-for="conv in conversationsOf(String(project.id))"
                    :key="conv.id"
                    class="lk-conv-item lk-project-conv"
                    :class="{ active: props.view === 'chat' && String(props.currentConvId) === String(conv.id) }"
                    @click="openConv(String(conv.id))"
                  >
                    <MessageSquare :size="12" class="lk-conv-icon" />
                    <span class="lk-conv-title" :title="conv.title || t('menu.new_conversation')">{{ conv.title || t('menu.new_conversation') }}</span>
                    <time class="lk-conv-time">{{ formatRelativeTime(conv.last_message_at || conv.created_at) }}</time>
                    <span class="lk-conv-ops" @click.stop>
                      <button type="button" :title="t('common.delete')" @click="emit('remove-conv', conv)">
                        <Trash2 :size="12" />
                      </button>
                    </span>
                  </div>
                  <div v-if="!conversationsOf(String(project.id)).length" class="lk-project-empty">
                    {{ t('menu.project_empty_hint') }}
                  </div>
                </div>
              </template>
            </div>
          </template>
        </div>
      </div>
    </div>

    <div ref="footRef" class="lk-sidebar-foot">
      <button
        v-if="collapsed"
        type="button"
        class="lk-connector-entry"
        :title="t('home.connector_manage')"
        @click="emit('open-connectors', 'connectors')"
      >
        <PlugZap :size="15" />
      </button>
      <div class="lk-user-wrap">
        <button
          type="button"
          class="lk-user"
          :class="{ open: userMenuOpen }"
          :title="collapsed ? `${props.guest ? t('common.guest') : (props.userName || t('setting.default_user'))} · ${t('menu.account_menu')}` : t('menu.account_menu')"
          @click="userMenuOpen = !userMenuOpen"
        >
          <span class="lk-user-avatar" :class="{ guest: props.guest }">
            <img v-if="props.userAvatar && !props.guest" :src="props.userAvatar" alt="" >
            <UserRound v-else-if="props.guest" :size="19" />
            <template v-else>{{ (props.userName || t('setting.default_user')).slice(0, 1) }}</template>
          </span>
          <div v-if="!collapsed" class="lk-user-info">
            <strong>{{ props.guest ? t('common.guest') : (props.userName || t('setting.default_user')) }}</strong>
            <em v-if="!props.guest">{{ t('menu.user_workbench').replace(/AI\.ai|Ai\.ai/g, brand.name) }}</em>
          </div>
          <ChevronUp v-if="!collapsed" :size="14" class="lk-user-more" :class="{ open: userMenuOpen }" />
        </button>

        <transition name="lk-menu-pop">
          <div v-if="userMenuOpen" class="lk-user-menu" :class="{ collapsed: collapsed }">
            <template v-if="props.guest">
              <button type="button" @click="onUserMenuAction('login')">
                <LogIn :size="14" />
                <span>{{ t('setting.login') }}</span>
              </button>
              <button type="button" @click="onUserMenuAction('open-appearance')">
                <Palette :size="14" />
                <span>{{ t('setting.appearance') }}</span>
              </button>
            </template>
            <template v-else>
              <button type="button" @click="onUserMenuAction('open-profile')">
                <UserRound :size="14" />
                <span>{{ t('setting.profile') }}</span>
              </button>
              <button type="button" @click="onUserMenuAction('open-appearance')">
                <Palette :size="14" />
                <span>{{ t('setting.appearance') }}</span>
              </button>
              <div class="lk-user-menu-sep" />
              <button type="button" class="danger" @click="onUserMenuAction('logout')">
                <LogOut :size="14" />
                <span>{{ t('setting.logout') }}</span>
              </button>
            </template>
          </div>
        </transition>
      </div>
    </div>

    <div
      v-if="projectMenu"
      class="lk-project-menu"
      :style="{ left: `${projectMenu.x}px`, top: `${projectMenu.y}px` }"
      @click.stop
    >
      <button type="button" class="primary" @click="onProjectMenuAction('open')">
        <FolderOpen :size="14" />
        <span>{{ t('menu.open_entire_project') }}</span>
      </button>
      <button type="button" @click="onProjectMenuAction('rename')">
        <PenLine :size="14" />
        <span>{{ t('project.rename') }}</span>
      </button>
      <button type="button" class="danger" @click="onProjectMenuAction('remove')">
        <Trash2 :size="14" />
        <span>{{ t('project.remove') }}</span>
      </button>
    </div>
  </aside>
</template>

<style scoped>
.lk-sidebar {
  display: flex;
  width: 240px;
  flex: none;
  flex-direction: column;
  gap: 8px;
  padding: 12px 10px;
  border-right: 1px solid var(--lk-border);
  background: var(--lk-sidebar-bg);
  box-sizing: border-box;
  transition: width 0.2s, transform 0.2s;
}
.lk-sidebar.collapsed {
  width: 60px;
  padding: 12px 6px;
}
.lk-sidebar-head {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
}
.lk-sidebar-head.is-collapsed {
  justify-content: center;
}
.lk-collapsed-logo {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  padding: 0;
  border: none;
  border-radius: 12px;
  background: transparent;
  cursor: pointer;
}
.lk-collapsed-logo-mark,
.lk-collapsed-logo-expand {
  position: absolute;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  transition: opacity 0.16s;
}
.lk-collapsed-logo-mark {
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  color: #fff;
  box-shadow: 0 4px 12px rgb(99 102 241 / 30%);
}
.lk-collapsed-logo-mark:has(.lk-brand-logo-img) {
  background: transparent;
  box-shadow: none;
}
.lk-collapsed-logo-expand {
  background: var(--lk-surface-alt);
  color: var(--lk-text-soft);
  opacity: 0;
}
.lk-collapsed-logo:hover .lk-collapsed-logo-mark {
  opacity: 0;
}
.lk-collapsed-logo:hover .lk-collapsed-logo-expand {
  opacity: 1;
}
.lk-brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.lk-brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  flex: none;
  border-radius: 10px;
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  color: #fff;
  box-shadow: 0 4px 12px rgb(99 102 241 / 30%);
}
.lk-brand-mark:has(.lk-brand-logo-img) {
  background: transparent;
  box-shadow: none;
}
.lk-brand-text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  line-height: 1.2;
}
.lk-brand-text strong {
  color: var(--lk-text);
  font-size: 15px;
  font-weight: 700;
}
.lk-brand-text em {
  color: var(--lk-text-muted);
  font-size: 10px;
  font-style: normal;
}
.lk-collapse-btn,
.lk-mobile-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  flex: none;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-collapse-btn:hover,
.lk-mobile-close:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-mobile-close {
  display: none;
}
.lk-sidebar-scroll {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
}
/* PC 端上下 50% 平分：上区动态菜单 + 连接器，下区最近 / 项目，各自独立滚动 */
.lk-sidebar-top {
  display: flex;
  flex: 1 1 50%;
  min-height: 0;
  flex-direction: column;
  gap: 8px;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--lk-border) transparent;
}
.lk-nav-wrap {
  flex: none;
  min-height: 0;
}
.lk-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.lk-nav-item {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 8px;
  border: none;
  border-radius: 9px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 13px;
  text-align: left;
  transition: background-color 0.15s, color 0.15s;
}
.lk-nav-item:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-nav-item.active {
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-sidebar.collapsed .lk-nav-item {
  justify-content: center;
  padding: 0;
}
.lk-history {
  display: flex;
  flex: 1 1 50%;
  min-width: 0;
  min-height: 0;
  flex-direction: column;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px solid var(--lk-border);
}
.lk-history-tabs {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}
.lk-history-segment {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border-radius: 10px;
  background: var(--lk-surface-alt);
}
.lk-history-segment button {
  min-width: 58px;
  height: 26px;
  padding: 0 12px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
  transition: background-color 0.15s, color 0.15s;
}
.lk-history-segment button.active {
  background: var(--lk-surface);
  color: var(--lk-text);
  box-shadow: 0 1px 3px rgb(0 0 0 / 8%);
}
.lk-history-cal {
  display: inline-flex;
  width: 28px;
  height: 28px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: var(--lk-surface);
  color: var(--lk-text-soft);
  cursor: pointer;
}
.lk-history-cal:hover {
  color: var(--lk-accent);
}
.lk-history-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 4px 0;
  color: var(--lk-text-muted);
  font-size: 11px;
}
.lk-history-tools button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-history-tools button:hover,
.lk-history-tools button.active {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-history-tools button.danger:hover:not(:disabled) {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-history-tools button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
.lk-history-toolbar.is-batch {
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-history-more {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  flex: none;
  margin-top: 2px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
  font-family: inherit;
  font-size: 11px;
  transition: background-color 0.15s, color 0.15s;
}
.lk-history-more:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-history-search input {
  width: 100%;
  height: 30px;
  padding: 0 9px;
  border: 1px solid var(--lk-border);
  border-radius: 8px;
  outline: none;
  background: var(--lk-surface);
  color: var(--lk-text);
  font-size: 12px;
  box-sizing: border-box;
}
.lk-history-search input:focus {
  border-color: var(--lk-accent);
}
.lk-history-list {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  overflow-y: auto;
  /* 隐藏滚动条但保留滚动能力 */
  scrollbar-width: none;
}
.lk-history-list::-webkit-scrollbar {
  display: none;
}
.lk-history-empty {
  padding: 18px 8px;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
.lk-space-all {
  width: 100%;
  border: none;
  background: transparent;
  font-family: inherit;
}
.lk-space-add {
  width: 100%;
  border: none;
  background: transparent;
  color: var(--lk-text-muted);
  font-family: inherit;
  justify-content: flex-start;
}
.lk-space-add:hover {
  color: var(--lk-accent);
}
.lk-space-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
/* 层级只用缩进 + 淡底色 + 图标表达，不画连接线：
   240px 窄侧栏里连线必然穿过半透明选中行，视觉很脏 */
.lk-tree-children {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-left: 12px;
}
.lk-project-children {
  margin-left: 12px;
}
.lk-space-row {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 8px;
  border-radius: 8px;
  color: var(--lk-text);
  cursor: pointer;
  font-size: 12.5px;
  font-weight: 550;
  transition: background-color 0.15s;
}
.lk-space-row:hover {
  background: var(--lk-surface-alt);
}
.lk-space-row.active {
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-space-default {
  margin-left: 4px;
  padding: 0 5px;
  border-radius: 6px;
  background: rgb(99 102 241 / 12%);
  color: var(--lk-accent);
  font-size: 10px;
  font-style: normal;
  font-weight: 500;
}
.lk-space-arrow {
  flex: none;
  color: var(--lk-text-muted);
}
.lk-space-count {
  flex: none;
  min-width: 16px;
  padding: 0 5px;
  border-radius: 8px;
  background: var(--lk-surface-alt);
  color: var(--lk-text-muted);
  font-size: 10px;
  font-weight: 500;
  line-height: 16px;
  text-align: center;
}
.lk-conv-item:hover .lk-space-count,
.lk-conv-item.active .lk-space-count {
  opacity: 0;
}
.lk-project-menu {
  position: fixed;
  z-index: 120;
  min-width: 168px;
  padding: 6px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  box-shadow: 0 12px 32px rgb(15 23 42 / 16%);
  box-sizing: border-box;
}
.lk-project-menu button {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 9px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-family: inherit;
  font-size: 12.5px;
  text-align: left;
  white-space: nowrap;
}
.lk-project-menu button:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-project-menu button.primary {
  color: var(--lk-accent);
  font-weight: 600;
}
.lk-project-menu button.primary:hover {
  background: rgb(99 102 241 / 10%);
}
.lk-project-menu button.danger:hover {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-space-project-wrap {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
/* 项目行：淡底色块，和空间行拉开层级；选中/hover 由 .lk-conv-item 规则覆盖 */
.lk-project-item {
  background: rgb(99 102 241 / 5%);
}
.lk-project-item:hover {
  background: rgb(99 102 241 / 10%);
}
.lk-project-item.active {
  background: rgb(99 102 241 / 15%);
}
.lk-project-arrow {
  width: 11px;
  min-width: 11px;
}
.lk-project-arrow-hit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  min-width: 14px;
  height: 14px;
  margin-left: -3px;
  border-radius: 4px;
  cursor: pointer;
}
.lk-project-arrow-hit:hover {
  background: rgb(99 102 241 / 14%);
}
/* 会话行：靠缩进从属于项目，字更小更淡，不再用横线 */
.lk-conv-item.lk-project-conv {
  font-size: 11.5px;
  color: var(--lk-text-muted);
}
.lk-project-empty {
  padding: 5px 8px;
  color: var(--lk-text-muted);
  font-size: 10.5px;
}
.lk-conv-item {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 8px;
  border-radius: 8px;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  transition: background-color 0.15s;
}
.lk-conv-item:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-conv-item.active,
.lk-conv-item.is-selected {
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
  font-weight: 500;
}
.lk-conv-check {
  width: 14px;
  height: 14px;
  flex: none;
  margin: 0 1px 0 0;
  accent-color: var(--lk-accent);
  cursor: pointer;
}
.lk-conv-icon {
  flex: none;
  opacity: 0.7;
}
.lk-conv-title {
  min-width: 0;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-conv-time {
  flex: none;
  color: var(--lk-text-muted);
  font-size: 10px;
  white-space: nowrap;
}
/* hover 操作不再改变布局：time/count 只淡出并保留占位，ops 用绝对定位浮层淡入，
   标题宽度恒定，消除鼠标移入时按钮出现/消失导致的抖动 */
.lk-conv-item,
.lk-space-row {
  position: relative;
}
.lk-conv-time,
.lk-space-count {
  transition: opacity 0.12s;
}
.lk-conv-item:hover .lk-conv-time,
.lk-conv-item.active .lk-conv-time,
.lk-project-item:hover .lk-space-count,
.lk-project-item.active .lk-space-count,
.lk-space-row:hover .lk-space-count,
.lk-space-row.active .lk-space-count {
  opacity: 0;
}
.lk-conv-ops {
  position: absolute;
  right: 8px;
  top: 50%;
  transform: translateY(-50%);
  display: inline-flex;
  align-items: center;
  gap: 2px;
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.12s;
  z-index: 2;
}
.lk-conv-item:hover .lk-conv-ops,
.lk-project-item:hover .lk-conv-ops,
.lk-conv-ops:focus-within {
  opacity: 1;
  pointer-events: auto;
}
.lk-conv-ops button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--lk-text-muted);
  cursor: pointer;
}
.lk-conv-ops button:hover {
  background: var(--lk-surface);
  color: var(--lk-accent);
}
.lk-conv-ops button.pinned {
  color: var(--el-color-warning);
}
/* 空间行：ops 保持文档流（space-add 常显），重命名/删除用 opacity 切换、占位不变 */
.lk-space-row .lk-conv-ops {
  position: static;
  transform: none;
  opacity: 1;
  pointer-events: auto;
}
.lk-space-row .lk-conv-ops button {
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.12s;
}
.lk-space-row .lk-conv-ops button.lk-space-add,
.lk-space-row:hover .lk-conv-ops button,
.lk-space-row.active .lk-conv-ops button,
.lk-space-row .lk-conv-ops button:focus-visible {
  opacity: 1;
  pointer-events: auto;
}
.lk-space-row .lk-conv-ops button.lk-space-add {
  opacity: 0.75;
}
.lk-space-row .lk-conv-ops button.lk-space-add:hover {
  opacity: 1;
}
/* 空空间下的「新建项目」引导按钮 */
.lk-project-empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}
.lk-project-empty-add {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 9px;
  border: 1px dashed rgb(99 102 241 / 40%);
  border-radius: 7px;
  background: transparent;
  color: var(--lk-accent);
  cursor: pointer;
  font-size: 11px;
  transition: background-color 0.15s;
}
.lk-project-empty-add:hover {
  background: rgb(99 102 241 / 8%);
}
.lk-sidebar-foot {
  flex: none;
  padding-top: 8px;
  border-top: 1px solid var(--lk-border);
}
.lk-connector-section {
  flex: none;
  padding-bottom: 6px;
}
.lk-connector-entry {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: center;
  padding: 7px 0;
  margin-bottom: 4px;
  border: none;
  border-radius: 9px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-size: 12px;
  text-align: left;
  transition: background-color 0.15s, color 0.15s;
}
.lk-connector-entry:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-accent);
}
.lk-connector-badge {
  margin-left: auto;
  padding: 1px 6px;
  border-radius: 999px;
  background: rgb(99 102 241 / 14%);
  color: var(--lk-accent);
  font-size: 10px;
  font-weight: 600;
}
.lk-user-wrap {
  position: relative;
}
.lk-user {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
  padding: 4px;
  border: none;
  border-radius: 10px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  text-align: left;
  transition: background-color 0.15s;
}
.lk-user:hover,
.lk-user.open {
  background: var(--lk-surface-alt);
}
.lk-sidebar.collapsed .lk-user {
  justify-content: center;
  padding: 4px 0;
}
.lk-user-more {
  flex: none;
  margin-left: auto;
  color: var(--lk-text-muted);
  transition: transform 0.18s;
}
.lk-user-more.open {
  transform: rotate(180deg);
}
.lk-user-menu {
  position: absolute;
  left: 0;
  bottom: calc(100% + 8px);
  z-index: 80;
  min-width: 164px;
  padding: 6px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  box-shadow: 0 12px 32px rgb(15 23 42 / 14%);
  box-sizing: border-box;
}
.lk-user-menu.collapsed {
  left: calc(100% + 10px);
  bottom: 0;
}
.lk-user-menu button {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 9px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--lk-text-soft);
  cursor: pointer;
  font-family: inherit;
  font-size: 12.5px;
  text-align: left;
  white-space: nowrap;
  transition: background-color 0.15s, color 0.15s;
}
.lk-user-menu button:hover {
  background: var(--lk-surface-alt);
  color: var(--lk-text);
}
.lk-user-menu button.danger:hover {
  background: rgb(239 68 68 / 10%);
  color: #dc2626;
}
.lk-user-menu-sep {
  height: 1px;
  margin: 5px 4px;
  background: var(--lk-border);
}
.lk-menu-pop-enter-active,
.lk-menu-pop-leave-active {
  transition: opacity 0.14s, transform 0.14s;
}
.lk-menu-pop-enter-from,
.lk-menu-pop-leave-to {
  opacity: 0;
  transform: translateY(4px) scale(0.98);
}
.lk-user-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  background: linear-gradient(135deg, #6366f1, #0ea5e9);
  color: #fff;
  font-size: 12px;
  font-weight: 600;
}
.lk-user-avatar.guest {
  background: #dbeafe;
  color: #fff;
}
.lk-user-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.lk-user-info {
  display: flex;
  min-width: 0;
  flex-direction: column;
  line-height: 1.25;
}
.lk-user-info strong {
  overflow: hidden;
  color: var(--lk-text);
  font-size: 12px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lk-user-info em {
  color: var(--lk-text-muted);
  font-size: 10px;
  font-style: normal;
}
@media (max-width: 960px) {
  /* 移动端挤开模式：侧栏参与 flex 布局，展开时挤压右侧主内容，不做覆盖抽屉 */
  .lk-sidebar {
    position: relative;
    width: 0;
    padding-left: 0;
    padding-right: 0;
    border-right: none;
    overflow: hidden;
    transform: none;
    box-shadow: none;
  }
  .lk-sidebar.mobile-open {
    width: min(264px, 82vw);
    padding: 12px 10px;
    border-right: 1px solid var(--lk-border);
  }
  .lk-collapse-btn {
    display: none;
  }
  .lk-mobile-close {
    display: inline-flex;
  }
}
</style>

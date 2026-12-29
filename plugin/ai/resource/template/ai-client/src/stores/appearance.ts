import { reactive, watch } from 'vue'

export type ThemeMode = 'dark' | 'light' | 'system'
export type AccentKey = 'blue' | 'emerald' | 'indigo' | 'rose' | 'violet'
/** 运行时侧栏形态；expanded 只是图标栏/悬浮模式临时展开的完整侧栏，不持久化 */
export type SidebarMode = 'expanded' | 'collapsed' | 'hidden'
/** 外观设置中可持久化的两种侧栏模式 */
export type AppearanceSidebarMode = 'collapsed' | 'hidden'

export interface AppearanceSettings {
  theme: ThemeMode
  accent: AccentKey
  sidebarMode: AppearanceSidebarMode
}

export interface AccentOption {
  key: AccentKey
  label: string
  color: string
  soft: string
}

export const APPEARANCE_KEY = 'ai-client-appearance'
/** 运行时侧栏形态（含临时展开态）单独持久化，保证刷新后保持展开/收起 */
export const SIDEBAR_RUNTIME_KEY = 'ai-client-sidebar-runtime'

export const ACCENT_OPTIONS: AccentOption[] = [
  { key: 'indigo', label: '靛蓝', color: '#6366f1', soft: 'rgb(99 102 241 / 12%)' },
  { key: 'blue', label: '晴空蓝', color: '#2563eb', soft: 'rgb(37 99 235 / 12%)' },
  { key: 'violet', label: '紫罗兰', color: '#8b5cf6', soft: 'rgb(139 92 246 / 12%)' },
  { key: 'emerald', label: '青翠绿', color: '#10b981', soft: 'rgb(16 185 129 / 12%)' },
  { key: 'rose', label: '玫瑰粉', color: '#f43f5e', soft: 'rgb(244 63 94 / 12%)' },
]

export const DEFAULT_APPEARANCE: AppearanceSettings = {
  theme: 'system',
  accent: 'indigo',
  sidebarMode: 'collapsed',
}

function loadAppearance(): AppearanceSettings {
  try {
    const raw = localStorage.getItem(APPEARANCE_KEY)
    if (!raw) return { ...DEFAULT_APPEARANCE }
    const parsed = JSON.parse(raw)
    const theme: ThemeMode = ['light', 'dark', 'system'].includes(parsed?.theme) ? parsed.theme : DEFAULT_APPEARANCE.theme
    const accent: AccentKey = ACCENT_OPTIONS.some((item) => item.key === parsed?.accent)
      ? parsed.accent
      : DEFAULT_APPEARANCE.accent
    // 兼容旧配置：仅 hidden 保留，其余（expanded / collapsed / sidebarCollapsed=true）统一归一为 collapsed
    const sidebarMode: AppearanceSidebarMode = parsed?.sidebarMode === 'hidden' ? 'hidden' : 'collapsed'
    return {
      theme,
      accent,
      sidebarMode,
    }
  } catch {
    return { ...DEFAULT_APPEARANCE }
  }
}

export const appearance = reactive<AppearanceSettings>(loadAppearance())

let mediaQuery: MediaQueryList | null = null

function prefersDark(): boolean {
  if (typeof window === 'undefined') return false
  return Boolean(window.matchMedia?.('(prefers-color-scheme: dark)')?.matches)
}

export function applyAppearance(): void {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const mode = appearance.theme
  const isDark = mode === 'dark' || (mode === 'system' && prefersDark())
  root.classList.toggle('dark', isDark)
  root.dataset.themeMode = mode
  root.dataset.lkAccent = appearance.accent
  root.style.colorScheme = isDark ? 'dark' : 'light'
}

function saveAppearance(): void {
  try {
    localStorage.setItem(APPEARANCE_KEY, JSON.stringify({ ...appearance }))
  } catch {
    // ignore
  }
}

export function initAppearance(): void {
  applyAppearance()
  if (typeof window !== 'undefined' && window.matchMedia) {
    mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')
    const onChange = () => {
      if (appearance.theme === 'system') applyAppearance()
    }
    if (mediaQuery.addEventListener) mediaQuery.addEventListener('change', onChange)
    else if (mediaQuery.addListener) mediaQuery.addListener(onChange)
  }
  watch(
    () => [appearance.theme, appearance.accent, appearance.sidebarMode],
    () => {
      applyAppearance()
      saveAppearance()
    },
  )
}

export function resetAppearance(): void {
  appearance.theme = DEFAULT_APPEARANCE.theme
  appearance.accent = DEFAULT_APPEARANCE.accent
  appearance.sidebarMode = DEFAULT_APPEARANCE.sidebarMode
}

export function getAppearance(): AppearanceSettings {
  return appearance
}

/** 读取运行时侧栏形态，缺失/非法时回落到外观设置里的基态 */
export function loadSidebarMode(): SidebarMode {
  try {
    const raw = localStorage.getItem(SIDEBAR_RUNTIME_KEY)
    if (raw === 'expanded' || raw === 'collapsed' || raw === 'hidden') return raw
  } catch {
    // ignore
  }
  return appearance.sidebarMode
}

/** 保存运行时侧栏形态（含临时展开态 expanded） */
export function saveSidebarMode(mode: SidebarMode): void {
  try {
    localStorage.setItem(SIDEBAR_RUNTIME_KEY, mode)
  } catch {
    // ignore
  }
}

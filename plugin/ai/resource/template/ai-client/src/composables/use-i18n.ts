import { computed, ref } from 'vue'
import zhCommon from '../lang/zh-CN/common.json'
import zhChat from '../lang/zh-CN/chat.json'
import zhTask from '../lang/zh-CN/task.json'
import zhFile from '../lang/zh-CN/file.json'
import zhProject from '../lang/zh-CN/project.json'
import zhMenu from '../lang/zh-CN/menu.json'
import zhSetting from '../lang/zh-CN/setting.json'
import zhAuth from '../lang/zh-CN/auth.json'
import enCommon from '../lang/en-US/common.json'
import enChat from '../lang/en-US/chat.json'
import enTask from '../lang/en-US/task.json'
import enFile from '../lang/en-US/file.json'
import enProject from '../lang/en-US/project.json'
import enMenu from '../lang/en-US/menu.json'
import enSetting from '../lang/en-US/setting.json'
import enAuth from '../lang/en-US/auth.json'

export type Locale = 'zh-CN' | 'en-US'

export const LOCALE_KEY = 'ai-client-language'
export const SUPPORTED_LOCALES: Locale[] = ['zh-CN', 'en-US']

type LocaleTree = Record<string, unknown>

function deepMerge(target: LocaleTree, source: LocaleTree): LocaleTree {
  for (const [key, value] of Object.entries(source)) {
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      const existing = target[key]
      const base = existing && typeof existing === 'object' && !Array.isArray(existing)
        ? (existing as LocaleTree)
        : {}
      target[key] = deepMerge(base, value as LocaleTree)
    } else {
      target[key] = value
    }
  }
  return target
}

function getByPath(tree: LocaleTree, key: string): string | undefined {
  let current: unknown = tree
  for (const seg of key.split('.')) {
    if (!current || typeof current !== 'object') return undefined
    current = (current as LocaleTree)[seg]
  }
  return typeof current === 'string' ? current : undefined
}

const zhDict = [zhCommon, zhChat, zhTask, zhFile, zhProject, zhMenu, zhSetting, zhAuth]
  .reduce<LocaleTree>((acc, part) => deepMerge(acc, part as LocaleTree), {})
const enDict = [enCommon, enChat, enTask, enFile, enProject, enMenu, enSetting, enAuth]
  .reduce<LocaleTree>((acc, part) => deepMerge(acc, part as LocaleTree), {})

const dictionaries: Record<Locale, LocaleTree> = {
  'zh-CN': zhDict,
  'en-US': enDict,
}

function detectLocale(): Locale {
  try {
    const saved = localStorage.getItem(LOCALE_KEY)
    if (saved === 'zh-CN' || saved === 'en-US') return saved
    const nav = typeof navigator !== 'undefined' ? navigator.language : ''
    if (nav.toLowerCase().startsWith('en')) return 'en-US'
  } catch {
    // ignore
  }
  return 'zh-CN'
}

export const locale = ref<Locale>(detectLocale())
const dict = computed<LocaleTree>(() => dictionaries[locale.value] || dictionaries['zh-CN']!)

export function setLocale(next: Locale): void {
  locale.value = next === 'en-US' ? 'en-US' : 'zh-CN'
  try {
    localStorage.setItem(LOCALE_KEY, locale.value)
  } catch {
    // ignore
  }
}

export function t(key: string, params?: Record<string, string | number>): string {
  const found = getByPath(dict.value, key) ?? getByPath(dictionaries['zh-CN']!, key)
  if (found === undefined && import.meta.env?.DEV) {
    console.warn(`[ai i18n] missing key: ${key} (${locale.value})`)
  }
  let text = found ?? key
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replace(new RegExp(`\\{${name}\\}`, 'g'), String(value))
    }
  }
  return text
}

/** 后端下发的 { 'zh-CN': '…', 'en-US': '…' } 动态文案按当前语言取值，缺失回退兜底字段 */
export function pickI18n(
  i18nObj: Record<string, string> | null | undefined,
  fallback = '',
  currentLocale: Locale = locale.value,
): string {
  if (!i18nObj || typeof i18nObj !== 'object') return fallback
  return String(i18nObj[currentLocale] || i18nObj['zh-CN'] || fallback)
}

export function useI18n() {
  return { locale, setLocale, t, pickI18n }
}

/**
 * 静态数据的多语言本地化。
 * 所有函数在 computed / 模板中调用以响应语言切换；键名与 lang/{locale}/*.json 对齐。
 */
import { t } from '../../composables/use-i18n'
import type { WorkbenchTemplate } from './gallery'
import type { WorkbenchMode } from './modes'

/** 静态模式文案按当前语言解析（在 computed / 模板中调用以响应语言切换） */
export function localizedMode(m: WorkbenchMode): WorkbenchMode {
  return {
    ...m,
    label: t(`home.mode.${m.key}.label`),
    desc: t(`home.mode.${m.key}.desc`),
    placeholder: t(`home.mode.${m.key}.placeholder`),
  }
}

const CATEGORY_I18N: Record<string, string> = {
  '全部': 'common.all',
  '文档写作': 'home.category.writing',
  '报表分析': 'home.category.report',
  '文件处理': 'home.category.file',
  '方案规划': 'home.category.planning',
  '营销文案': 'home.category.marketing',
}

export function localizedCategory(cat: string): string {
  return t(CATEGORY_I18N[cat] || 'common.all')
}

export function localizedTemplate(tpl: WorkbenchTemplate): WorkbenchTemplate {
  const tplKey = tpl.id.replace(/-/g, '_')
  return {
    ...tpl,
    title: t(`home.tpl.${tplKey}.title`),
    desc: t(`home.tpl.${tplKey}.desc`),
    prompt: t(`home.tpl.${tplKey}.prompt`),
  }
}

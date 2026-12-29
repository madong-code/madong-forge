/**
 * 工作台模板/模式模块统一出口（门面）。
 * 对外导出名与拆分前单文件版本完全一致，消费方一律从此入口导入。
 */
export { WORKBENCH_MODES } from './modes'
export type { WorkbenchMode } from './modes'

export { WORKBENCH_TEMPLATES, WORKBENCH_CATEGORIES } from './gallery'
export type { WorkbenchTemplate } from './gallery'

export type { WorkbenchMenuItem, WorkbenchTemplateItem } from './server-contract'

export { ICON_MAP, iconOf } from './icons'

export { localizedMode, localizedCategory, localizedTemplate } from './localization'

export { fallbackMenus, fallbackTemplates } from './fallbacks'

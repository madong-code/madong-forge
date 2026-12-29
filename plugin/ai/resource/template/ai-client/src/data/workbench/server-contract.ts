/**
 * 服务端 bootstrap 下发的菜单 / 模板条目契约（AiBootstrap.menus / AiBootstrap.templates）。
 * 纯类型模块，无运行时依赖。
 */

export interface WorkbenchMenuItem {
  key: string
  label: string
  label_i18n?: Record<string, string>
  icon: string
  domain?: string
  view?: string
  action?: string
  priority: number
  enabled: boolean
  group?: string
}

export interface WorkbenchTemplateItem {
  key: string
  label: string
  label_i18n?: Record<string, string>
  prompt: string
  prompt_i18n?: Record<string, string>
  desc?: string
  desc_i18n?: Record<string, string>
  domain: string
  icon?: string
  color?: string
  group?: string
  priority: number
  enabled: boolean
}

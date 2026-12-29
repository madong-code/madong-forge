/**
 * 服务端 bootstrap 不可用时的静态降级构造器。
 * 输出结构与服务端下发字段严格对齐（WorkbenchMenuItem / WorkbenchTemplateItem）。
 */
import { Sparkles } from 'lucide-vue-next'
import { t } from '../../composables/use-i18n'
import { WORKBENCH_TEMPLATES } from './gallery'
import { ICON_MAP } from './icons'
import { localizedCategory, localizedMode, localizedTemplate } from './localization'
import { WORKBENCH_MODES } from './modes'
import type { WorkbenchMenuItem, WorkbenchTemplateItem } from './server-contract'

export function fallbackMenus(): WorkbenchMenuItem[] {
  const items: WorkbenchMenuItem[] = [
    { key: 'new-chat', label: t('common.new_chat'), icon: 'SquarePen', action: 'new-chat', priority: -100, enabled: true },
    { key: 'files', label: t('menu.files'), icon: 'Files', view: 'files', priority: 40, enabled: true },
    { key: 'tasks', label: t('menu.tasks'), icon: 'ListChecks', view: 'tasks', priority: 50, enabled: true },
  ]
  for (const m of WORKBENCH_MODES.filter((x) => ['file', 'report', 'writing', 'project'].includes(x.key))) {
    items.push({
      key: m.key,
      label: localizedMode(m).label,
      icon: m.icon === Sparkles ? 'Sparkles' : Object.keys(ICON_MAP).find((k) => ICON_MAP[k] === m.icon) || 'Sparkles',
      domain: m.domain,
      action: 'select-mode',
      priority: m.key === 'project' ? 10 : 20,
      enabled: true,
    })
  }
  return items.sort((a, b) => a.priority - b.priority)
}

export function fallbackTemplates(): WorkbenchTemplateItem[] {
  const out: WorkbenchTemplateItem[] = []
  WORKBENCH_TEMPLATES.forEach((tpl, idx) => {
    const item = localizedTemplate(tpl)
    out.push({
      key: item.id,
      label: item.title,
      desc: item.desc,
      prompt: item.prompt,
      domain: item.domain,
      icon: Object.keys(ICON_MAP).find((k) => ICON_MAP[k] === item.icon) || 'Sparkles',
      color: item.color,
      group: localizedCategory(item.category),
      priority: 200 + idx,
      enabled: true,
    })
  })
  return out
}

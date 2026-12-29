/**
 * 图标注册表：服务端下发的字符串图标名 → lucide 组件。
 * 未注册名称统一回退 Sparkles。
 */
import type { Component } from 'vue'
import {
  BarChart3,
  ClipboardList,
  FileSpreadsheet,
  FileText,
  Files,
  FolderGit2,
  Lightbulb,
  ListChecks,
  Megaphone,
  PenLine,
  Presentation,
  Sparkles,
  SquarePen,
  Table2,
} from 'lucide-vue-next'

export const ICON_MAP: Record<string, Component> = {
  Sparkles,
  FileText,
  BarChart3,
  PenLine,
  FolderGit2,
  Table2,
  FileSpreadsheet,
  Lightbulb,
  Megaphone,
  Presentation,
  ClipboardList,
  Files,
  ListChecks,
  SquarePen,
  Globe: Sparkles,
}

export function iconOf(name?: string): Component {
  return ICON_MAP[String(name || '')] || Sparkles
}

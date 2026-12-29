/**
 * 静态模板画廊（遗留兼容数据）。
 * 服务端 bootstrap.templates 非空时优先使用服务端数据；
 * 此处数据仅在 bootstrap 不可用时由 fallbackTemplates() 降级输出。
 */
import type { Component } from 'vue'
import {
  BarChart3,
  ClipboardList,
  FileSpreadsheet,
  FileText,
  Lightbulb,
  Megaphone,
  PenLine,
  Presentation,
  Sparkles,
  Table2,
} from 'lucide-vue-next'

export interface WorkbenchTemplate {
  id: string
  title: string
  desc: string
  category: string
  domain: string
  modeKey: string
  prompt: string
  icon: Component
  color: string
  bg: string
  tag: string
}

export const WORKBENCH_CATEGORIES = [
  '全部',
  '文档写作',
  '报表分析',
  '文件处理',
  '方案规划',
  '营销文案',
]

export const WORKBENCH_TEMPLATES: WorkbenchTemplate[] = [
  {
    id: 'weekly-report',
    title: '项目周报',
    desc: '进展 / 数据 / 风险 / 下周计划，一键导出 Word',
    category: '文档写作',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请帮我写一份项目周报，包含本周进展、关键数据、风险与下周计划，并生成 Word 文档供下载。',
    icon: FileText,
    color: '#6366f1',
    bg: 'rgb(99 102 241 / 12%)',
    tag: 'Word',
  },
  {
    id: 'prd',
    title: '需求文档 PRD',
    desc: '背景目标、功能清单、流程与验收标准',
    category: '文档写作',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请帮我写一份功能需求文档草案，包含背景、目标、功能清单、业务流程与验收标准，并生成 Word 文档。',
    icon: PenLine,
    color: '#f59e0b',
    bg: 'rgb(245 158 11 / 12%)',
    tag: 'PRD',
  },
  {
    id: 'meeting-minutes',
    title: '会议纪要',
    desc: '结论、待办事项与责任人自动整理',
    category: '文档写作',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请帮我整理一份会议纪要，包含会议主题、结论、待办事项（含负责人与时间），并生成 Word 文档。',
    icon: ClipboardList,
    color: '#8b5cf6',
    bg: 'rgb(139 92 246 / 12%)',
    tag: '纪要',
  },
  {
    id: 'data-report',
    title: '数据报表分析',
    desc: '上传 CSV / Excel，自动统计并生成分析报告',
    category: '报表分析',
    domain: 'report',
    modeKey: 'report',
    prompt: '请分析我上传的数据文件，说明数据规模、字段统计与主要发现，并生成一份报表产物。',
    icon: BarChart3,
    color: '#10b981',
    bg: 'rgb(16 185 129 / 12%)',
    tag: '报表',
  },
  {
    id: 'sales-summary',
    title: '销售汇总报表',
    desc: '按区域/月份汇总，输出 CSV 与结论',
    category: '报表分析',
    domain: 'report',
    modeKey: 'report',
    prompt: '请按区域与月份汇总我上传的销售数据，找出增长与下滑原因，输出 CSV 报表和 Markdown 分析结论。',
    icon: Table2,
    color: '#0ea5e9',
    bg: 'rgb(14 165 233 / 12%)',
    tag: 'CSV',
  },
  {
    id: 'excel-file',
    title: 'Excel 文件分析',
    desc: '多工作表解析、字段统计与异常识别',
    category: '报表分析',
    domain: 'report',
    modeKey: 'report',
    prompt: '请解析我上传的 Excel 文件，分析每个字段的统计特征、缺失值与异常值，并给出数据质量建议。',
    icon: FileSpreadsheet,
    color: '#22c55e',
    bg: 'rgb(34 197 94 / 12%)',
    tag: 'Excel',
  },
  {
    id: 'file-summary',
    title: '文档摘要',
    desc: '长文档、制度、合同快速提炼核心要点',
    category: '文件处理',
    domain: 'file',
    modeKey: 'file',
    prompt: '请阅读我上传的文件，提取核心要点并整理成结构化摘要与待办清单。',
    icon: FileText,
    color: '#0ea5e9',
    bg: 'rgb(14 165 233 / 12%)',
    tag: '摘要',
  },
  {
    id: 'file-rewrite',
    title: '文档润色',
    desc: '修正表达、优化结构，输出可交付文稿',
    category: '文件处理',
    domain: 'file',
    modeKey: 'file',
    prompt: '请润色我上传文档的内容，使其更专业、条理更清晰，并生成 Markdown 文档供下载。',
    icon: Sparkles,
    color: '#6366f1',
    bg: 'rgb(99 102 241 / 12%)',
    tag: '润色',
  },
  {
    id: 'planning',
    title: '方案规划',
    desc: '项目方案、活动方案、技术方案结构化成稿',
    category: '方案规划',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请帮我制定一份完整的项目方案，包含目标、范围、里程碑、资源配置与风险应对，并生成 Word 文档。',
    icon: Lightbulb,
    color: '#eab308',
    bg: 'rgb(234 179 8 / 12%)',
    tag: '方案',
  },
  {
    id: 'ppt-outline',
    title: '演示稿大纲',
    desc: '汇报 PPT 的章节结构与逐页要点',
    category: '方案规划',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请为以下主题设计一份汇报演示稿大纲，包含章节结构与每页要点，并生成 Markdown 文档。',
    icon: Presentation,
    color: '#ef4444',
    bg: 'rgb(239 68 68 / 12%)',
    tag: '大纲',
  },
  {
    id: 'promo-copy',
    title: '营销文案',
    desc: '公众号、活动推广、产品卖点文案',
    category: '营销文案',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请为以下产品写一篇吸引人的营销推广文案，包含标题、核心卖点与行动号召，适合公众号发布。',
    icon: Megaphone,
    color: '#ec4899',
    bg: 'rgb(236 72 153 / 12%)',
    tag: '文案',
  },
  {
    id: 'code-doc',
    title: '接口说明文档',
    desc: '接口清单整理为规范 Markdown 文档',
    category: '文档写作',
    domain: 'writing',
    modeKey: 'writing',
    prompt: '请把我提供的接口信息整理成清晰的 Markdown 接口文档，包含请求方式、参数说明、返回示例与错误码。',
    icon: FileSpreadsheet,
    color: '#64748b',
    bg: 'rgb(100 116 139 / 12%)',
    tag: 'API',
  },
]

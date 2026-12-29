/**
 * 工作台静态模式定义（对话能力域）。
 * key/domain 是模式路由与域切换的唯一标识，修改需同步服务端 domains。
 */
import type { Component } from 'vue'
import { BarChart3, FileText, FolderGit2, PenLine, Sparkles } from 'lucide-vue-next'

export interface WorkbenchMode {
  key: string
  label: string
  domain: string
  desc: string
  placeholder: string
  icon: Component
  color: string
  bg: string
  category: string
  templates: Array<{ label: string; prompt: string }>
}

export const WORKBENCH_MODES: WorkbenchMode[] = [
  {
    key: 'project',
    label: '项目工作区',
    domain: 'project',
    desc: 'IDE 式多文件项目开发：维护文件树、跨会话改文件',
    placeholder: '描述要开发/修改的内容，例如：给当前项目加一个暗色主题切换，改动相关文件',
    icon: FolderGit2,
    color: '#8b5cf6',
    bg: 'rgb(139 92 246 / 12%)',
    category: '全部',
    templates: [
      { label: '查看文件树', prompt: '列出当前项目的文件树，并说明每个文件的用途与现状。' },
      { label: '新增功能', prompt: '基于当前项目文件树，新增一个小功能：先读取相关文件，再增量修改，汇报改动了哪些文件。' },
      { label: '修复问题', prompt: '当前项目有个 bug：__（描述现象）。请先读相关文件定位原因，再修复并汇报。' },
    ],
  },
  {
    key: 'general',
    label: '通用助手',
    domain: 'general',
    desc: '问答、搜索与日常任务',
    placeholder: '描述你的问题或任务，Enter 发送，Shift + Enter 换行',
    icon: Sparkles,
    color: '#6366f1',
    bg: 'rgb(99 102 241 / 12%)',
    category: '全部',
    templates: [
      { label: '总结要点', prompt: '请帮我总结以下内容的要点：' },
      { label: '制定计划', prompt: '请帮我制定一份可执行的计划，包含目标、步骤与时间安排。' },
    ],
  },
  {
    key: 'file',
    label: '文件处理',
    domain: 'file',
    desc: '上传解析、摘要提取、润色转换',
    placeholder: '上传文件或描述需要处理的文件，例如：总结这份合同的关键条款',
    icon: FileText,
    color: '#0ea5e9',
    bg: 'rgb(14 165 233 / 12%)',
    category: '文件处理',
    templates: [
      { label: '文档摘要', prompt: '请阅读我上传的文件，提取核心要点并整理成结构化摘要。' },
      { label: '信息提取', prompt: '请从上传的文件中提取关键信息（名称、时间、金额、负责人等），整理成表格。' },
      { label: '润色改写', prompt: '请润色我上传文档的内容，使其更专业、条理更清晰，并保留原意。' },
    ],
  },
  {
    key: 'report',
    label: '报表分析',
    domain: 'report',
    desc: 'Excel/CSV 统计、趋势洞察、报表导出',
    placeholder: '上传 CSV/Excel 数据文件，例如：分析销售数据并生成报表',
    icon: BarChart3,
    color: '#10b981',
    bg: 'rgb(16 185 129 / 12%)',
    category: '报表分析',
    templates: [
      { label: '数据概览', prompt: '请分析我上传的数据文件，说明数据规模、字段统计与主要发现，并生成一份 Markdown 分析报告。' },
      { label: '趋势分析', prompt: '请分析数据中的关键指标变化趋势与异常点，给出结论与建议，并输出分析报告。' },
      { label: '汇总报表', prompt: '请按维度汇总我上传的数据，并生成 CSV 报表与结论说明。' },
    ],
  },
  {
    key: 'writing',
    label: '文档写作',
    domain: 'writing',
    desc: '方案、周报、需求文档、Word 导出',
    placeholder: '描述要写的文档主题、受众与篇幅，例如：写一份项目周报并导出 Word',
    icon: PenLine,
    color: '#f59e0b',
    bg: 'rgb(245 158 11 / 12%)',
    category: '文档写作',
    templates: [
      { label: '项目周报', prompt: '请帮我写一份项目周报，包含本周进展、关键数据、风险与下周计划，并生成 Word 文档供下载。' },
      { label: '需求文档', prompt: '请帮我写一份功能需求文档，包含背景、目标、功能清单、流程说明与验收标准，并导出 Word 文档。' },
      { label: '会议纪要', prompt: '请根据以下会议信息整理一份规范的会议纪要，包含结论、待办与负责人，并生成文档。' },
      { label: '营销文案', prompt: '请为以下产品写一篇有感染力的营销推广文案，适合公众号发布。' },
    ],
  },
]

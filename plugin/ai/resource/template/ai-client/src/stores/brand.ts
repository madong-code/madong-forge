import { reactive, watch } from 'vue'

import { AiApi } from '../api'
import {
  onStorageUrlResolved,
  resolveAssetUrl,
  setStorageConfig,
} from '../config'

/** 前台工作台品牌配置，来自后台「参数设置 → 基础设置」 */
export const brand = reactive({
  name: 'AI助手',
  logo: '',
  subtitle: 'AI 工作台',
  favicon: '',
})

let rawLogo = ''
let rawFavicon = ''

export function brandTitle(title = ''): string {
  return title ? `${title} · ${brand.name}` : brand.name
}

export function applyBrandDocument(): void {
  if (typeof document === 'undefined') return
  document.title = brandTitle()
  if (!brand.favicon) return
  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }
  link.href = brand.favicon
}

function applyBrandUrls(): void {
  brand.logo = resolveAssetUrl(rawLogo)
  brand.favicon = resolveAssetUrl(rawFavicon || rawLogo)
}

export async function initBrand(): Promise<void> {
  onStorageUrlResolved(applyBrandUrls)
  try {
    const cfg = await AiApi.publicConfig()
    // 同步框架存储运行时（本地 / CDN / 私有空间），供所有资源地址解析复用
    setStorageConfig(cfg as any)
    // 优先级：工作台名称 → 站点名称 → AI助手
    brand.name =
      String(cfg?.workbench_name || '').trim() ||
      String(cfg?.site_name || '').trim() ||
      'AI助手'
    brand.subtitle = String(cfg?.workbench_subtitle || '').trim() || 'AI 工作台'
    rawLogo = String(cfg?.workbench_logo || cfg?.site_logo || '').trim()
    rawFavicon = String(cfg?.workbench_favicon || '').trim()
    applyBrandUrls()
  } catch {
    // 后端不可用时保留默认品牌
  }
  watch(() => [brand.name, brand.favicon], () => applyBrandDocument(), { immediate: true })
}

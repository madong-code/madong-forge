/**
 * AI桌面客户端 preload：仅暴露最小桥接 API（window.aiDesktop）
 * 通道名白名单，不向页面透出 ipcRenderer/require/process
 */
const { contextBridge, ipcRenderer } = require('electron')

function readArg(prefix, fallback) {
  const hit = (process.argv || []).find((arg) => typeof arg === 'string' && arg.startsWith(prefix))
  return hit ? hit.slice(prefix.length) : fallback
}

const version = readArg('--ai-version=', '1.0.0')
const serverUrl = readArg('--ai-server-url=', 'http://127.0.0.1:8500')

const bridge = {
  isDesktop: true,
  version,
  serverUrl,
  platform: process.platform,
  notify(opts) {
    const payload = opts && typeof opts === 'object' ? opts : {}
    ipcRenderer.send('ai:notify', {
      title: String(payload.title || 'AI助手').slice(0, 80),
      body: String(payload.body || '').slice(0, 120),
      route: payload.route ? String(payload.route) : '',
    })
  },
  setBadge(count) {
    ipcRenderer.send('ai:set-badge', Number(count) || 0)
  },
  openExternal(url) {
    ipcRenderer.send('ai:open-external', String(url || ''))
  },
  onNavigate(cb) {
    if (typeof cb !== 'function') return () => {}
    const handler = (_event, route) => cb(String(route || ''))
    ipcRenderer.on('ai:navigate', handler)
    return () => ipcRenderer.removeListener('ai:navigate', handler)
  },
  getConfig() {
    return ipcRenderer.invoke('ai:get-config')
  },
  retry() {
    ipcRenderer.send('ai:retry')
  },
  setServerUrl(url) {
    return ipcRenderer.invoke('ai:set-server-url', String(url || ''))
  },
  toggleFloat() {
    // V1.1 预留：唤起迷你悬浮小窗
  },
}

contextBridge.exposeInMainWorld('aiDesktop', bridge)

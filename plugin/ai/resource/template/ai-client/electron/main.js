/**
 * AI助手 独立桌面客户端主进程
 *
 * 独立前端工程位于 template/ai-client（Vue 3 + Vite）：
 * - 生产/普通启动：加载本地构建产物 dist/renderer/index.html（不再远程加载站点工作台页面）
 * - 开发模式（--dev）：加载 Vite 开发服务器 config.devServerUrl
 * - serverUrl 仅作为业务 API / WebSocket 服务端地址，通过 preload 注入渲染进程
 * 壳层负责：单实例、窗口、托盘、全局快捷键、原生通知、外链系统浏览器打开、
 * 清除登录态、离线重连页与版本通知。
 */
const {
  app,
  BrowserWindow,
  Notification,
  Tray,
  dialog,
  globalShortcut,
  ipcMain,
  nativeImage,
  session,
  shell,
} = require('electron')
const fs = require('fs')
const path = require('path')
const { buildTrayMenu } = require('./menu')

const DEFAULT_CONFIG = {
  mode: 'standalone',
  serverUrl: 'http://127.0.0.1:8500',
  devServerUrl: 'http://127.0.0.1:5173',
  window: { width: 1280, height: 820, minWidth: 960, minHeight: 640 },
  tray: true,
  globalShortcut: 'Alt+Space',
  openExternalInBrowser: true,
}

const FALLBACK_ICON = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAWklEQVR42u3OMQEAAAgDoJnc1RumBzYgSXfWGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRkZGRnZzQ8PAAFbyvGXAAAAAElFTkSuQmCC'

const DEV_MODE = process.argv.includes('--dev') || Boolean(process.env.AI_DEV_SERVER_URL)

let mainWindow = null
let tray = null
let isQuitting = false
let config = { ...DEFAULT_CONFIG, window: { ...DEFAULT_CONFIG.window } }
let notificationsEnabled = true
let devServerOrigin = ''

function configFilePath() {
  return path.join(app.getPath('userData'), 'config.json')
}

function mergeConfig(...sources) {
  const out = { ...DEFAULT_CONFIG, window: { ...DEFAULT_CONFIG.window } }
  for (const src of sources) {
    if (!src || typeof src !== 'object') continue
    out.mode = 'standalone'
    out.serverUrl = src.serverUrl || out.serverUrl
    out.devServerUrl = src.devServerUrl || out.devServerUrl
    out.tray = src.tray !== undefined ? Boolean(src.tray) : out.tray
    out.globalShortcut = src.globalShortcut !== undefined ? String(src.globalShortcut) : out.globalShortcut
    out.openExternalInBrowser = src.openExternalInBrowser !== undefined ? Boolean(src.openExternalInBrowser) : out.openExternalInBrowser
    if (src.window && typeof src.window === 'object') {
      out.window = { ...out.window, ...src.window }
    }
  }
  return out
}

function readJson(file) {
  try {
    if (!fs.existsSync(file)) return null
    return JSON.parse(fs.readFileSync(file, 'utf8'))
  } catch {
    return null
  }
}

function loadConfig() {
  const packaged = readJson(path.join(__dirname, '..', 'config.json'))
  const user = readJson(configFilePath())
  config = mergeConfig(packaged, user)
  config.window.width = Math.max(960, Number(config.window.width) || 1280)
  config.window.height = Math.max(640, Number(config.window.height) || 820)
  config.window.minWidth = Math.max(800, Number(config.window.minWidth) || 960)
  config.window.minHeight = Math.max(560, Number(config.window.minHeight) || 640)
  config.serverUrl = String(config.serverUrl || '').replace(/\/+$/, '')
  config.devServerUrl = String(config.devServerUrl || '').replace(/\/+$/, '')
  try {
    devServerOrigin = new URL(process.env.AI_DEV_SERVER_URL || config.devServerUrl).origin
  } catch {
    devServerOrigin = ''
  }
  return config
}

function saveUserConfig(patch) {
  const next = { ...(readJson(configFilePath()) || {}), ...patch }
  try {
    fs.mkdirSync(path.dirname(configFilePath()), { recursive: true })
    fs.writeFileSync(configFilePath(), JSON.stringify(next, null, 2), 'utf8')
  } catch (error) {
    console.error('[ai-client] save config failed:', error)
  }
  loadConfig()
}

function isValidServerUrl(value) {
  try {
    const url = new URL(String(value || ''))
    return url.protocol === 'http:' || url.protocol === 'https:'
  } catch {
    return false
  }
}

function rendererEntryFile() {
  return path.join(__dirname, '..', 'dist', 'renderer', 'index.html')
}

function devServerUrl() {
  return process.env.AI_DEV_SERVER_URL || config.devServerUrl
}

function resolveIcon() {
  const iconFile = path.join(__dirname, '..', 'build', 'icon.png')
  if (fs.existsSync(iconFile)) {
    const img = nativeImage.createFromPath(iconFile)
    if (!img.isEmpty()) return img
  }
  try {
    return nativeImage.createFromDataURL(FALLBACK_ICON)
  } catch {
    return nativeImage.createEmpty()
  }
}

function openExternalIfAllowed(rawUrl) {
  const url = String(rawUrl || '')
  if (!/^https?:\/\//i.test(url)) return false
  // 本地 http 服务仅当 serverUrl 同为 http 时允许，其余外链要求 https
  if (url.startsWith('http://') && !String(config.serverUrl || '').startsWith('http://')) {
    return false
  }
  try {
    if (config.openExternalInBrowser) {
      shell.openExternal(url)
      return true
    }
  } catch {
    // ignore
  }
  return false
}

function isAppUrl(rawUrl) {
  const target = String(rawUrl || '')
  if (target.startsWith('file://')) return true
  if (devServerOrigin) {
    try {
      return new URL(target).origin === devServerOrigin
    } catch {
      return false
    }
  }
  return false
}

function showWindow() {
  if (!mainWindow) {
    createWindow()
    return
  }
  if (mainWindow.isMinimized()) mainWindow.restore()
  mainWindow.show()
  mainWindow.focus()
}

function hideWindow() {
  if (mainWindow && !mainWindow.isDestroyed()) mainWindow.hide()
}

function toggleWindow() {
  if (!mainWindow) {
    createWindow()
    return
  }
  if (mainWindow.isVisible() && mainWindow.isFocused()) {
    hideWindow()
  } else {
    showWindow()
  }
}

function showOfflinePage(errorCode, errorDescription) {
  if (!mainWindow || mainWindow.isDestroyed()) return
  const offlineFile = path.join(__dirname, 'offline.html')
  mainWindow.loadFile(offlineFile, {
    query: {
      serverUrl: String(config.serverUrl || ''),
      errorCode: String(errorCode || ''),
      errorDescription: String(errorDescription || ''),
      devMode: DEV_MODE ? '1' : '0',
    },
  })
}

function loadTarget() {
  if (!mainWindow || mainWindow.isDestroyed()) return
  if (!isValidServerUrl(config.serverUrl)) {
    showOfflinePage('invalid-server-url', '服务器地址必须以 http:// 或 https:// 开头')
    return
  }
  if (DEV_MODE) {
    mainWindow.loadURL(devServerUrl()).catch((error) => {
      showOfflinePage('load-failed', String(error && error.message ? error.message : error))
    })
    return
  }
  const entry = rendererEntryFile()
  if (!fs.existsSync(entry)) {
    showOfflinePage(
      'renderer-not-built',
      '未找到独立客户端前端构建产物，请先在 template/ai-client 执行 npm install && npm run build:renderer',
    )
    return
  }
  mainWindow.loadFile(entry).catch((error) => {
    showOfflinePage('load-failed', String(error && error.message ? error.message : error))
  })
}

function navigate(route) {
  const target = String(route || '').trim()
  if (!target) return
  showWindow()
  if (!mainWindow || mainWindow.isDestroyed()) return
  const currentUrl = mainWindow.webContents.getURL() || ''
  if (isAppUrl(currentUrl)) {
    mainWindow.webContents.send('ai:navigate', target)
    return
  }
  loadTarget()
}

function notify(opts) {
  if (!notificationsEnabled) return
  const title = String((opts && opts.title) || 'AI助手').slice(0, 80)
  const body = String((opts && opts.body) || '').slice(0, 120)
  const route = opts && opts.route ? String(opts.route) : ''
  if (!Notification.isSupported()) return
  try {
    const notification = new Notification({ title, body, silent: false, icon: resolveIcon() })
    notification.on('click', () => {
      showWindow()
      if (route) navigate(route)
    })
    notification.show()
  } catch (error) {
    console.error('[ai-client] notify failed:', error)
  }
}

function clearLoginState() {
  if (!session.defaultSession) return
  session.defaultSession
    .clearStorageData({ storages: ['cookies', 'localstorage', 'indexdb', 'cachestorage', 'serviceworkers'] })
    .catch(() => {})
    .finally(() => loadTarget())
}

function registerShortcut() {
  const shortcut = String(config.globalShortcut || '').trim()
  if (!shortcut) return
  try {
    if (globalShortcut.isRegistered(shortcut)) globalShortcut.unregister(shortcut)
    globalShortcut.register(shortcut, toggleWindow)
  } catch (error) {
    console.error('[ai-client] register shortcut failed:', error)
  }
}

function rebuildTrayMenu() {
  if (!tray) return
  tray.setContextMenu(
    buildTrayMenu({
      version: app.getVersion(),
      notificationsEnabled,
      showWindow,
      navigate: (route) => navigate(route),
      toggleNotifications: () => {
        notificationsEnabled = !notificationsEnabled
        rebuildTrayMenu()
      },
      clearLoginState,
      about: () => {
        dialog.showMessageBox({
          type: 'info',
          title: '关于 AI助手',
          message: `AI助手 桌面客户端 v${app.getVersion()}`,
          detail: `业务服务器：${config.serverUrl}\n运行模式：${DEV_MODE ? '开发模式（本地 Vite）' : '独立客户端（本地构建产物）'}\nElectron：${process.versions.electron}`,
        })
      },
      quit: () => {
        isQuitting = true
        app.quit()
      },
    }),
  )
}

function createTray() {
  if (!config.tray || tray) return
  try {
    const icon = resolveIcon()
    tray = new Tray(icon.isEmpty() ? nativeImage.createEmpty() : icon)
    tray.setToolTip('AI助手')
    tray.on('click', showWindow)
    tray.on('double-click', showWindow)
    rebuildTrayMenu()
  } catch (error) {
    console.error('[ai-client] create tray failed:', error)
    tray = null
  }
}

function createWindow() {
  const { width, height, minWidth, minHeight } = config.window
  mainWindow = new BrowserWindow({
    width,
    height,
    minWidth,
    minHeight,
    title: 'AI助手',
    show: false,
    autoHideMenuBar: true,
    backgroundColor: '#f5f6fb',
    icon: resolveIcon(),
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      webSecurity: true,
      spellcheck: false,
      additionalArguments: [
        `--ai-version=${app.getVersion()}`,
        `--ai-server-url=${config.serverUrl}`,
      ],
    },
  })

  mainWindow.once('ready-to-show', () => {
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.show()
      mainWindow.focus()
    }
  })

  mainWindow.on('close', (event) => {
    if (!isQuitting && config.tray) {
      event.preventDefault()
      mainWindow.hide()
    }
  })

  mainWindow.on('closed', () => {
    mainWindow = null
  })

  mainWindow.webContents.on('did-fail-load', (_event, errorCode, errorDescription, validatedURL, isMainFrame) => {
    if (!isMainFrame) return
    if (errorCode === -3) return // ERR_ABORTED：正常跳转/取消
    if (String(validatedURL || '').startsWith('file://')) return
    showOfflinePage(errorCode, errorDescription)
  })

  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    openExternalIfAllowed(url)
    return { action: 'deny' }
  })

  mainWindow.webContents.on('will-navigate', (event, url) => {
    const target = String(url || '')
    if (isAppUrl(target)) return
    event.preventDefault()
    openExternalIfAllowed(target)
  })

  mainWindow.webContents.on('will-attach-webview', (event) => {
    event.preventDefault()
  })

  loadTarget()
}

function registerIpc() {
  ipcMain.on('ai:notify', (_event, opts) => notify(opts))
  ipcMain.on('ai:set-badge', (_event, count) => {
    const n = Math.max(0, Number(count) || 0)
    try {
      if (typeof app.setBadgeCount === 'function') app.setBadgeCount(n)
    } catch {
      // ignore
    }
  })
  ipcMain.on('ai:open-external', (_event, url) => openExternalIfAllowed(url))
  ipcMain.on('ai:retry', () => loadTarget())
  ipcMain.handle('ai:get-config', () => ({
    serverUrl: config.serverUrl,
    version: app.getVersion(),
    platform: process.platform,
  }))
  ipcMain.handle('ai:set-server-url', (_event, rawUrl) => {
    const url = String(rawUrl || '').trim().replace(/\/+$/, '')
    if (!isValidServerUrl(url)) return false
    saveUserConfig({ serverUrl: url })
    registerShortcut()
    // 重建窗口以刷新 preload 注入的 serverUrl，同时保留本地登录态
    const old = mainWindow
    mainWindow = null
    if (old && !old.isDestroyed()) old.destroy()
    createWindow()
    return true
  })
}

function setupPermissions() {
  try {
    session.defaultSession.setPermissionRequestHandler((_webContents, permission, callback) => {
      const allowed = permission === 'notifications'
        || permission === 'clipboard-sanitized-write'
        || permission === 'clipboard-read'
      callback(Boolean(allowed))
    })
  } catch (error) {
    console.error('[ai-client] setup permissions failed:', error)
  }
}

const gotSingleInstanceLock = app.requestSingleInstanceLock()
if (!gotSingleInstanceLock) {
  app.quit()
} else {
  app.on('second-instance', () => {
    showWindow()
  })

  app.whenReady().then(() => {
    loadConfig()
    setupPermissions()
    registerIpc()
    createWindow()
    createTray()
    registerShortcut()

    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) createWindow()
      else showWindow()
    })
  })

  app.on('before-quit', () => {
    isQuitting = true
    try {
      globalShortcut.unregisterAll()
    } catch {
      // ignore
    }
    if (tray) {
      tray.destroy()
      tray = null
    }
  })

  app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') {
      isQuitting = true
      app.quit()
    }
  })
}

# AI助手 独立桌面客户端（Electron + 本地前端）

桌面客户端拥有**独立前端工程**（Vue 3 + Vite，位于 `src/`，构建到 `dist/renderer/`），不再远程加载 `template/web` 中的站点工作台页面。`serverUrl` 仅作为业务 API（`/api/*`）与 WebSocket（`/ws/ai`）服务端地址。

客户端内置：

- **登录**：账号密码登录（`POST /api/auth/login`），登录态持久化在本机，401 自动回登录页；支持修改服务器地址。
- **工作台**：对话、文件处理、报表分析、文档写作、任务中心、右侧多标签预览 / 网页标签；侧栏登录后头像固定在底部，点击弹出账号菜单。
- **个人中心**（`/profile`）：头像上传、昵称/性别/生日/简介、账号信息、修改密码。
- **外观设置**（`/appearance`）：浅色 / 深色 / 跟随系统、5 种强调色、默认收起侧边栏。

## 目录结构

```
template/ai-client/
├─ index.html                 # 本地前端入口
├─ vite.config.mts            # base './'，输出 dist/renderer
├─ tsconfig.json              # 独立类型检查
├─ src/
│  ├─ main.ts  App.vue  router.ts   # hash 路由：/login /workspace /profile /appearance
│  ├─ config.ts               # serverUrl/API/token/资源URL/WS/desktop 桥
│  ├─ api/                    # fetch 封装（Bearer token）+ ai/member 接口
│  ├─ stores/                 # session（登录态） + appearance（外观偏好）
│  ├─ views/                  # 按模块分组：login/ profile/ appearance/ workspace/
│  │                          #   每个模块含路由页面与一级面板（workspace/ 内含 home/chat/files 等面板）
│  ├─ components/             # 跨视图复用组件：侧栏/对话/输入/预览/编辑器/settings-shell 等
│  ├─ composables/            # use-workbench
│  ├─ data/workbench/         # 模板/模式模块（modes/gallery/icons/server-contract/localization/fallbacks）
│  ├─ utils/
│  └─ styles/base.css         # 主题 token / 强调色 / 深色
├─ electron/
│  ├─ main.js                 # 主进程：本地 dist / devServer / 托盘 / 快捷键 / 通知 / 导航守卫 / IPC
│  ├─ preload.js              # window.aiDesktop（含 serverUrl）
│  ├─ menu.js                 # 托盘菜单
│  └─ offline.html            # 开发服务器不可达或未构建时的重连/改地址页
├─ config.json                # 默认配置（serverUrl / devServerUrl / 窗口 / 托盘 / 快捷键）
├─ build/                     # 图标等打包资源
└─ package.json
```

## 配置

`config.json`（包内默认值，运行时可被 `{userData}/config.json` 覆盖）：

```json
{
  "mode": "standalone",
  "serverUrl": "http://127.0.0.1:8500",
  "devServerUrl": "http://127.0.0.1:5173",
  "window": { "width": 1280, "height": 820, "minWidth": 960, "minHeight": 640 },
  "tray": true,
  "globalShortcut": "Alt+Space",
  "openExternalInBrowser": true
}
```

- `serverUrl` 必须以 `http://` 或 `https://` 开头；生产建议 `https://`（前端自动连接 `wss://{host}/ws/ai`）。
- 登录页底部「服务器设置」与离线页都可修改 `serverUrl`，写入用户数据目录 `config.json` 并重建窗口立即生效。
- `tray=true` 时关闭窗口最小化到托盘；`globalShortcut` 为空串则禁用全局快捷键。

## 开发与打包

```bash
cd template/ai-client
pnpm install

# 生产模式：先构建本地前端，再启动 Electron 加载 dist/renderer
pnpm build:renderer
pnpm start

# 开发模式：两个终端
pnpm dev:renderer   # Vite dev server http://127.0.0.1:5173
pnpm dev            # electron . --dev（加载 devServerUrl）

pnpm typecheck      # vue-tsc 类型检查
pnpm pack           # 构建前端 + 生成未打包目录（release/）
pnpm dist           # 构建前端 + 生成安装包（Windows nsis / macOS dmg / Linux AppImage）
```

> 该目录由 `backend/plugin/ai/config/info.php` 的 `standalone_templates` 声明，安装/卸载插件时由 `Install.php` 复制/移除，`madong-plugin:transfer ai resource` 负责同步插件源模板（`dist/`、`node_modules/`、`release/` 不同步）。

## 页面桥接 API（`window.aiDesktop`）

| 成员 | 说明 |
|---|---|
| `isDesktop` / `version` / `platform` / `serverUrl` | 能力探测、壳版本、平台与业务服务端地址 |
| `notify({ title, body, route? })` | 原生通知；点击聚焦窗口并定位路由 |
| `setBadge(count)` | 任务栏角标数量（0 清除） |
| `openExternal(url)` | 仅 http(s) 外链交给系统浏览器打开 |
| `onNavigate(cb)` | 托盘/通知点击要求页面跳转，返回取消函数 |
| `getConfig()` | 读取 `{ serverUrl, version, platform }` |
| `retry()` / `setServerUrl(url)` | 离线页重试与保存服务器地址（重建窗口） |

## 服务端要求

- 复用站点会员接口：`/api/auth/login`、`/api/auth/logout`、`/api/member/user-info`、`/api/member/user/update`、`/api/member/user/avatar`、`/api/member/user/change-password`，以及 `/api/ai/*` 与 `/ws/ai`。
- 服务端需允许跨域（madong 默认 `AllowCrossOriginMiddleware` 已允许 `Authorization/Content-Type` 与 `GET/POST/PUT/DELETE/OPTIONS`）。
- 生产 Nginx 需同时反代 HTTP 与 `/ws/ai`（WebSocket Upgrade），详见 `backend/plugin/ai/resource/docs/01-安装与配置.md`。

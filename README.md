# Madong Admin GO

[English](README.en.md) | 简体中文

文档地址：https://madong-code.github.io/madong-go-manual/

Madong Admin GO 是基于 [laravel/go](https://github.com/laravel/go)（`0.x`）与
`go.laravel.com v0.7.0` 构建的 laravel-go 实现；接口契约支持配套管理端与前台前端模板，
提供后台 API、前台 `/api/*` 接口、安装向导、多套 UI、内置 MCP 与 AI 工作台：

- `/adminapi/*` 后台 JSON API、`/api/*` 前台接口（81 条，含会员 JWT）与 `/up` 健康检查
- `/install/*` 安装向导、`/upload/*` 文件访问
- 多 UI：`single` / `aura` 管理端、`web` Nuxt 会员端、`ai-client` 独立 AI 工作台客户端与 `install` 安装 SPA
- `/mcp` 内置 MCP 服务（Streamable HTTP + STDIO，基于 `github.com/modelcontextprotocol/go-sdk/mcp`）
- `plugin/ai` 内置 AI 工作台（对话、专家与知识库、任务编排、模型管理、沙盒执行）
- 数据库支持 MySQL/MariaDB、PostgreSQL、SQLite，由 `DATABASE_URL` scheme 选择驱动

## 演示环境

| 项目 | 地址 / 凭据 |
| --- | --- |
| 后台演示地址 | https://demo-go.madong.tech/admin |
| 管理员账号 | `admin` |
| 管理员密码 | `123456` |
| 健康检查 | https://demo-go.madong.tech/up |
| 本地联调地址 | http://127.0.0.1:8500/admin（后端内置 SPA；开发模式 http://127.0.0.1:5501） |

## 核心能力

### 多 UI 支持

后端通过静态 SPA 与编译期模板落盘同时承载多套界面，可在 `madong-download:template` 时选择管理端风格：

| UI | 来源模板 | 落地目录 | 后端服务 / 说明 |
| --- | --- | --- | --- |
| `single` 管理端（默认） | `madong-single` | `template/admin` → `public/admin` | `/admin` SPA，Vue Vben Admin 契约 |
| `aura` 管理端（可选） | `madong-aura` | `template/admin` → `public/admin` | `--admin-variant=aura` 切换，同样落到 `template/admin` |
| `web` 会员端 | `web-nuxt` | `template/web` | Nuxt 前台，对接 `/api/*` 81 条接口 |
| `ai-client` AI 工作台 | `plugin/ai` 内置模板 | `template/ai-client` | 独立客户端，对接 `/api/ai/*` 与 `ws/ai` |
| 安装向导 | 共用安装前端 | `public/install` | `/install` SPA + `/adminapi/install/*` |

切换管理端 UI 只需重拉模板并构建：

```bash
bash scripts/cli.sh madong-download:template --admin-variant=aura --force
pnpm --dir ../template/admin build
```

默认变体与镜像也可在 `config/install.json` 的 `install.download` 中配置，或用 `MADONG_INSTALL_ADMIN_VARIANT`、`MADONG_INSTALL_DOWNLOAD_MIRROR` 覆盖。

### 内置 MCP

MCP 协议内核位于 `core/mcp/`（不依赖 `apps/`），业务注册在 `apps/admin/mcp/`，配置见 `config/mcp.json`：

- 传输：`POST/GET/DELETE /mcp`（Streamable HTTP）与 `madong-mcp:serve`（STDIO），另提供 `madong-mcp:list`、`madong-mcp:call`。
- 内置 6 个工具：`cache_clear`、`config_read`、`admin_account_query`、`db_query`、`job_trigger`、`tool_catalog`；对应 5 个 `mcp:*` 权限码，`db_query` 为受限只读查询。
- 插件可通过 `core/mcp.Register` 从 `plugin/<key>/internal/mcp/` 注册工具（如 `demo` 的 `demo_notes_count`），随 `bootstrap/plugin_imports.go` 编译期烘焙。
- 鉴权：支持 `X-Mcp-Api-Key`（开发默认 `dev-editor-key-local`，生产请在 `config.local.json` 覆盖）或 `Authorization: Bearer <jwt>`，工具可见性遵循权限码。

### AI 工作台（`plugin/ai`）

内置示例级完整插件 `ai`（`AI助手` v1.0.2，31 张 `ai_*` 表，单表对应一个模型文件），提供前台 AI 工作台与后台 AI 助手：

- 前台 `/api/ai/*` 与 `ws/ai`：独立客户端 `template/ai-client` 的会话、消息、文件、专家/团队、工作区与任务调用，配套 CORS 规则由插件自行声明。
- 后台 `/adminapi` 管理面：任务编排与流程设计器、专家管理、知识库、工具与命令、模型管理、用量统计、操作审计与参数设置。
- 运行支撑：实时发布订阅与队列 worker、沙盒代码执行、MCP 连接器、插件命令 `madong:ai:secret`（轮换 `.env` 中模型 API Key 加密主密钥 `AI_SECRET_KEY`）。

## 上游与同步

`https://github.com/madong-code/madong-admin-go.git` 基于 `laravel/go` 的 `0.x` 分支
（`upstream`）。仓库 Git 历史完整保留了上游提交与贡献者信息，在此之上叠加 Madong Admin GO 应用实现。

框架版本通过 `go.mod` 中的 `go.laravel.com` 独立跟踪，与上游骨架解耦；骨架本身的变更
从 `upstream` 对照后按需合并：

```bash
git fetch upstream
git log --oneline main..upstream/0.x   # 查看上游新增提交
git merge upstream/0.x                 # 可选；目录结构已分化，需按需处理冲突
go get go.laravel.com@latest
go mod tidy
go build ./... && go test ./...
```

`origin` 指向本仓库；`upstream` 仅作为 Laravel Go 骨架的只读参考。

## 构建与运行

```bash
go build ./...
bash scripts/cli.sh route:list
bash scripts/cli.sh serve   # HTTP :8500（数据库与地址见 .env 中的 DATABASE_URL / APP_URL）
go test ./...
```

`scripts/cli.sh` 是开发命令入口：调用 `scripts/gen_plugin_imports.sh` 自动发现插件 Go 包，
再执行 `GOWORK=off go run . "$@"`，无需预先构建 `madong.exe`；
`madong.exe` 仅由 `scripts/build-binary.sh` 在发布时生成。

需要 Go 1.27+ 且 `go` 在 `PATH` 中，`scripts/cli.sh` 也会探测 `../.tools/go/bin`；
使用自定义工具链时，执行原生 `go` 命令前请设置 `GOROOT` 与 `PATH`。

### 构建发布二进制

`scripts/build-binary.sh` 负责完整发布构建：生成插件 Go 导入、拷贝插件 Vue 页面到
`template/admin/src/plugin/`、执行 `pnpm --dir template/admin build` 并把产物复制到
`public/admin`，最后构建当前平台的可执行文件 `madong.exe`。交叉编译前先运行一次该脚本，
确保 `public/admin`、`public/install` 与 `bootstrap/plugin_imports.go` 已就绪。

在 `backend/` 下构建各平台独立二进制（无需 Node/pnpm）：

```bash
# Windows（当前平台）
go build -o madong.exe .

# Linux amd64（1Panel / 常见云服务器，静态链接）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o madong_linux_amd64 .

# Linux arm64（ARM 服务器）
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o madong_linux_arm64 .

# macOS Apple Silicon
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o madong_darwin_arm64 .
```

发布包需将二进制与以下目录/文件放在同一运行目录：

```text
madong_linux_amd64
.env
config/
public/admin/          # /admin 后台 SPA
public/install/        # /install 安装向导 SPA
public/logo.png
public/favicon.ico
plugin/ai/             # 含 config、resource 与静态资源
plugin/demo/
storage/
```

- 前端 SPA 从磁盘 `public/admin`、`public/install` 读取，不嵌入二进制；编译进二进制的仅
  是 Go 代码与 `apps/admin/views`、`apps/admin/lang`、`apps/admin/routes/routes_meta.json`
  等 `//go:embed` 资源，因此发布包必须携带上述 `public/` 目录。
- 二进制运行目录及其上级不能存在 `go.mod`，否则 `config.Root()` 会向上定位到源码目录，
  读错 `.env` 与 `config/`。
- 二进制模式下建议在 `config.local.json` 设置 `{"plugin":{"mode":"binary"}}`
  （或环境变量 `MADONG_PLUGIN_MODE=binary`），跳过模板落盘。
- 容器内需监听 `0.0.0.0` 才能被宿主机端口映射访问；程序会自动检测容器环境，也可用
  `SERVER_HOST=0.0.0.0`、`SERVER_PORT=8500`（或 `serve --host 0.0.0.0 --port 8500`）指定。
- 1Panel 部署步骤见 [manual/guide/deploy/1panel.md](../manual/guide/deploy/1panel.md)。

## 容器部署

项目根目录内置 `docker-compose.yml`、`.dockerignore` 与 `backend/Dockerfile`（MySQL 8.0 + 应用），以项目根为构建上下文：

```bash
cd ..
docker compose up --build -d
# 首次访问 http://localhost:8500/install 完成安装向导
```

镜像构建阶段执行 `scripts/build-binary.sh`，安装 `template/admin` 依赖、烘焙插件 Vue 页面、构建 SPA 与 Go 二进制；运行时把 `./template/{admin,web,ai-client}` 挂载到容器的 `/opt/madong/template/*`，因此 `docker compose exec -T madong madong madong-download:template` 等命令可直接管理宿主机模板。数据持久化在 `mysql_data` 与 `madong_storage` 命名卷中；生产环境须通过环境变量或 `--env-file` 覆盖 `APP_KEY`、`JWT_SECRET` 与 MySQL 密码。详细说明见 [manual/guide/deploy/docker.md](../manual/guide/deploy/docker.md)。

## 目录结构

按应用分组的四层架构（单租户，无 `apps/platform`）。`bootstrap/app.go` 通过
`laravel.Options` 安装 `install`、`api`、`admin` 三个 `laravel.Package`，
设置 API 前缀 `/adminapi` 与健康检查 `/up`，并在装配前执行 `config.Load()`、
`shared.RegisterTranslations()` 与 `ApplyPluginExtensions()`。

```text
.
├── main.go                      入口，调用 bootstrap.Options()
├── go.mod / go.sum              module madong，依赖 go.laravel.com v0.7.0
├── go.work / go.work.sum        workspace：. 与 ./plugin
├── AGENTS.md                    架构与开发约定
├── .agents/skills/              内置 Agent 技能
├── bootstrap/app.go             应用装配（Packages / Routes / Drivers）
├── apps/
│   ├── admin/                   后台 /adminapi/*（admin.go、routes.go 薄门面 + routes/ 按域归档、
│   │                            web.go；handlers/、services/、mcp/、jobs/、listeners/、lang/）
│   ├── api/                     前台 /api/* 81 条端点（api.go、routes.go 薄门面 + routes/ 按域归档、
│   │                            middleware/member.go、handlers/、services/、lang/）
│   ├── install/                 安装向导（install.go、routes.go、web.go；
│   │                            handlers/install/、services/install/、lang/）
│   ├── commands/                命令中心（commands.go、schedule.go、registry/、internal/cmdutil/；
│   │                            config/、install/、make/、metadata/、maintenance/、plugin/ 分组）
│   └── shared/                  公共代码（shared.go、current_user.go、static.go；
│                                middleware/、models/、enum/、morph/）
├── core/
│   ├── crud/                    通用 CRUD 与输出格式化
│   ├── foundation/              captcha/、enums/、envelope/、jwt/、query/、rsa/、snowflake/、sse/、tree/
│   ├── lang/                    应用语言包注册
│   ├── mcp/                     MCP 协议核心与编译期工具注册表
│   └── plugin/                  插件引擎（安装、卸载、同步、菜单、迁移、市场、批量打包等）
├── config/                      app.json、install.json、mcp.json、review.json、config.go
├── database/
│   ├── migrations/              9 个基线迁移（users、cache、jobs、system、member、generate、web、review、frontend_member）
│   ├── schema/                  表结构定义
│   └── seeders/                 种子数据与 data/ JSON
├── lang/                        框架兜底语言包（zh_CN/、en/）
├── plugin/
│   ├── go.mod / go.sum          madong/plugin workspace 模块
│   ├── ai/                      内置 AI 工作台插件（31 张 ai_* 表、AI 客户端模板、前台/后台 API）
│   └── demo/                    示例插件（register.go、config/、internal/、public/、resource/）
├── public/                      admin/、install/ 静态 SPA 及 favicon.ico、logo.png
├── scripts/                     cli.sh、build-binary.sh、check.sh、dev.sh、gen_plugin_imports.sh 等
├── storage/                     运行时状态（plugin/、install.lock、framework/、logs/）
└── tests/                       tests.go、feature/、fixtures/golden/
```

分层约定：

1. 入口层：`apps/<app>/routes.go` 薄门面 + `apps/<app>/routes/` 按域归档、`web.go`、`apps/shared/middleware/`
2. 表现层：`apps/<app>/handlers/` —— 请求解析、校验与 `envelope` 响应，不直接调用 `db.Table`
3. 应用/领域层：`apps/<app>/services/` —— 业务逻辑与数据库查询；CLI 命令、任务与监听器直接调用 `services/`
4. 数据与基础设施层：`apps/shared/models/`、`apps/shared/enum/`、`database/`、`core/`、`config/`、`lang/`

`/install` 向导从 `public/install` 以静态 SPA 方式提供共用安装前端
（`https://github.com/madong-code/install`），其 JSON/SSE 接口位于 `/adminapi/install/*`。
`apps/admin/`、`apps/api/`、`apps/install/` 各自维护 `lang/{zh_CN,en}` 语言包，
根目录 `lang/` 提供框架兜底文案。

`core/mcp/` 不依赖 `apps/`；`apps/admin/mcp/` 注册 6 个内置工具
（`cache_clear`、`config_read`、`admin_account_query`、`db_query`、`job_trigger`、`tool_catalog`）
及 HTTP/STDIO 传输，`apps/admin/services/mcp/db_query.go` 实现受限只读查询，
插件通过 `init()` 中的 `coremcp.Register` 从 `plugin/<key>/internal/mcp/` 注册工具。
MCP 配置位于 `config/mcp.json`，支持 `config.local.json` 与 `MADONG_MCP_*` 环境变量覆盖；
更多架构约定见 `AGENTS.md`。

### 演示环境（Playground）

`config/playground.json` 与全局中间件 `Playground` 提供演示/沙盒环境保护：
**默认关闭**，`PLAYGROUND_ENABLE=true`（或 `MADONG_PLAYGROUND_ENABLE=true`，两者同时存在时后者优先）才开启。开启后：

- 默认方法 `PUT`/`POST`/`DELETE` 命中 `routes`（菜单、字典、回收站、系统配置、定时任务、限流、插件市场、Web 终端、AI 模型/知识库/流程等）即被拦截，返回 `{"code":-1,"msg":"演示环境,不支持当前操作"}`。
- `route_methods` 按路由单独指定方法：`GET /adminapi/terminal`、插件 `install`/`uninstall`/`dependencies/install` 等 SSE 接口返回 `text/event-stream` 的 `event: error` 帧；`/system/admin`、`/system/role`、`/system/dept`、`/system/post` 只拦 `DELETE`，新增与编辑仍可用。
- `bypass_uids` 默认 `[1]`（内置超级管理员）不受限制；未登录或令牌无效的请求不拦截，继续由 `JWTAuth` 返回 401。
- 规则可用 `config.local.json` 的 `playground` 段覆盖，`message` 可自定义提示文案。

插件 Go 代码放在 `plugin/<key>/internal/`（`handlers/`、`services/`、`models/`、`middleware/`、
`routes/`、`commands/`、`enum/`、`lang/`、`mcp/`），与 `config/`、`resource/` 同级；
Go 的 `internal` 规则阻止宿主与其他插件导入插件内部包，跨插件交互需通过 `core/plugin` 注册或共享数据表。
可写运行时状态位于 `storage/plugin/`。

## 命令

开发命令直接从源码运行，无需预构建 `madong.exe`：

```bash
bash scripts/cli.sh list
bash scripts/cli.sh madong-plugin:sync --keys demo
bash scripts/cli.sh madong-plugin:export demo
bash scripts/cli.sh madong-plugin:batch-build --all
bash scripts/cli.sh madong-mcp:list
bash scripts/cli.sh madong-mcp:call tool_catalog '{"keyword":"demo"}'
bash scripts/cli.sh serve --port 8500
```

框架命令按功能分组（`config`、`install`、`make`、`metadata`、
`maintenance`、`plugin`）放在 `apps/commands/<group>/`；每组在 `init()` 中注册到
`apps/commands/registry`，根 `apps/commands` 包作为门面空导入所有分组。
应用模块通过 `commands.Register` 注册，内置插件通过 `core/plugin.RegisterCommands` →
`commands.RegisterPlugin` 注册。CLI 命令与 crontab 白名单进程内目标共用同一注册表，
不执行 shell 字符串。`madong-mcp:serve`、`madong-mcp:list`、`madong-mcp:call`
在 `apps/admin/mcp/stdio.go` 注册；终端白名单命令目录（`/adminapi/terminal/*`，
4 组 / 13 个固定 key）位于 `apps/admin/handlers/devtools/terminal` 与
`apps/admin/services/devtools/terminal`。

`madong.exe` 是 `bash scripts/build-binary.sh` 生成的当前平台发布二进制，
其名称与 Go `module` 名无关；跨平台构建见「构建发布二进制」。

### 前端模板与平台地址

使用 `madong-download:template` 拉取配套前端模板，默认镜像 `github`、分支 `main`、
方式 `git`，可通过 `--mirror`、`--branch`、`--method`、`--force` 覆盖：

```bash
bash scripts/cli.sh madong-download:template                       # admin + web
bash scripts/cli.sh madong-download:template --admin-variant=aura --force
bash scripts/cli.sh madong-download:template --mirror=gitee --method=zip --force
```

模板与平台仓库地址对照（对应 `config/install.json` 的 `install.download.mirrors`）：

| 模板 / 用途 | 落地路径 | GitHub 官方源 | Gitee 国内镜像 | GitCode 国内镜像 |
| --- | --- | --- | --- | --- |
| single（管理端） | `template/admin` | https://github.com/madong-code/madong-single.git | https://gitee.com/motion-code/madong-single.git | https://gitcode.com/motion-code/madong-single.git |
| aura（管理端） | `template/admin` | https://github.com/madong-code/madong-aura.git | https://gitee.com/motion-code/madong-aura.git | https://gitcode.com/motion-code/madong-aura.git |
| web（前台） | `template/web` | https://github.com/madong-code/web-nuxt.git | https://gitee.com/motion-code/web-nuxt.git | https://gitcode.com/motion-code/web-nuxt.git |
| ai-client（AI 工作台） | `template/ai-client` | 随 `plugin/ai` 内置分发（`standalone_templates.ai-client`） | — | — |

Agent 技能已内置在 `.agents/skills/`，无需单独下载。

### 重拉源码到安装

`madong-download:template` 只负责前端模板，不下载后端源码。从零或从旧版本重拉源码并进入安装向导的完整流程：

```bash
# 1. 获取 / 更新后端源码（https://github.com/madong-code/madong-admin-go.git）
git clone https://github.com/madong-code/madong-admin-go.git
cd madong-admin-go && git pull            # 已有源码时直接重拉

# 2. 进入 backend，按所选 UI 重拉前端模板（目标已存在时加 --force）
cd backend
bash scripts/cli.sh madong-download:template --force --admin-variant=single
# 或切换 aura 管理端：--admin-variant=aura；国内源加 --mirror=gitee --method=zip

# 3. 启动服务并打开安装向导
bash scripts/cli.sh serve --port 8500
# 浏览器访问 http://127.0.0.1:8500/install
```

- `--method=git`（默认）在已有仓库目录执行 `git pull origin <branch>`，否则先克隆到临时目录再替换，避免半成品落盘；`--method=zip` 按镜像归档模板下载并安全解压。
- 安装向导通过 `/adminapi/install/*` 匿名接口驱动 SSE 安装，支持 MySQL/MariaDB、PostgreSQL、SQLite；`install.lock` 写入 `backend/storage/install.lock`。重复安装前需先移除锁文件或设置 `APP_ALLOW_INSTALL=true`。
- 环境检测 `GET /adminapi/install/environment` 为只读，不会自动创建 `.env` 或目录；`config/install.json` 的 `install.env` 与 `MADONG_INSTALL_*` 可控制应用根目录锚定、目录自动创建与生产环境操作守卫。

ZIP 归档下载地址模板（`archive_templates`，`{path}` 为仓库路径、`{branch}` 为分支）：

| 平台 | 归档 URL 模板 |
| --- | --- |
| GitHub | `https://github.com/{path}/archive/refs/heads/{branch}.zip` |
| Gitee | `https://gitee.com/{path}/repository/archive/{branch}.zip` |
| GitCode | `https://gitcode.com/{path}/archive/{branch}.zip` |

镜像、仓库、模板路径与归档模板均在 `config/install.json` 配置，可通过
`config.local.json` 或 `MADONG_INSTALL_*` 环境变量覆盖；扩展平台时只需在
`mirrors` 中追加同结构的仓库映射，并在上表补充对应列。

## 插件管理

插件源码、包生命周期与批量操作位于 `core/plugin/`，HTTP 接口在 `apps/admin/handlers/plugin/`，
CLI 命令在 `apps/commands/plugin/`：

| 操作 | Admin API | CLI |
| --- | --- | --- |
| 同步源 | `POST /adminapi/plugin/sync` | `madong-plugin:sync` |
| 单插件安装 / 卸载 | `GET /adminapi/plugin/{key}/install?source=local\|remote`、`GET /adminapi/plugin/{key}/uninstall`（SSE） | `madong-plugin:install`、`madong-plugin:uninstall` |
| 批量安装 / 卸载 | `POST /adminapi/plugin/batch-install`、`POST /adminapi/plugin/batch-uninstall`（SSE，`keys` 或 `ids`） | `madong-plugin:batch-install`、`madong-plugin:batch-uninstall` |
| 导出单个插件 zip | `GET /adminapi/plugin/{key}/export` | `madong-plugin:export KEY [--out]` |
| 全选/多选打包 zip | `POST /adminapi/plugin/develop/batch-build` 或 `POST /adminapi/plugin/batch-build` | `madong-plugin:batch-build [--keys\|--all]` |
| 下载批量包 | `GET /adminapi/plugin/batch-download?file=batch_*.zip` | — |

Zip 产物与发布描述文件写入 `storage/plugin/`（`<key>.zip`、`<key>.release.json`、
`batch_<timestamp>.zip`），始终遵循插件的 `.gitignore` 列表（排除 `config/installed.json`）。
两条批量 SSE 流程都会为每个插件发送 `progress` 事件，并在最后发送一个 `completed` 事件，
避免共用前端提前终止。`GET /adminapi/plugin/{key}/check-environment` 与
`GET /adminapi/plugin/check-environment?code=...` 均受支持。

## 接口约定

成功响应：HTTP 200 `{"code":0,"msg":"...","data":...}`；失败 `code:-1`
（鉴权失败返回 401/403）。分页数据：`{"items":[...],"total":n,"page":n,"limit":n}`。
超过 15 位的雪花 ID 序列化为字符串。鉴权请求携带 `Authorization: Bearer <jwt>`；
SSE 流通过 `?token=Bearer%20...` 传递令牌。

MCP：`POST/GET/DELETE /mcp`（Streamable HTTP）与 `madong-mcp:serve`（STDIO）提供
6 个内置工具及插件注册工具。使用 `X-Mcp-Api-Key`（开发默认值 `dev-editor-key-local`）
或 `Authorization: Bearer <jwt>` 鉴权；工具可见性遵循 `mcp:*` 权限码。

前端开发：`cd ../template/admin && pnpm dev`（`VITE_NITRO_MOCK=false` 已将 `/adminapi`
指向 `127.0.0.1:8500`）；`../template/admin/dist` 的生产构建产物由 `/admin` 提供服务。
会员端 `cd ../template/web && pnpm dev` 对接 `/api/*`；AI 工作台客户端位于 `../template/ai-client`，
对接 `plugin/ai` 的 `/api/ai/*` 与 `ws/ai`。

## 提交规范

后端提交采用 Conventional Commits 类型前缀，格式为 `<type>: <中文简述>`，**无需 scope**
（不要写 `feat(plugin): ...`、`docs(files): ...` 这类带括号 scope 的标题），提交信息直接使用中文。

- 类型：`feat`、`fix`、`docs`、`refactor`、`chore`、`test`、`perf`、`build`、`ci`、`revert`。
- 标题简明描述改动，句末不加标点；动机、兼容性或破坏性变更写在正文。
- 提交前执行 `bash scripts/check.sh`（gofmt、插件导入、vet、build、test、依赖边界与目录门禁）。

示例：

```text
feat: 实现云存储上传驱动与对象存在性去重
feat: 支持插件独立客户端端点安装与卸载
docs: 补充云存储驱动与去重校验说明
chore: 忽略插件包与本地测试脚本
```

## 许可证

本项目基于 [Apache License 2.0](LICENSE) 开源；上游 `laravel/go` 与配套前端模板各自保留原有许可。

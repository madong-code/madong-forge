# Madong Forge

[English](README.en.md) | 简体中文

Madong Forge 是基于 [laravel/go](https://github.com/laravel/go)（`0.x`）与
`go.laravel.com v0.7.0` 构建的 laravel-go 实现；接口契约同步支持 madong PHP 版前端模板，
面向 Vue Vben Admin 前端提供后台 API、安装向导、静态资源服务与 MCP 能力：

- `/adminapi/*` JSON API 与 `/up` 健康检查
- `/install/*` 安装向导、`/upload/*` 文件访问
- `/admin/*` 前端 SPA 静态服务（配套前端位于 `../template/admin`，即 `madong-single`）
- `/mcp` MCP 服务（Streamable HTTP + STDIO，基于 `github.com/modelcontextprotocol/go-sdk/mcp`）

## 上游与同步

`https://github.com/madong-code/madong-forge.git` 基于 `laravel/go` 的 `0.x` 分支
（`upstream`）。仓库 Git 历史完整保留了上游提交与贡献者信息，在此之上叠加 Madong Forge 应用实现。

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
│   ├── admin/                   后台 /adminapi/*（admin.go、routes.go、web.go、dispatch.go、
│   │                            plugin_routes.go；handlers/、services/、mcp/、jobs/、listeners/、lang/）
│   ├── api/                     前台站点 API（api.go、routes.go、dispatch.go、plugin_routes.go；
│   │                            handlers/web/、services/web/、lang/）
│   ├── install/                 安装向导（install.go、routes.go、web.go；
│   │                            handlers/install/、services/install/、lang/）
│   ├── commands/                命令中心（commands.go、schedule.go、registry/、internal/cmdutil/；
│   │                            config/、install/、make/、metadata/、maintenance/、plugin/ 分组）
│   └── shared/                  公共代码（shared.go、current_user.go、static.go；
│                                middleware/、models/、enum/）
├── core/
│   ├── crud/                    通用 CRUD 与输出格式化
│   ├── foundation/              captcha/、enums/、envelope/、jwt/、query/、rsa/、snowflake/、sse/、tree/
│   ├── lang/                    应用语言包注册
│   ├── mcp/                     MCP 协议核心与编译期工具注册表
│   └── plugin/                  插件引擎（安装、卸载、同步、菜单、迁移、市场、批量打包等）
├── config/                      app.json、install.json、mcp.json、config.go
├── database/
│   ├── migrations/              users、cache、jobs、system、member、generate、web、review 表迁移
│   ├── schema/                  表结构定义
│   └── seeders/                 种子数据与 data/ JSON
├── lang/                        框架兜底语言包（zh_CN/、en/）
├── plugin/
│   ├── go.mod / go.sum          madong/plugin workspace 模块
│   └── madong_demo/             示例插件（register.go、config/、internal/、public/、resource/）
├── public/                      admin/、install/ 静态 SPA 及 favicon.ico、logo.png
├── scripts/                     cli.sh、build-binary.sh、check.sh、dev.sh、gen_plugin_imports.sh 等
├── storage/                     运行时状态（plugin/、install.lock、framework/、logs/）
└── tests/                       tests.go、feature/、fixtures/golden/
```

分层约定：

1. 入口层：`apps/<app>/routes.go`、`web.go`、`dispatch.go`、`plugin_routes.go`、`apps/shared/middleware/`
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

插件 Go 代码放在 `plugin/<key>/internal/`（`handlers/`、`services/`、`models/`、`middleware/`、
`routes/`、`commands/`、`enum/`、`lang/`、`mcp/`），与 `config/`、`resource/` 同级；
Go 的 `internal` 规则阻止宿主与其他插件导入插件内部包，跨插件交互需通过 `core/plugin` 注册或共享数据表。
可写运行时状态位于 `storage/plugin/`。

## 命令

开发命令直接从源码运行，无需预构建 `madong.exe`：

```bash
bash scripts/cli.sh list
bash scripts/cli.sh madong-plugin:sync --keys madong_demo
bash scripts/cli.sh madong-plugin:export madong_demo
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

`madong.exe` 是 `bash scripts/build-binary.sh` 生成的发布二进制
（等价于 `go build -o madong.exe .`），其名称与 Go `module` 名无关。

### 前端模板与平台地址

使用 `madong-download:template` 拉取配套前端模板，默认镜像 `github`、分支 `main`、
方式 `git`，可通过 `--mirror`、`--branch`、`--method`、`--force` 覆盖：

```bash
bash scripts/cli.sh madong-download:template              # admin + web
bash scripts/cli.sh madong-download:template --mirror=gitee --method=zip --force
```

模板与平台仓库地址对照（对应 `config/install.json` 的 `install.download.mirrors`）：

| 模板 / 用途 | 落地路径 | GitHub 官方源 | Gitee 国内镜像 | GitCode 国内镜像 |
| --- | --- | --- | --- | --- |
| single（管理端） | `template/admin` | https://github.com/madong-code/madong-single.git | https://gitee.com/motion-code/madong-single.git | https://gitcode.com/motion-code/madong-single.git |
| aura（管理端） | `template/admin` | https://github.com/madong-code/madong-aura.git | https://gitee.com/motion-code/madong-aura.git | https://gitcode.com/motion-code/madong-aura.git |
| web（前台） | `template/web` | https://github.com/madong-code/web-nuxt.git | https://gitee.com/motion-code/web-nuxt.git | https://gitcode.com/motion-code/web-nuxt.git |

Agent 技能已内置在 `.agents/skills/`，无需单独下载。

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
指向 `127.0.0.1:8500`）。`../template/admin/dist` 的生产构建产物由 `/admin` 提供服务。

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

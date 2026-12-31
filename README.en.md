# Madong Admin GO

[简体中文](README.md) | English

Madong Admin GO is a laravel-go implementation built on
[laravel/go](https://github.com/laravel/go) (`0.x`) and `go.laravel.com v0.7.0`.
Its API contract supports companion admin and public frontend templates, providing
backend APIs, an install wizard, static asset serving and MCP capabilities for
Vue Vben Admin front ends:

- `/adminapi/*` JSON API and `/up` health check
- `/install/*` install wizard and `/upload/*` file access
- `/admin/*` SPA static service (companion front end in `../template/admin`, `madong-single`)
- `/mcp` MCP service (Streamable HTTP + STDIO, built on `github.com/modelcontextprotocol/go-sdk/mcp`)

## Demo

| Item | Address / Credentials |
| --- | --- |
| Admin demo URL | https://demo-go.madong.tech/admin |
| Admin username | `admin` |
| Admin password | `123456` |
| Health check | https://demo-go.madong.tech/up |
| Local development URL | http://127.0.0.1:8500/admin (built-in SPA; dev server http://127.0.0.1:5501) |

## Upstream & sync

`https://github.com/madong-code/madong-admin-go.git` is based on the `laravel/go`
`0.x` branch (`upstream`). The Git history retains all upstream commits and
contributor attribution, with the Madong Admin GO application implementation applied on top.

Framework updates are tracked by the `go.laravel.com` version in `go.mod`,
independently of the upstream skeleton; skeleton changes are reviewed from
`upstream` and merged selectively:

```bash
git fetch upstream
git log --oneline main..upstream/0.x   # inspect upstream commits
git merge upstream/0.x                 # optional; expect layout differences
go get go.laravel.com@latest
go mod tidy
go build ./... && go test ./...
```

`origin` points to this repository; `upstream` is a read-only reference to the
Laravel Go skeleton.

## Build & run

```bash
go build ./...
bash scripts/cli.sh route:list
bash scripts/cli.sh serve   # HTTP on :8500 (see .env DATABASE_URL / APP_URL)
go test ./...
```

`scripts/cli.sh` is the development command entrypoint: it runs
`scripts/gen_plugin_imports.sh` to discover plugin Go packages, then executes
`GOWORK=off go run . "$@"`, so no prebuilt `madong.exe` is required.
`madong.exe` is produced only by `scripts/build-binary.sh` for release runs.

Requires Go 1.27+ with `go` on `PATH`; `scripts/cli.sh` also checks
`../.tools/go/bin`. For a custom toolchain location, set `GOROOT` and `PATH`
before raw `go` commands.

### Building release binaries

`scripts/build-binary.sh` performs the full release build: it discovers plugin Go
packages, copies plugin Vue pages into `template/admin/src/plugin/`, runs
`pnpm --dir template/admin build`, copies the output to `public/admin`, and
compiles the binary for the current platform (`madong.exe` on Windows). Run it
once before cross-compiling so `public/admin`, `public/install` and
`bootstrap/plugin_imports.go` are up to date.

Build standalone binaries for target platforms from `backend/` (no Node/pnpm needed):

```bash
# Windows (current platform)
go build -o madong.exe .

# Linux amd64 (1Panel / common cloud servers, statically linked)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o madong_linux_amd64 .

# Linux arm64
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o madong_linux_arm64 .

# macOS Apple Silicon
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o madong_darwin_arm64 .
```

Ship the binary alongside these files and directories:

```text
madong_linux_amd64
.env
config/
public/admin/          # /admin SPA
public/install/        # /install wizard SPA
public/logo.png
public/favicon.ico
plugin/ai/             # config, resource and static assets
plugin/demo/
storage/
```

- The SPAs are served from disk (`public/admin`, `public/install`), not embedded in
  the binary; only Go code and `//go:embed` assets such as `apps/admin/views`,
  `apps/admin/lang` and `apps/admin/routes/routes_meta.json` are compiled in.
- The binary's working directory (and its parents) must not contain a `go.mod`,
  otherwise `config.Root()` resolves to the source tree and reads the wrong `.env`/`config`.
- In binary mode set `{"plugin":{"mode":"binary"}}` in `config.local.json`
  (or `MADONG_PLUGIN_MODE=binary`) to skip template extraction.
- Inside containers the process must listen on `0.0.0.0` for host port mapping;
  container environments are detected automatically, or set
  `SERVER_HOST=0.0.0.0` / `SERVER_PORT=8500` (`serve --host 0.0.0.0 --port 8500`).

## Container deployment

The project root ships `docker-compose.yml`, `.dockerignore` and `backend/Dockerfile`
(MySQL 8.0 + app), using the project root as the build context:

```bash
cd ..
docker compose up --build -d
# Visit http://localhost:8500/install on first run
```

The build stage runs `backend/scripts/build-binary.sh` to install `template/admin`
dependencies, bake plugin Vue pages, build the SPA and compile the Go binary. At
runtime `./template/{admin,web,ai-client}` are bind-mounted at `/opt/madong/template/*`,
so commands such as `docker compose exec -T madong madong madong-download:template`
manage the host templates directly. Data is persisted in the `mysql_data` and
`madong_storage` volumes; override `APP_KEY`, `JWT_SECRET` and MySQL passwords via
environment variables or `--env-file` in production.

## Layout

Application-grouped, four-layer architecture (single-tenant, no `apps/platform`).
`bootstrap/app.go` installs `install`, `api` and `admin` as `laravel.Package`s
via `laravel.Options`, sets the `/adminapi` prefix and `/up` health check, and
runs `config.Load()`, `shared.RegisterTranslations()` and
`ApplyPluginExtensions()` before assembly.

```text
.
├── main.go                      entrypoint, calls bootstrap.Options()
├── go.mod / go.sum              module madong, requires go.laravel.com v0.7.0
├── go.work / go.work.sum        workspace: . and ./plugin
├── AGENTS.md                    architecture and development conventions
├── .agents/skills/              built-in Agent skills
├── bootstrap/app.go             application assembly (Packages / Routes / Drivers)
├── apps/
│   ├── admin/                   backend /adminapi/* (admin.go, routes.go, web.go,
│   │                            dispatch.go, plugin_routes.go; handlers/, services/,
│   │                            mcp/, jobs/, listeners/, lang/)
│   ├── api/                     public site API (api.go, routes.go, dispatch.go,
│   │                            plugin_routes.go; handlers/web/, services/web/, lang/)
│   ├── install/                 install wizard (install.go, routes.go, web.go;
│   │                            handlers/install/, services/install/, lang/)
│   ├── commands/                command center (commands.go, schedule.go, registry/,
│   │                            internal/cmdutil/; config/, install/, make/,
│   │                            metadata/, maintenance/, plugin/ groups)
│   └── shared/                  shared code (shared.go, current_user.go, static.go;
│                                middleware/, models/, enum/)
├── core/
│   ├── crud/                    generic CRUD actions and output formatting
│   ├── foundation/              captcha/, enums/, envelope/, jwt/, query/, rsa/,
│   │                            snowflake/, sse/, tree/
│   ├── lang/                    application translation registration
│   ├── mcp/                     MCP protocol core and compile-time tool registry
│   └── plugin/                  plugin engine (install, sync, menus, migrations,
│                                market, batch packaging, etc.)
├── config/                      app.json, install.json, mcp.json, config.go
├── database/
│   ├── migrations/              users, cache, jobs, system, member, generate, web, review
│   ├── schema/                  table schema definitions
│   └── seeders/                 seeders and data/ JSON
├── lang/                        framework fallback bundles (zh_CN/, en/)
├── plugin/
│   ├── go.mod / go.sum          madong/plugin workspace module
│   └── demo/             demo plugin (register.go, config/, internal/,
│                                public/, resource/)
├── public/                      admin/ and install/ static SPAs, favicon.ico, logo.png
├── scripts/                     cli.sh, build-binary.sh, check.sh, dev.sh, gen_plugin_imports.sh
├── storage/                     runtime state (plugin/, install.lock, framework/, logs/)
└── tests/                       tests.go, feature/, fixtures/golden/
```

Layering:

1. Entry: `apps/<app>/routes.go`, `web.go`, `dispatch.go`, `plugin_routes.go`, `apps/shared/middleware/`
2. Presentation: `apps/<app>/handlers/` — request parsing, validation and `envelope` responses; no direct `db.Table`
3. Application/domain: `apps/<app>/services/` — business logic and database queries; CLI commands, jobs and listeners call into `services/` directly
4. Data & infrastructure: `apps/shared/models/`, `apps/shared/enum/`, `database/`, `core/`, `config/`, `lang/`

The `/install` wizard serves the shared madong install frontend
(`https://github.com/madong-code/install`) from `public/install` as a static SPA,
with JSON/SSE endpoints under `/adminapi/install/*`. Each of `apps/admin/`,
`apps/api/` and `apps/install/` owns its `lang/{zh_CN,en}` bundles; root `lang/`
provides framework fallback strings.

`core/mcp/` has no dependency on `apps/`. `apps/admin/mcp/` registers 6 built-in
tools (`cache_clear`, `config_read`, `admin_account_query`, `db_query`,
`job_trigger`, `tool_catalog`) plus the HTTP/STDIO transports;
`apps/admin/services/mcp/db_query.go` implements the constrained read-only query,
and plugins register tools from `plugin/<key>/internal/mcp/` via
`coremcp.Register` in `init()`. MCP configuration lives in `config/mcp.json`
with `config.local.json` and `MADONG_MCP_*` overrides; see `AGENTS.md` for more
architecture conventions.

### Playground (demo) guard

`config/playground.json` and the global `Playground` middleware provide demo/sandbox
protection: **disabled by default**, enabled
only by `PLAYGROUND_ENABLE=true` (or `MADONG_PLAYGROUND_ENABLE=true`, the latter
wins when both are set). When enabled, `PUT`/`POST`/`DELETE` on the listed
`routes` (menus, dictionaries, recycle bin, system config, crontab, gateway
limits, plugin market, web terminal, AI model/knowledge/flow endpoints) return
`{"code":-1,"msg":"演示环境,不支持当前操作"}`. `route_methods` narrows or
extends per route: `GET /adminapi/terminal` and plugin
`install`/`uninstall`/`dependencies/install` answer with a `text/event-stream`
`event: error` frame, while `/system/admin`, `/system/role`, `/system/dept` and
`/system/post` block only `DELETE` so create/edit stay usable. `bypass_uids`
defaults to `[1]` (the seeded super admin); anonymous or invalid tokens fall
through to `JWTAuth`'s 401. Override `playground` in `config.local.json`
(`enable`, `bypass_uids`, `methods`, `routes`, `route_methods`, `message`).

Plugins keep Go code under `plugin/<key>/internal/` (`handlers/`, `services/`,
`models/`, `middleware/`, `routes/`, `commands/`, `enum/`, `lang/`, `mcp/`) beside
`config/` and `resource/`. Go's `internal` rule blocks the host and sibling
plugins from importing plugin internals, so cross-plugin interaction goes through
`core/plugin` registrations or shared tables. Writable runtime state lives in
`storage/plugin/`.

## Commands

Development commands run straight from source without a prebuilt `madong.exe`:

```bash
bash scripts/cli.sh list
bash scripts/cli.sh madong-plugin:sync --keys demo
bash scripts/cli.sh madong-plugin:export demo
bash scripts/cli.sh madong-plugin:batch-build --all
bash scripts/cli.sh madong-mcp:list
bash scripts/cli.sh madong-mcp:call tool_catalog '{"keyword":"demo"}'
bash scripts/cli.sh serve --port 8500
```

Framework commands are grouped by function (`config`, `install`,
`make`, `metadata`, `maintenance`, `plugin`) under `apps/commands/<group>/`;
each group registers into `apps/commands/registry` from `init()`, and the root
`apps/commands` package is a facade that blank-imports every group. Application
modules register via `commands.Register`, compiled-in plugins via
`core/plugin.RegisterCommands` → `commands.RegisterPlugin`. Both CLI commands
and whitelisted crontab in-process targets share one registry; shell strings are
never executed. `madong-mcp:serve`, `madong-mcp:list` and `madong-mcp:call` are
registered in `apps/admin/mcp/stdio.go`; the terminal HTTP catalog
(`/adminapi/terminal/*`, 4 groups / 13 fixed keys) lives in
`apps/admin/handlers/devtools/terminal` and
`apps/admin/services/devtools/terminal`.

`madong.exe` is the release binary produced by `bash scripts/build-binary.sh`
(`go build -o madong.exe .`); the binary name has nothing to do with the Go
`module` name.

### Frontend templates & platform URLs

Use `madong-download:template` to fetch the companion frontend templates. Defaults
are mirror `github`, branch `main` and method `git`; override with `--mirror`,
`--branch`, `--method` and `--force`:

```bash
bash scripts/cli.sh madong-download:template              # admin + web
bash scripts/cli.sh madong-download:template --mirror=gitee --method=zip --force
```

Template / platform repository mapping (from `install.download.mirrors` in
`config/install.json`):

| Template / purpose | Target path | GitHub official | Gitee mirror | GitCode mirror |
| --- | --- | --- | --- | --- |
| single (admin) | `template/admin` | https://github.com/madong-code/madong-single.git | https://gitee.com/motion-code/madong-single.git | https://gitcode.com/motion-code/madong-single.git |
| aura (admin) | `template/admin` | https://github.com/madong-code/madong-aura.git | https://gitee.com/motion-code/madong-aura.git | https://gitcode.com/motion-code/madong-aura.git |
| web (public site) | `template/web` | https://github.com/madong-code/web-nuxt.git | https://gitee.com/motion-code/web-nuxt.git | https://gitcode.com/motion-code/web-nuxt.git |

Agent skills are bundled in `.agents/skills/` and require no separate download.

ZIP archive URL templates (`archive_templates`; `{path}` is the repository path
and `{branch}` is the branch):

| Platform | Archive URL template |
| --- | --- |
| GitHub | `https://github.com/{path}/archive/refs/heads/{branch}.zip` |
| Gitee | `https://gitee.com/{path}/repository/archive/{branch}.zip` |
| GitCode | `https://gitcode.com/{path}/archive/{branch}.zip` |

Mirrors, repositories, template paths and archive templates are configured in
`config/install.json` and overridable via `config.local.json` or `MADONG_INSTALL_*`
env vars. To add a platform, append a matching repository map under `mirrors` and
add the corresponding column to the table above.

## Plugin management

Plugin source, package lifecycle and batch actions live in `core/plugin/` with
HTTP handlers in `apps/admin/handlers/plugin/` and CLI commands in
`apps/commands/plugin/`:

| Action | Admin API | CLI |
| --- | --- | --- |
| 同步源 | `POST /adminapi/plugin/sync` | `madong-plugin:sync` |
| 单插件安装 / 卸载 | `GET /adminapi/plugin/{key}/install?source=local\|remote`, `GET /adminapi/plugin/{key}/uninstall` (SSE) | `madong-plugin:install`, `madong-plugin:uninstall` |
| 批量安装 / 卸载 | `POST /adminapi/plugin/batch-install`, `POST /adminapi/plugin/batch-uninstall` (SSE, `keys` 或 `ids`) | `madong-plugin:batch-install`, `madong-plugin:batch-uninstall` |
| 导出单个插件 zip | `GET /adminapi/plugin/{key}/export` | `madong-plugin:export KEY [--out]` |
| 全选/多选打包 zip | `POST /adminapi/plugin/develop/batch-build` 或 `POST /adminapi/plugin/batch-build` | `madong-plugin:batch-build [--keys\|--all]` |
| 下载批量包 | `GET /adminapi/plugin/batch-download?file=batch_*.zip` | — |

Zip artifacts and release descriptors are written under `storage/plugin/`
(`<key>.zip`, `<key>.release.json`, `batch_<timestamp>.zip`), always honoring the
plugin's `.gitignore` list (`config/installed.json` excluded). Both batch SSE
pipelines emit `progress` for each plugin and one final `completed` event so the
shared frontend does not terminate early. `GET /adminapi/plugin/{key}/check-environment`
is supported in addition to `GET /adminapi/plugin/check-environment?code=...`.

## Contract

Success envelope: HTTP 200 `{"code":0,"msg":"...","data":...}`; failure `code:-1`
(or 401/403 for auth failures). Paginated data: `{"items":[...],"total":n,"page":n,"limit":n}`.
Snowflake IDs >15 digits serialize as strings. Authenticated requests carry
`Authorization: Bearer <jwt>`; SSE streams pass `?token=Bearer%20...`.

MCP: `POST/GET/DELETE /mcp` (Streamable HTTP) and `madong-mcp:serve` (STDIO) expose
the 6 built-in tools plus plugin-registered tools. Authenticate with
`X-Mcp-Api-Key` (dev default `dev-editor-key-local`) or `Authorization: Bearer <jwt>`;
tool visibility follows the `mcp:*` permission codes.

Frontend development: `cd ../template/admin && pnpm dev` (`VITE_NITRO_MOCK=false`
already points `/adminapi` at `127.0.0.1:8500`). Production bundle in
`../template/admin/dist` is served from `/admin`.

## License

This project is licensed under the [Apache License 2.0](LICENSE); the upstream
`laravel/go` and companion frontend templates keep their original licenses.

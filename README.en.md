# Madong Forge — Go Port of Madong Admin

[简体中文](README.md) | English

Go rewrite of the madong-admin PHP/Webman platform, built on the
[laravel/go](https://github.com/laravel/go) skeleton (`0.x`) and
`go.laravel.com v0.7.0`. Provides the `/adminapi/*` JSON API, `/install/*`
wizard, `/upload/*` file access, `/admin/*` SPA static service for the Vue Vben
Admin front end in `../template/admin` (`madong-single`), and an MCP server
(`/mcp` Streamable HTTP + STDIO) built on `github.com/modelcontextprotocol/go-sdk/mcp`.

## Upstream & sync

`https://github.com/madong-code/madong-forge.git` is based on the `laravel/go`
`0.x` branch (`upstream`). The Git history retains all upstream commits and
contributor attribution, with the Madong Go port applied on top. Upstream tags
are not mirrored (local clones can set `remote.upstream.tagOpt=--no-tags`).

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

`scripts/cli.sh` is the development command entrypoint: it auto-discovers plugin
Go packages, then runs `go run . "$@"`, so no prebuilt `madong.exe` is required.
`madong.exe` is produced only by `scripts/build-binary.sh` for release runs.

Requires Go 1.27+ with `go` on `PATH`; `scripts/cli.sh` detects the toolchain
automatically. For a custom toolchain location, set `GOROOT` and `PATH` before
raw `go` commands.

## Layout

Application-grouped, four-layer architecture (single-tenant, no `apps/platform`). `bootstrap/app.go` installs `install`, `api` and `admin` as `laravel.Package`s; each app registers its own routes, views, translations, commands, jobs, listeners and services via `laravel.Registrar`, while framework migrations/seeders live in root `database/` (plugins keep theirs under `plugin/<key>/`):

```text
apps/
  admin/      admin.go, routes.go, web.go, dispatch.go, plugin_routes.go, views/, lang/,
              handlers/<resource>/, services/<domain>/, mcp/, jobs/, listeners/, events/
  api/        api.go, routes.go, dispatch.go, views/, lang/, handlers/web/, services/web/
  install/    install.go, routes.go, web.go, lang/,
              handlers/install/, services/install/
  commands/   commands.go, schedule.go        # command-center facade + crontab scheduling
              registry/                       # shared registry (CLI + in-process targets)
              internal/cmdutil/               # group helpers
              config/ install/ make/ metadata/  # PHP-style grouped commands, each init() self-registers
              maintenance/ plugin/
  shared/     shared.go, current_user.go, static.go, lang/, models/, enum/, middleware/
database/     factories/, migrations/, schema/, seeders/  (framework application)
```

1. Entry: `apps/<app>/routes.go`, `web.go`, generated `dispatch.go`, `apps/shared/middleware/`
2. Presentation: `apps/<app>/handlers/<resource>/` — parameter parsing and `envelope` responses, zero `db.Table`
3. Application/domain: `apps/<app>/services/<domain>/` — business logic and queries; CLI commands, jobs and listeners call into `services/` directly
4. Data & infrastructure: `apps/shared/models/`, `apps/shared/enum/`, root `database/` (framework migrations/seeders/schema/factories), `core/`, `config/`, `lang/`

The `/install` wizard serves the shared madong install frontend (`https://github.com/madong-code/install`) from `public/install` as a static SPA, with its JSON/SSE endpoints under `/adminapi/install/*`. Each app manages its own `lang/{zh_CN,en}` bundles; root `lang/` provides framework fallback strings.

No `dao/` or `schema/` layer exists. `core/mcp/` owns the MCP protocol core and compile-time tool registry (no `apps/` dependency); `apps/admin/mcp/` registers the 6 built-in tools and the HTTP/STDIO transports, `apps/admin/services/mcp/` holds the constrained `db_query` service, and plugins register tools from `plugin/<key>/internal/mcp/` via `coremcp.Register` in `init()`. Configuration lives in `config/mcp.json` with `config.local.json` and `MADONG_MCP_*` overrides; see `../manual/guide/backend/mcp/`.

Plugins keep Go code under `plugin/<key>/internal/` (`handlers/{admin,api}/`, `services/`, `models/`, `middleware/`, `routes/`, `commands/`, `enum/`, `lang/`, `mcp/`) beside `config/` and `resource/`; Go's `internal` rule blocks sibling plugins and the host from importing plugin internals, so cross-plugin interaction goes through `core/plugin` registrations or shared tables. Writable runtime state lives in `storage/plugin/`.

## Commands

Development commands run straight from source without a prebuilt `madong.exe`:

```bash
bash scripts/cli.sh list
bash scripts/cli.sh madong-plugin:sync --keys madong_demo
bash scripts/cli.sh madong-plugin:export madong_demo
bash scripts/cli.sh madong-plugin:batch-build --all
bash scripts/cli.sh madong-mcp:list
bash scripts/cli.sh madong-mcp:call tool_catalog '{"keyword":"demo"}'
bash scripts/cli.sh serve --port 8500
```

Framework commands are grouped like PHP `app/command` (`config`, `make`, `metadata`,
`maintenance`, `plugin`) under `apps/commands/<group>/`; each group registers into
`apps/commands/registry` from `init()`, and the root `apps/commands` package is a
facade that blank-imports every group. Application modules register via
`commands.Register`, compiled-in plugins via `core/plugin.RegisterCommands` →
`commands.RegisterPlugin`. Both CLI commands and whitelisted crontab in-process
targets share one registry; shell strings are never executed. The terminal HTTP
catalog (`/adminapi/terminal/*`, 4 groups / 13 fixed keys) lives separately in
`apps/admin/handlers/devtools/terminal` and `apps/admin/services/devtools/terminal`.

`madong.exe` is the release binary produced by `bash scripts/build-binary.sh`
(`go build -o madong.exe .`); the binary name has nothing to do with the Go
`module` name.

If you only downloaded the backend source without `../template/admin` or
`../template/web`, fetch the shared frontend templates with the Go port of
PHP `madong-download:template`:

```bash
bash scripts/cli.sh madong-download:template              # admin + web
bash scripts/cli.sh madong-download:template --mirror=gitee --method=zip --force
```

Mirrors, repositories and template paths live in `config/install.json`
(overridable via `config.local.json` or `MADONG_INSTALL_*` env vars); see
`../manual/guide/install/source.md` for details, variants, patches and flags.

## Plugin management

Plugin source, package lifecycle and batch actions live in `core/plugin/` with
HTTP handlers in `apps/admin/handlers/plugin/` and CLI commands in
`apps/commands/plugin/`:

| Action | Admin API | CLI |
| --- | --- | --- |
| 同步源 | `POST /adminapi/plugin/sync` | `madong-plugin:sync` |
| 单插件安装 / 卸载 | `GET /adminapi/plugin/{key}/install?source=local\|remote`, `GET /adminapi/plugin/{key}/uninstall` (SSE) | `madong-plugin:install`, `madong-plugin:uninstall` |
| 批量安装 / 卸载 | `POST /adminapi/plugin/batch-install`, `POST /adminapi/plugin/batch-uninstall` (SSE, `keys` 或 `ids`) | `madong-plugin:batch-install`, `madong-plugin:batch-uninstall` |
| 导出单插件 zip | `GET /adminapi/plugin/{key}/export` | `madong-plugin:export KEY [--out]` |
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
tool visibility follows the `mcp:*` permission codes. Details in
`../manual/guide/backend/mcp/`.

Frontend development: `cd ../template/admin && pnpm dev` (`VITE_NITRO_MOCK=false`
already points `/adminapi` at `127.0.0.1:8500`). Production bundle in
`../template/admin/dist` is served from `/admin`.

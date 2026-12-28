# Madong Admin — Laravel for Go Application

Go module `madong`. Compatible with the shared `template/admin` Vue Vben frontend
and its 315 `/adminapi/*` endpoints. Follow `../.codebuddy/plans/toasty-thunder-tesla-TG7qQ3wh.md`
for the ongoing architecture refactor.

## Project Layout

Application-grouped, four-layer architecture (aligned with Laravel Go `apps/` packages). Single-tenant application: no `platform` or tenant layer exists.

`bootstrap/app.go` → `Options()` installs `install.New()`, `api.New()`, then `admin.New()` as `laravel.Package`s; `apps/commands` is the pure command center (CLI/crontab registry, no HTTP layer); plugin commands are applied by `ApplyPluginExtensions()` before packages are constructed, and `admin.New()` mounts `commands.Commands()` and `commands.Schedule` onto `laravel.Registrar` alongside its routes, views, translations, listeners, jobs, and services. Framework migrations/seeders live in root `database/`; only built-in plugins keep their database inside `plugin/<key>/`.

```text
apps/
  admin/      admin.go, routes.go, web.go, dispatch.go, plugin_routes.go, views/, lang/
              handlers/<resource>/, services/<domain>/, mcp/, jobs/, listeners/, events/
  api/        api.go, routes.go, dispatch.go, views/, lang/,
              handlers/web/, services/web/          # 前台站点 API (/adminapi/web/*)
  install/    install.go, routes.go, web.go, lang/,
              handlers/install/, services/install/  # 共用 madong install 前端，public/install 静态 SPA
  commands/   commands.go, schedule.go   # 纯命令中心 facade + crontab 调度
              registry/                  # 共享注册表（CLI/进程内白名单，应用与插件可注册）
              internal/cmdutil/          # 分组共享小工具
              config/ install/ make/     # 按 PHP app/command 目录风格归类的框架命令
              metadata/ maintenance/ plugin/  # 每组 init() 自注册到 registry
              # 终端 HTTP 层在 apps/admin/handlers/devtools/terminal 与 services/devtools/terminal
  shared/     shared.go, current_user.go, static.go, lang/,
              models/, enum/, middleware/           # 公共代码
database/     factories/, migrations/, schema/, seeders/  (framework application)
```

Layer boundaries inside every app:

1. Entry: `routes.go`, `web.go`, `dispatch.go`, `apps/shared/middleware/`.
2. Presentation: `handlers/<resource>/` — request parsing, validation, and `envelope` responses. Never imports `go.laravel.com/db` or calls `db.Table`.
3. Application/domain: `services/<domain>/` — business orchestration and database queries (`db.Table` / `models` / `database`). Never imports `go.laravel.com/web` or `handlers/`. `commands/`, `jobs/`, `listeners/` are parallel entries directly into `services/`.
4. Data & infrastructure: `apps/shared/models/`, `apps/shared/enum/`, root `database/` (framework migrations, seeders, schema, factories), `core/`, `config/`, `lang/`.

Each app owns its own `lang/{zh_CN,en}` directory embedded via `//go:embed lang` and registered under the `app.<app>.*` namespace by `core/lang.RegisterAppTranslations`. Root `lang/` holds framework fallback bundles only.

There is no `dao/` or `schema/` directory: services own their queries, handlers own request parsing, and `core/` never imports application packages.

Other roots: `config/` (`app.json` + `install.json` + `mcp.json` embedded defaults, optional `config.local.json`, `MADONG_*` env overrides; `install.json` holds `madong-download:template` mirrors/repositories, `mcp.json` holds MCP enable/auth/tool switches; framework DB/JWT/LOG stays in `.env`), `core/` (including `core/mcp/` protocol core and tool registry, no `apps/` imports), `lang/`, `database/` (framework application database; plugins keep their own database inside `plugin/<key>/`), `public/`, `plugin/`, `storage/plugin/`, `tests/feature/` (with `tests/fixtures/golden/`).

MCP tools register via `coremcp.Register[In, Out]` from `init()` in `apps/admin/mcp/` (6 built-in tools) or `plugin/<key>/internal/mcp/` (e.g. `madong_demo` `demo_notes_count`), then work over `/mcp` Streamable HTTP and `madong-mcp:serve` STDIO; auth and permission filtering are injected by `apps/admin/mcp/auth.go` while `core/mcp` stays app-agnostic. See `manual/guide/backend/mcp/`.

Plugin packages under `plugin/<key>/` keep Go code inside `internal/` (`handlers/{admin,api}/`, `services/`, `models/`, `routes/`, `enum/`, `lang/`, `mcp/`) beside `config/`, `resource/`, `public/` and `register.go`; Go's `internal` rule restricts imports to the plugin package itself, so cross-plugin interaction goes through `core/plugin` registrations. `core/plugin/batch.go` adds `SyncSource`, `ExportZip`, `BatchBuild`, `BatchInstall` and `BatchUninstall`, exposed by `apps/admin/handlers/plugin/batch.go` (`POST /plugin/sync`, `GET /plugin/{key}/export`, `POST /plugin/develop/batch-build`, `GET /plugin/batch-download`, `POST /plugin/batch-install|batch-uninstall`) and by `apps/commands/plugin/`. Zip artifacts land in `storage/plugin/`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Development command entry: `bash scripts/cli.sh <command>` (auto-discovers plugins and runs `go run .`, auto-detects `../.tools/go/bin/go`; no prebuilt `madong.exe` needed); release binary `./madong.exe <command>` comes from `bash scripts/build-binary.sh` (`go build -o madong.exe .`) and is independent of the Go module name
- Framework command groups: `apps/commands/{config,make,metadata,maintenance,plugin}/<file>.go` each register into `apps/commands/registry` from `init()`; root `apps/commands` blank-imports the groups and re-exports the facade. App modules use `commands.Register`, plugins use `core/plugin.RegisterCommands` → `commands.RegisterPlugin`; both CLI and crontab targets share one registry. The Golden-locked terminal catalog (4 groups / 13 keys) stays in `apps/admin/{handlers,services}/devtools/terminal`
- MCP commands: `bash scripts/cli.sh madong-mcp:serve` (STDIO), `madong-mcp:list`, `madong-mcp:call <tool> [json-args]`; `/mcp` Streamable HTTP is mounted in `apps/admin/web.go` with CSRF exemption in `apps/shared/middleware/middleware.go`
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

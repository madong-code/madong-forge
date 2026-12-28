# Madong Forge

Madong Forge is a laravel-go implementation built on [laravel/go](https://github.com/laravel/go)
(`0.x`) and `go.laravel.com v0.7.0`. Its API contract stays in sync with madong PHP
frontend templates: 315 `/adminapi/*` endpoints for the shared Vue Vben Admin
frontend in `../template/admin` (`madong-single`).

## Project Layout

Application-grouped, four-layer architecture (aligned with Laravel Go `apps/` packages). Single-tenant application: no `platform` or tenant layer exists.

`bootstrap/app.go` → `Options()` installs `install.New()`, `api.New()`, then `admin.New()` as `laravel.Package`s, with `/adminapi` as the API prefix and `/up` as the health check. `apps/commands` is the pure command center (CLI/crontab registry, no HTTP layer); plugin commands are applied by `ApplyPluginExtensions()` before packages are constructed, and `admin.New()` mounts `commands.Commands()` and `commands.Schedule` onto `laravel.Registrar` alongside its routes, translations, listeners, jobs, and services. Framework migrations/seeders live in root `database/`; only built-in plugins keep their database inside `plugin/<key>/`.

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
│   └── madong_demo/             demo plugin (register.go, config/, internal/,
│                                public/, resource/)
├── public/                      admin/ and install/ static SPAs, favicon.ico, logo.png
├── scripts/                     cli.sh, build-binary.sh, check.sh, dev.sh, gen_plugin_imports.sh
├── storage/                     runtime state (plugin/, install.lock, framework/, logs/)
└── tests/                       tests.go, feature/, fixtures/golden/
```

Layer boundaries inside every app:

1. Entry: `routes.go`, `web.go`, `dispatch.go`, `plugin_routes.go`, `apps/shared/middleware/`.
2. Presentation: `handlers/` — request parsing, validation, and `envelope` responses. Never imports `go.laravel.com/db` or calls `db.Table`.
3. Application/domain: `services/` — business orchestration and database queries (`db.Table` / `models` / `database`). Never imports `go.laravel.com/web` or `handlers/`. `commands/`, `jobs/`, `listeners/` are parallel entries directly into `services/`.
4. Data & infrastructure: `apps/shared/models/`, `apps/shared/enum/`, root `database/`, `core/`, `config/`, `lang/`.

Each of `apps/admin/`, `apps/api/` and `apps/install/` owns its `lang/{zh_CN,en}` directory embedded via `//go:embed lang` and registered under the `app.<app>.*` namespace by `core/lang.RegisterAppTranslations`. Root `lang/` holds framework fallback bundles only.

There is no `dao/` or `schema/` directory: services own their queries, handlers own request parsing, and `core/` never imports application packages.

Other roots: `config/` (`app.json`, `install.json`, `mcp.json` embedded defaults, optional `config.local.json`, `MADONG_*` env overrides; framework DB/JWT/LOG stays in `.env`), `core/` (including `core/mcp/` protocol core and tool registry, no `apps/` imports), `lang/`, `database/` (framework application database; plugins keep their own database inside `plugin/<key>/`), `public/`, `plugin/`, `storage/plugin/`, `tests/feature/` (with `tests/fixtures/golden/`).

### Frontend templates & platform URLs

`install.json` holds `madong-download:template` mirrors and repositories:

| Template / purpose | Target path | GitHub official | Gitee mirror | GitCode mirror |
| --- | --- | --- | --- | --- |
| single (admin) | `template/admin` | https://github.com/madong-code/madong-single.git | https://gitee.com/motion-code/madong-single.git | https://gitcode.com/motion-code/madong-single.git |
| aura (admin) | `template/admin` | https://github.com/madong-code/madong-aura.git | https://gitee.com/motion-code/madong-aura.git | https://gitcode.com/motion-code/madong-aura.git |
| web (public site) | `template/web` | https://github.com/madong-code/web-nuxt.git | https://gitee.com/motion-code/web-nuxt.git | https://gitcode.com/motion-code/web-nuxt.git |

ZIP archive URL templates (`archive_templates`; `{path}` is the repository path and `{branch}` is the branch):

| Platform | Archive URL template |
| --- | --- |
| GitHub | `https://github.com/{path}/archive/refs/heads/{branch}.zip` |
| Gitee | `https://gitee.com/{path}/repository/archive/{branch}.zip` |
| GitCode | `https://gitcode.com/{path}/archive/{branch}.zip` |

Agent skills are bundled in `.agents/skills/` and require no separate download. To
add a platform, append a matching repository map under `mirrors` in `config/install.json`
and extend the table above.

`mcp.json` holds MCP enable/auth/tool switches. MCP tools register via
`coremcp.Register[In, Out]` from `init()` in `apps/admin/mcp/` (6 built-in tools:
`cache_clear`, `config_read`, `admin_account_query`, `db_query`, `job_trigger`,
`tool_catalog`) or `plugin/<key>/internal/mcp/` (e.g. `madong_demo`
`demo_notes_count`), then work over `/mcp` Streamable HTTP and `madong-mcp:serve`
STDIO; auth and permission filtering are injected by `apps/admin/mcp/auth.go`
while `core/mcp` stays app-agnostic. See `README.md` and `README.en.md` for the
public overview.

Plugin packages under `plugin/<key>/` keep Go code inside `internal/` (`handlers/`, `services/`, `models/`, `routes/`, `enum/`, `lang/`, `mcp/`) beside `config/`, `resource/`, `public/`, `tests/` and `register.go`; plugin code tests and test scripts belong to `plugin/<key>/tests/plugin_test.go` (distributed with the plugin package, never scattered across `internal/` layers or placed in the host's `tests/`). Go's `internal` rule restricts imports to the plugin package itself, so cross-plugin interaction goes through `core/plugin` registrations. `core/plugin/batch.go` adds `SyncSource`, `ExportZip`, `BatchBuild`, `BatchInstall` and `BatchUninstall`, exposed by `apps/admin/handlers/plugin/batch.go` (`POST /plugin/sync`, `GET /plugin/{key}/export`, `POST /plugin/develop/batch-build`, `GET /plugin/batch-download`, `POST /plugin/batch-install|batch-uninstall`) and by `apps/commands/plugin/`. Zip artifacts land in `storage/plugin/`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Development command entry: `bash scripts/cli.sh <command>` (runs `scripts/gen_plugin_imports.sh`, then `GOWORK=off go run . "$@"`, auto-detects `../.tools/go/bin/go`; no prebuilt `madong.exe` needed); release binary `./madong.exe <command>` comes from `bash scripts/build-binary.sh` (`go build -o madong.exe .`) and is independent of the Go module name
- Framework command groups: `apps/commands/{config,install,make,metadata,maintenance,plugin}/<file>.go` each register into `apps/commands/registry` from `init()`; root `apps/commands` blank-imports the groups and re-exports the facade. App modules use `commands.Register`, plugins use `core/plugin.RegisterCommands` → `commands.RegisterPlugin`; both CLI and crontab targets share one registry. The Golden-locked terminal catalog (4 groups / 13 keys) stays in `apps/admin/{handlers,services}/devtools/terminal`
- MCP commands: `bash scripts/cli.sh madong-mcp:serve` (STDIO), `madong-mcp:list`, `madong-mcp:call <tool> [json-args]`, registered in `apps/admin/mcp/stdio.go`; `/mcp` Streamable HTTP is mounted in `apps/admin/web.go` with CSRF exemption in `apps/shared/middleware/middleware.go`
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Frontend commands run in `../template/admin`: `npm run types:check`, `npm run check` / `npm run check:fix`, `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel Go APIs—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Commit convention

Backend commits use Conventional Commits type prefixes **without scope** and
**Chinese subjects**: `<type>: <中文简述>`.
Never write `<type>(scope): ...` (such as `feat(plugin): ...` or `docs(files): ...`)
or English subjects.

- Types: `feat`, `fix`, `docs`, `refactor`, `chore`, `test`, `perf`, `build`, `ci`, `revert`.
- Keep the Chinese subject concise with no trailing punctuation; put motivation, compatibility or breaking notes in the body.
- Run `bash scripts/check.sh` before committing (gofmt, plugin imports, vet, build, test, dependency boundaries and layout checks).

Examples:

```text
feat: 实现云存储上传驱动与对象存在性去重
feat: 支持插件独立客户端端点安装与卸载
docs: 补充云存储驱动与去重校验说明
chore: 忽略插件包与本地测试脚本
```

## Skills

Bundled in `.agents/skills/` (no separate download). Load the relevant skill when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

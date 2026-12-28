package plugin

import (
	"go.laravel.com/web"
	"madong/apps/shared/middleware"
	"madong/core/foundation/envelope"
	"strings"
)

// Dispatch routes the /plugin/{rest...} subtree. The PHP swagger attribute
// router nests static develop paths beneath the {key} wildcard; Go's ServeMux
// rejects that overlapping registration, so one wildcard route dispatches on
// the path segments while preserving each endpoint's permission code and
// route parameters (key / id).
func Dispatch(r *web.Request) *web.Response {
	parts := strings.Split(strings.Trim(r.PathValue("rest"), "/"), "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}

	guard := func(code string, next func() *web.Response) *web.Response {
		return (middleware.Permission{Codes: []string{code}}).Handle(r, func(*web.Request) *web.Response {
			return next()
		})
	}

	switch r.Method {
	case "GET":
		switch {
		case len(parts) == 1 && parts[0] == "select":
			return guard("plugin:market:list", func() *web.Response { return Select(r) })
		case len(parts) == 1 && parts[0] == "check-environment":
			return guard("plugin:market:install", func() *web.Response { return CheckEnvironment(r) })
		case len(parts) == 1 && parts[0] == "auth-info":
			return guard("madong:delegation:read", func() *web.Response { return AuthInfoShow(r) })
		case len(parts) == 1 && parts[0] == "develop":
			return guard("plugin:develop:list", func() *web.Response { return DevelopIndex(r) })
		case len(parts) == 1 && parts[0] == "batch-download":
			return guard("plugin:market:download", func() *web.Response { return BatchDownload(r) })
		case len(parts) == 2 && parts[0] == "develop":
			r.SetPathValue("id", parts[1])
			return guard("plugin:develop:read", func() *web.Response { return DevelopShow(r) })
		case len(parts) == 1:
			r.SetPathValue("key", parts[0])
			return guard("plugin:market:detail", func() *web.Response { return Detail(r) })
		case len(parts) == 2:
			r.SetPathValue("key", parts[0])
			switch parts[1] {
			case "download":
				return guard("plugin:market:download", func() *web.Response { return Download(r) })
			case "export":
				return guard("plugin:market:download", func() *web.Response { return Export(r) })
			case "check-environment":
				return guard("plugin:market:install", func() *web.Response { return CheckEnvironment(r) })
			case "upgrade-logs":
				return guard("plugin:market:upgrade-logs", func() *web.Response { return UpgradeLogs(r) })
			case "dependencies":
				return guard("plugin:market:detail", func() *web.Response { return Dependencies(r) })
			case "release":
				return guard("plugin:market:detail", func() *web.Response { return ReleaseShow(r) })
			case "install":
				return guard("plugin:market:install", func() *web.Response { return Install(r) })
			case "uninstall":
				return guard("plugin:market:uninstall", func() *web.Response { return Uninstall(r) })
			}
		case len(parts) == 3 && parts[1] == "dependencies" && parts[2] == "install":
			r.SetPathValue("key", parts[0])
			return guard("plugin:market:install", func() *web.Response { return InstallDependencies(r) })
		}
	case "POST":
		switch {
		case len(parts) == 1 && parts[0] == "auth-info":
			return guard("madong:delegation:setting", func() *web.Response { return AuthInfoStore(r) })
		case len(parts) == 1 && parts[0] == "develop":
			return guard("plugin:develop:create", func() *web.Response { return DevelopStore(r) })
		case len(parts) == 1 && parts[0] == "sync":
			return guard("plugin:market:install", func() *web.Response { return SyncSource(r) })
		case len(parts) == 1 && parts[0] == "batch-build":
			return guard("plugin:develop:build", func() *web.Response { return BatchBuild(r) })
		case len(parts) == 1 && parts[0] == "batch-install":
			return guard("plugin:market:install", func() *web.Response { return BatchInstall(r) })
		case len(parts) == 1 && parts[0] == "batch-uninstall":
			return guard("plugin:market:uninstall", func() *web.Response { return BatchUninstall(r) })
		case len(parts) == 2 && parts[0] == "develop" && parts[1] == "batch-build":
			return guard("plugin:develop:build", func() *web.Response { return BatchBuild(r) })
		case len(parts) == 3 && parts[0] == "develop" && (parts[2] == "build" || parts[2] == "publish"):
			r.SetPathValue("id", parts[1])
			return guard("plugin:develop:build", func() *web.Response { return DevelopBuild(r) })
		}
	case "PUT":
		if len(parts) == 2 && parts[0] == "develop" {
			r.SetPathValue("id", parts[1])
			return guard("plugin:develop:update", func() *web.Response { return DevelopUpdate(r) })
		}
	case "DELETE":
		switch {
		case len(parts) == 1 && parts[0] == "develop":
			return guard("plugin:develop:delete", func() *web.Response { return DevelopDestroy(r) })
		case len(parts) == 2 && parts[0] == "develop":
			r.SetPathValue("id", parts[1])
			return guard("plugin:develop:delete", func() *web.Response { return DevelopDestroy(r) })
		case len(parts) == 1:
			r.SetPathValue("key", parts[0])
			return guard("plugin:market:destroy", func() *web.Response { return Destroy(r) })
		}
	}

	return envelope.FailMsg("接口不存在")
}

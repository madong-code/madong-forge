package bootstrap

import (
	laravel "go.laravel.com"
	laravelconfig "go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"madong/apps/admin"
	"madong/apps/api"
	"madong/apps/install"
	"madong/apps/shared"
	"madong/apps/shared/middleware"
	"madong/config"
	coreplugin "madong/core/plugin"
)

// Options assembles the madong application from its sub-applications.
// install and api register their routes before admin's catch-all;
// each app owns its routes, handlers, services, views, translations and,
// where applicable, migrations, commands, schedule and middleware.
func Options() laravel.Options {
	config.Load()
	shared.RegisterTranslations()
	ApplyPluginExtensions()

	return laravel.Options{
		Packages: []laravel.Package{
			install.New(),
			api.New(),
			admin.New(),
		},
		Routes: laravel.Routes{
			APIPrefix: "/adminapi",
			Health:    "/up",
			Bare:      registerPublicPluginRoutes,
		},
		LogHandler: ConsoleLogHandler,
		Drivers:    []db.Driver{mysql.Driver},
	}
}

// registerPublicPluginRoutes mounts GroupPublicAPI plugin routes at their
// declared paths (e.g. /api/ai/*). Auth stays with the plugin handler so
// member JWT and guest x-visitor-id semantics match the PHP API application.
func registerPublicPluginRoutes(route *routing.Router, _ *laravelconfig.Config) {
	for _, r := range coreplugin.RoutesFor(coreplugin.GroupPublicAPI) {
		original, perm := r.Handler, r.Permission
		handler := func(req *web.Request) *web.Response {
			run := func(checked *web.Request) *web.Response {
				return (middleware.OperateLog{}).Handle(checked, func(logged *web.Request) *web.Response {
					return original(logged)
				})
			}
			if perm != "" {
				return (middleware.Permission{Codes: []string{perm}}).Handle(req, run)
			}
			return run(req)
		}
		switch r.Method {
		case "GET":
			route.Get(r.Path, handler)
		case "POST":
			route.Post(r.Path, handler)
		case "PUT":
			route.Put(r.Path, handler)
		case "DELETE":
			route.Delete(r.Path, handler)
		case "PATCH":
			route.Patch(r.Path, handler)
		}
	}
}

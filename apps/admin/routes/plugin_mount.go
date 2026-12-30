package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"madong/apps/shared/middleware"
	coreplugin "madong/core/plugin"
)

// registerPluginMount appends compile-time plugin routes to a /adminapi router.
func registerPluginMount(route *routing.Router) {
	for _, r := range append(coreplugin.RoutesFor(coreplugin.GroupAdmin), coreplugin.RoutesFor(coreplugin.GroupAPI)...) {
		original, perm := r.Handler, r.Permission
		handler := func(req *web.Request) *web.Response {
			return (middleware.JWTAuth{}).Handle(req, func(authed *web.Request) *web.Response {
				run := func(checked *web.Request) *web.Response {
					return (middleware.OperateLog{}).Handle(checked, func(logged *web.Request) *web.Response {
						return original(logged)
					})
				}
				if perm != "" {
					return (middleware.Permission{Codes: []string{perm}}).Handle(authed, run)
				}
				return run(authed)
			})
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

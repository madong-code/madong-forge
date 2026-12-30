package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
	apimw "madong/apps/api/middleware"
	"madong/apps/shared/middleware"
	"madong/core/foundation/envelope"
	coreplugin "madong/core/plugin"
	"strings"
)

// Mount registers the front-end /api/* surface on the bare router.
// ServeMux literal plugin routes (/api/ai/*) take precedence over the
// /api/{rest...} domain dispatcher.
func Mount(route *routing.Router) {
	registerPublicPluginRoutes(route)
	route.Middleware(middleware.OperateLog{}).
		Match([]string{"GET", "POST", "PUT", "DELETE", "PATCH"}, "/api/{rest...}", Dispatch).Timeout(0)
}

// registerPublicPluginRoutes mounts GroupPublicAPI plugin routes at their
// declared paths (e.g. /api/ai/*); auth stays with the plugin handler.
func registerPublicPluginRoutes(route *routing.Router) {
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

// Dispatch resolves /api/{rest...} against the PHP route table, injecting
// path parameters and applying member JWT authentication.
func Dispatch(r *web.Request) *web.Response {
	parts := strings.Split(strings.Trim(r.PathValue("rest"), "/"), "/")
	best, bestParams := matchParts(r.Method, parts)
	if best == nil {
		return envelope.FailMsg("接口不存在")
	}
	for name, value := range bestParams {
		r.SetPathValue(name, value)
	}
	return (apimw.MemberJWT{Anon: best.anon}).Handle(r, func(authed *web.Request) *web.Response {
		return best.handler(authed)
	})
}

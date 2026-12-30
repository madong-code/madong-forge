// Package routes archives every /adminapi route by domain, with generated
// dispatch tables and the interface catalog metadata.
package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"madong/apps/shared/middleware"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
)

// Mount registers every /adminapi route by delegating to the domain tables in
// this package, followed by plugin routes and the two generated catch-alls.
func Mount(route *routing.Router, cfg *config.Config) {
	route.Get("/version", func(*web.Request) *web.Response {
		return web.JSON(map[string]string{"app": "madong-admin", "version": "1.0.0"})
	})

	// Echo is a fixture for the auth middleware and envelope feature tests.
	route.Get("/echo", func(r *web.Request) *web.Response {
		return envelope.Success(map[string]string{"user_id": jwt.UserID(r.Context())})
	}).Middleware(middleware.JWTAuth{})

	registerAuthRoutes(route)
	registerSystemRoutes(route)
	registerConfigRoutes(route)
	registerDictRoutes(route)
	registerFilesRoutes(route)
	registerSystemMiscRoutes(route)
	registerPluginRoutes(route)
	registerTerminalRoutes(route)

	// Compile-time plugin routes register before the catch-all.
	registerPluginMount(route)

	// --- /web/{rest...} : front-end site configuration (moved from apps/api) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).
		Match([]string{"GET", "POST", "PUT", "DELETE"}, "/web/{rest...}", WebDispatch).Timeout(0)

	// --- remaining domain endpoints (content, member, ops, devtools) ---
	// Generated table in dispatch_table.go preserves each PHP path and
	// #[Permission] code while avoiding ServeMux conflicts.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).
		Match([]string{"GET", "POST", "PUT", "DELETE"}, "/{rest...}", Dispatch).Timeout(0)
}

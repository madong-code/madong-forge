// Plugin market/develop dispatch.
package routes

import (
	"go.laravel.com/routing"
	"madong/apps/admin/handlers/plugin"
	"madong/apps/shared/middleware"
)

func registerPluginRoutes(route *routing.Router) {
	// --- /plugin/* : market, declarative install/uninstall SSE, develop CRUD ---
	// A single {rest...} wildcard covers the overlapping develop/{id} and
	// {key}/{action} shapes; plugin.Dispatch enforces per-endpoint permissions.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/plugin", plugin.Index).
			Middleware(middleware.Permission{Codes: []string{"plugin:market:list"}})
		route.Get("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Post("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Put("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Delete("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
	})
}

// SSE terminal routes.
package routes

import (
	"go.laravel.com/routing"
	terminal "madong/apps/admin/handlers/devtools/terminal"
	"madong/apps/shared/middleware"
)

func registerTerminalRoutes(route *routing.Router) {
	// --- /terminal/* : SSE terminal with Golden-locked fixed argv catalog ---
	// Both the exact /terminal SSE route and the /terminal/{rest...} catch-all
	// are needed: http.ServeMux's wildcard does not match zero extra segments.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/terminal", terminal.Dispatch).Timeout(0)
		route.Match([]string{"GET", "POST", "PUT", "DELETE"}, "/terminal/{rest...}", terminal.Dispatch).Timeout(0)
	})
}

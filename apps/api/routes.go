package api

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"madong/apps/shared/middleware"
)

// API registers the front-end website endpoints behind JWT + permission codes.
// It is registered before the admin catch-all so /web/* resolves here.
func API(route *routing.Router, _ *config.Config) {
	registerPluginRoutes(route)
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).
		Match([]string{"GET", "POST", "PUT", "DELETE"}, "/web/{rest...}", Dispatch).Timeout(0)
}

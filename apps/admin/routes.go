package admin

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	approutes "madong/apps/admin/routes"
)

// API registers every /adminapi route. The domain route tables, generated
// dispatch table and catalog metadata live under apps/admin/routes.
func API(route *routing.Router, cfg *config.Config) {
	approutes.Mount(route, cfg)
}

// Dispatch resolves the generated /{rest...} domain table.
func Dispatch(r *web.Request) *web.Response {
	return approutes.Dispatch(r)
}

// WebDispatch resolves the /web/{rest...} site-configuration table.
func WebDispatch(r *web.Request) *web.Response {
	return approutes.WebDispatch(r)
}

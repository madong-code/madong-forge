package api

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	approutes "madong/apps/api/routes"
)

// FrontendAPI registers the front-end /api/* surface on the bare router.
// The domain route tables live under apps/api/routes.
func FrontendAPI(route *routing.Router, _ *config.Config) {
	approutes.Mount(route)
}

// API is a compatibility no-op for callers that still mount the legacy
// /adminapi router; the /adminapi/web/* endpoints now live in apps/admin.
func API(*routing.Router, *config.Config) {}

// FrontendRoute describes one registered /api/* endpoint.
type FrontendRoute = approutes.FrontendRoute

// FrontendRoutes exposes the registered /api/* route table for contract tests.
func FrontendRoutes() []approutes.FrontendRoute {
	return approutes.FrontendRoutes()
}

// MatchFrontendRoute resolves a concrete /api/* path to its route template.
func MatchFrontendRoute(method, path string) (string, bool) {
	return approutes.MatchFrontendRoute(method, path)
}

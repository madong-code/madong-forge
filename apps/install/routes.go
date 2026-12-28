package install

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"madong/apps/install/handlers/install"
)

// API registers the anonymous setup wizard endpoints. Install runs before the
// admin catch-all so the wizard stays accessible on an uninitialized system.
func API(route *routing.Router, _ *config.Config) {
	route.Get("/install/agreement", install.Agreement)
	route.Get("/install/check", install.Check)
	route.Get("/install/mode", install.Mode)
	route.Get("/install/edition", install.Edition)
	route.Get("/install/framework", install.Framework)
	route.Get("/install/environment", install.Environment)
	route.Post("/install/test-database", install.TestDatabase)
	route.Post("/install/validate-config", install.ValidateConfig)
	// The shared install frontend drives the wizard with EventSource (GET),
	// while API clients may also POST JSON. Long migrations need Timeout(0).
	route.Get("/install", install.Install).Timeout(0)
	route.Post("/install", install.Install).Timeout(0)
}

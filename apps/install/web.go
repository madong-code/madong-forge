package install

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"madong/apps/shared"
	"path/filepath"
)

// Web serves the shared madong install frontend from public/install as an SPA.
// /install and /install/* fall back to index.html when no physical asset exists.
func Web(route *routing.Router, cfg *config.Config) {
	base := "."
	if cfg != nil && cfg.App.BasePath != "" {
		base = cfg.App.BasePath
	}
	dir := filepath.Join(base, "public", "install")
	spa := shared.SPAHandler(dir, "/install")

	route.Handle("GET /install", spa)
	route.Handle("GET /install/{path...}", spa)
}

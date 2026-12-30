// Package api is the madong front-end (site) API application. It owns every
// /api/* endpoint ported from PHP app/api, mounted on the bare router so it
// runs without the /adminapi prefix or the admin JWT stack.
package api

import (
	"embed"
	laravel "go.laravel.com"
	svcapi "madong/apps/api/services"
	corelang "madong/core/lang"
)

//go:embed views
var apiViews embed.FS

//go:embed lang
var apiLang embed.FS

// Frontend implements laravel.Package.
type Frontend struct{}

// New returns the front-end API package for bootstrap.Options().Packages.
func New() laravel.Package { return Frontend{} }

// Register mounts the front-end API on the registrar.
func (Frontend) Register(app *laravel.Registrar) error {
	app.Bare(FrontendAPI)
	app.Services(svcapi.Build(app.Env()))
	app.Views("api", apiViews)
	_ = corelang.RegisterAppTranslations("api", apiLang)

	return nil
}

// Package api is the madong front-end (site) API application. It owns the
// website configuration, site menu and friendly-link endpoints under /adminapi/web.
package api

import (
	"embed"
	laravel "go.laravel.com"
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
	app.API(API)
	app.Views("api", apiViews)
	_ = corelang.RegisterAppTranslations("api", apiLang)

	return nil
}

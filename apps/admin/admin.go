// Package admin is the madong admin application package. It registers its own
// routes, views, translations, migrations, seeders, jobs, listeners, middleware
// and application services with the Laravel Go registrar.
package admin

import (
	"embed"
	laravel "go.laravel.com"
	"madong/apps/admin/jobs"
	"madong/apps/admin/listeners"
	"madong/apps/admin/services"
	"madong/apps/commands"
	"madong/apps/shared/middleware"
	corelang "madong/core/lang"
	"madong/database/migrations"
	"madong/database/seeders"
)

//go:embed views
var adminViews embed.FS

//go:embed lang
var adminLang embed.FS

// Admin implements laravel.Package.
type Admin struct{}

// New returns the admin application package for bootstrap.Options().Packages.
func New() laravel.Package { return Admin{} }

// Register mounts the admin application on the registrar.
func (Admin) Register(app *laravel.Registrar) error {
	app.API(API)
	app.Web(Web)
	app.Middleware(func(m *laravel.Middleware) {
		middleware.Register(m, app.Config())
	})
	app.Views("admin", adminViews)
	_ = corelang.RegisterAppTranslations("admin", adminLang)
	app.Migrations(migrations.All...)
	app.Seeders(seeders.All...)
	app.Listeners(listeners.All...)
	app.Jobs(jobs.All...)
	app.Services(services.Build(app.Env()))
	app.Commands(commands.Commands()...)
	app.Schedule(commands.Schedule)

	return nil
}

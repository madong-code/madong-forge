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
	"madong/apps/admin/services/communication"
	"madong/apps/commands"
	"madong/apps/shared/middleware"
	corelang "madong/core/lang"
	coreplugin "madong/core/plugin"
	"madong/database/migrations"
	"madong/database/seeders"
	"net/http"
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
	// sys_crontab tasks are executed by bootstrap.Serve's second-level
	// scheduler (six-field cron with dynamic reload), not schedule:work.
	registerPushWebSocket()

	return nil
}

// registerPushWebSocket mounts the in-process Pusher-compatible WebSocket
// (/app/{app_key}) as a raw handler on the root HTTP server. Registration is
// idempotent so repeated Options() calls in tests keep one handler.
func registerPushWebSocket() {
	if coreplugin.RawHandlersFor("/app/") != nil {
		return
	}
	coreplugin.RegisterRawHandlers(coreplugin.RawHandlerRegistration{
		Path:    "/app/",
		Handler: http.HandlerFunc(communication.PushWebSocketHandler),
	})
}

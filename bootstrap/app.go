package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"madong/apps/admin"
	"madong/apps/api"
	"madong/apps/install"
	"madong/apps/shared"
	"madong/config"
)

// Options assembles the madong application from its sub-applications.
// install and api register their routes before admin's catch-all;
// each app owns its routes, handlers, services, views, translations and,
// where applicable, migrations, commands, schedule and middleware.
func Options() laravel.Options {
	config.Load()
	shared.RegisterTranslations()
	ApplyPluginExtensions()

	return laravel.Options{
		Packages: []laravel.Package{
			install.New(),
			api.New(),
			admin.New(),
		},
		Routes: laravel.Routes{
			APIPrefix: "/adminapi",
			Health:    "/up",
		},
		LogHandler: ConsoleLogHandler,
		Drivers:    []db.Driver{mysql.Driver, postgres.Driver, sqlite.Driver},
	}
}

package bootstrap

import (
	"strings"

	laravel "go.laravel.com"
	laravelconfig "go.laravel.com/config"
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
		Configure:  configureDatabase,
	}
}

// configureDatabase keeps the legacy DB_CONNECTION=<driver> setting working.
// go.laravel.com resolves DB_CONNECTION against Database.Connections and
// refuses to start when the name is not registered, while the install wizard
// and existing .env files still write DB_CONNECTION=mysql. Register the
// driver name as an alias of the embedded DATABASE_URL connection.
func configureDatabase(cfg *laravelconfig.Config, _ *laravelconfig.Env) {
	name := strings.TrimSpace(cfg.Database.Default)
	if name == "" {
		return
	}
	if cfg.Database.Connections == nil {
		cfg.Database.Connections = map[string]laravelconfig.Connection{}
	}
	if _, ok := cfg.Database.Connections[name]; ok {
		return
	}
	switch strings.ToLower(name) {
	case "mysql", "mariadb", "postgres", "postgresql", "sqlite":
		cfg.Database.Connections[name] = cfg.Database.Connection
	default:
		return
	}
}

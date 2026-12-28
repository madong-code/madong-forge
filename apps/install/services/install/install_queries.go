// Package install holds data access for the installer: target database
// connections, migrations and the initial sys_admin row.
package install

import (
	"context"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"madong/database/migrations"
)

const TableAdmin = "sys_admin"

// DBConfig describes the target database connection opened by the installer.
type DBConfig struct {
	URL      string
	BasePath string
}

// OpenTarget opens a framework DB pool bound to the submitted database URL
// and returns a context carrying that connection plus its close function.
func OpenTarget(ctx context.Context, cfg DBConfig) (context.Context, func(), error) {
	conn, err := db.Open(db.Config{
		URL:      cfg.URL,
		BasePath: cfg.BasePath,
	}, mysql.Driver)
	if err != nil {
		return nil, nil, err
	}

	return conn.Context(ctx), func() { _ = conn.Close() }, nil
}

// Migrate runs every Go migration against the connection bound to ctx.
func Migrate(ctx context.Context, starting func(string)) (int, error) {
	migrator := db.Migrator{
		DB:         db.From(ctx),
		Migrations: migrations.All,
		Starting:   starting,
	}

	return migrator.Migrate(ctx)
}

// AdminExists reports whether a sys_admin row with id is present.
func AdminExists(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableAdmin).WhereEq("id", id).Exists(ctx)
}

// UpdateAdmin applies values to one sys_admin row by id.
func UpdateAdmin(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableAdmin).WhereEq("id", id).Update(ctx, values)
	return err
}

// InsertAdmin adds one sys_admin row.
func InsertAdmin(ctx context.Context, values db.Values) error {
	return db.Table(TableAdmin).Insert(ctx, values)
}

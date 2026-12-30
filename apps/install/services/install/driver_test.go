package install

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDatabaseDriverSelection(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]any
		env  string
		want string
	}{
		{"default mysql", map[string]any{}, "", DriverMySQL},
		{"explicit postgres", map[string]any{"driver": "pgsql"}, "", DriverPostgres},
		{"explicit sqlite", map[string]any{"db_driver": "sqlite3"}, "", DriverSQLite},
		{"mariadb", map[string]any{"driver": "mariadb"}, "", DriverMySQL},
		{"env connection", map[string]any{}, DriverPostgres, DriverPostgres},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DB_CONNECTION", tc.env)
			t.Setenv("DATABASE_URL", "")
			if got := databaseDriver(tc.cfg); got != tc.want {
				t.Fatalf("driver = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDatabaseURLByDriver(t *testing.T) {
	t.Setenv("DB_CONNECTION", "")
	t.Setenv("DATABASE_URL", "")
	mysqlCfg := map[string]any{"host": "127.0.0.1", "port": "3306", "username": "root", "password": "root", "database": "madong"}
	if got, want := databaseURL(mysqlCfg), "mysql://root:root@127.0.0.1:3306/madong"; got != want {
		t.Fatalf("mysql url = %q, want %q", got, want)
	}
	pgCfg := map[string]any{"driver": "postgres", "host": "127.0.0.1", "port": "5432", "username": "pg", "password": "secret", "database": "madong"}
	if got, want := databaseURL(pgCfg), "postgres://pg:secret@127.0.0.1:5432/madong"; got != want {
		t.Fatalf("postgres url = %q, want %q", got, want)
	}
	sqliteCfg := map[string]any{"driver": "sqlite", "database": "storage/database.sqlite"}
	if got, want := databaseURL(sqliteCfg), "sqlite:storage/database.sqlite"; got != want {
		t.Fatalf("sqlite url = %q, want %q", got, want)
	}
	if got := driversForURL("postgres://pg@127.0.0.1:5432/madong"); len(got) != 1 {
		t.Fatalf("postgres drivers = %v, want 1", got)
	}
	if got := driversForURL("sqlite:storage/database.sqlite"); len(got) != 1 {
		t.Fatalf("sqlite drivers = %v, want 1", got)
	}
}

func TestValidateDatabaseConfigByDriver(t *testing.T) {
	t.Setenv("DB_CONNECTION", "")
	t.Setenv("DATABASE_URL", "")
	if errs := ValidateDatabaseConfig(map[string]any{"driver": "sqlite", "database": "storage/database.sqlite"}); len(errs) != 0 {
		t.Fatalf("sqlite should not require host/port: %v", errs)
	}
	if errs := ValidateDatabaseConfig(map[string]any{"driver": "postgres", "host": "127.0.0.1", "port": "5432", "username": "pg", "password": "x", "database": "madong"}); len(errs) != 0 {
		t.Fatalf("postgres config should be valid: %v", errs)
	}
	if errs := ValidateDatabaseConfig(map[string]any{"driver": "postgres", "database": "madong"}); len(errs) == 0 {
		t.Fatal("postgres must still require host/port/credentials")
	}
}

func TestSQLiteMigrationsEndToEnd(t *testing.T) {
	t.Setenv("DB_CONNECTION", "")
	t.Setenv("DATABASE_URL", "")
	dir := t.TempDir()
	cfg := map[string]any{
		"driver":   "sqlite",
		"database": filepath.Join(dir, "nested", "madong.sqlite"),
	}
	if err := ensureDatabase(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	ctx, closeTarget, err := OpenTarget(context.Background(), DBConfig{URL: databaseURL(cfg), BasePath: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer closeTarget()
	count, err := Migrate(ctx, nil)
	if err != nil {
		t.Fatalf("sqlite migrations failed: %v", err)
	}
	if count == 0 {
		t.Fatal("expected migrations to run on sqlite")
	}
}

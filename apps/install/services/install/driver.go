package install

import (
	"context"
	"database/sql"
	"fmt"
	mysqldrv "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	DriverMySQL    = "mysql"
	DriverPostgres = "postgres"
	DriverSQLite   = "sqlite"
)

// databaseDriver resolves the target engine from the installer form (driver /
// db_driver), DB_CONNECTION, or DATABASE_URL's scheme. MySQL stays the default
// for backward compatibility with existing installs and wizard payloads.
func databaseDriver(cfg map[string]any) string {
	raw := firstNonBlank(asString(cfg["driver"]), firstNonBlank(asString(cfg["db_driver"]), os.Getenv("DB_CONNECTION")))
	if raw == "" {
		if inferred := driverFromScheme(os.Getenv("DATABASE_URL")); inferred != "" {
			return inferred
		}
		return DriverMySQL
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "postgres", "postgresql", "pgsql":
		return DriverPostgres
	case "sqlite", "sqlite3":
		return DriverSQLite
	case "mysql", "mariadb":
		return DriverMySQL
	default:
		return DriverMySQL
	}
}

func driverFromScheme(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "mysql", "mariadb":
		return DriverMySQL
	case "postgres", "postgresql":
		return DriverPostgres
	case "sqlite", "sqlite3":
		return DriverSQLite
	}
	return ""
}

// driversForURL returns the framework drivers eligible for one DATABASE_URL.
// Returning all three lets db.Open pick the driver by URL scheme, while
// passing a single driver avoids unnecessary scanning of the other engines.
func driversForURL(raw string) []db.Driver {
	switch driverFromScheme(raw) {
	case DriverPostgres:
		return []db.Driver{postgres.Driver}
	case DriverSQLite:
		return []db.Driver{sqlite.Driver}
	default:
		return []db.Driver{mysql.Driver, postgres.Driver, sqlite.Driver}
	}
}

func defaultPort(driver string) string {
	switch driver {
	case DriverPostgres:
		return "5432"
	default:
		return "3306"
	}
}

// openPool opens a database/sql connection for the requested driver without
// depending on a database name (used by connection tests and CREATE DATABASE).
func openPool(cfg map[string]any, database string) (*sql.DB, error) {
	driver := databaseDriver(cfg)
	switch driver {
	case DriverPostgres:
		host := strings.TrimSpace(asString(cfg["host"]))
		port := firstNonBlank(asString(cfg["port"]), defaultPort(driver))
		u := url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(asString(cfg["username"]), asString(cfg["password"])),
			Host:     net.JoinHostPort(host, port),
			Path:     "/" + database,
			RawQuery: "sslmode=disable",
		}
		return sql.Open("pgx", u.String())
	case DriverSQLite:
		path := database
		if path == "" {
			path = asString(cfg["database"])
		}
		return sql.Open("sqlite", path)
	default:
		host := strings.TrimSpace(asString(cfg["host"]))
		port := firstNonBlank(asString(cfg["port"]), defaultPort(driver))
		mysqlCfg := mysqldrv.Config{
			User:                 asString(cfg["username"]),
			Passwd:               asString(cfg["password"]),
			Net:                  "tcp",
			Addr:                 net.JoinHostPort(host, port),
			DBName:               database,
			AllowNativePasswords: true,
			Timeout:              5 * time.Second,
		}
		return sql.Open("mysql", mysqlCfg.FormatDSN())
	}
}

// ensureDatabase prepares the target database before migrations run.
// MySQL creates it directly; PostgreSQL creates it from the maintenance
// database when permitted; SQLite creates the file on first open.
func ensureDatabase(ctx context.Context, cfg map[string]any) error {
	driver := databaseDriver(cfg)
	name := asString(cfg["database"])
	switch driver {
	case DriverSQLite:
		if path := filepath.Dir(name); path != "" && path != "." {
			return os.MkdirAll(path, 0o755)
		}
		return nil
	case DriverPostgres:
		pool, err := openPool(cfg, "postgres")
		if err != nil {
			return err
		}
		defer pool.Close()
		var exists bool
		if err := pool.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
			return fmt.Errorf("检查 PostgreSQL 数据库失败: %w", err)
		}
		if exists {
			return nil
		}
		// The database name is constrained by dbNamePattern before reaching here.
		if _, err := pool.ExecContext(ctx, `CREATE DATABASE "`+name+`"`); err != nil {
			return fmt.Errorf("创建 PostgreSQL 数据库失败（请预先创建数据库或授予 CREATEDB 权限）: %w", err)
		}
		return nil
	default:
		pool, err := openPool(cfg, "")
		if err != nil {
			return err
		}
		defer pool.Close()
		// The database name is constrained by dbNamePattern before reaching here.
		_, err = pool.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
		if err != nil {
			return fmt.Errorf("创建数据库失败: %w", err)
		}
		return nil
	}
}

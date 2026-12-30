package bootstrap

import (
	"testing"

	laravelconfig "go.laravel.com/config"
)

func TestConfigureDatabaseRegistersDriverAlias(t *testing.T) {
	for _, name := range []string{"mysql", "mariadb", "postgres", "postgresql", "sqlite"} {
		cfg := &laravelconfig.Config{}
		cfg.Database.Default = name
		cfg.Database.Connection.URL = "mysql://user:pass@127.0.0.1:3306/app"

		configureDatabase(cfg, nil)

		conn, ok := cfg.Database.Connections[name]
		if !ok {
			t.Fatalf("DB_CONNECTION=%s was not registered: %#v", name, cfg.Database.Connections)
		}
		if conn.URL != cfg.Database.Connection.URL {
			t.Fatalf("DB_CONNECTION=%s aliased %q, want embedded URL %q", name, conn.URL, cfg.Database.Connection.URL)
		}
	}
}

func TestConfigureDatabaseLeavesUnknownAndEmptyNames(t *testing.T) {
	cfg := &laravelconfig.Config{}
	configureDatabase(cfg, nil)
	if len(cfg.Database.Connections) != 0 {
		t.Fatalf("empty DB_CONNECTION must not register connections: %#v", cfg.Database.Connections)
	}

	cfg.Database.Default = "reporting"
	configureDatabase(cfg, nil)
	if _, ok := cfg.Database.Connections["reporting"]; ok {
		t.Fatal("unknown named connection must stay undefined")
	}

	cfg.Database.Default = "mysql"
	cfg.Database.Connections = map[string]laravelconfig.Connection{"mysql": {URL: "mysql://custom"}}
	configureDatabase(cfg, nil)
	if got := cfg.Database.Connections["mysql"].URL; got != "mysql://custom" {
		t.Fatalf("existing named connection overwritten: %q", got)
	}
}

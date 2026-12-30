package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallEnvDefaultsAllowDeployedOperations(t *testing.T) {
	old := Get()
	t.Cleanup(func() {
		mu.Lock()
		current = old
		mu.Unlock()
	})

	dir := t.TempDir()
	t.Setenv("APP_ENV", "production")
	cfg := LoadFrom(dir)
	env := cfg.Install.Env
	if env.Mode() != "production" {
		t.Fatalf("mode = %q, want production", env.Mode())
	}
	if env.AutoCreateEnabled() {
		t.Fatal("environment check must not auto-create directories by default")
	}
	if !env.AllowsOperation() {
		t.Fatal("install/uninstall/update must stay available in deployed environments by default")
	}
}

func TestInstallEnvDetectionAndOverrides(t *testing.T) {
	old := Get()
	t.Cleanup(func() {
		mu.Lock()
		current = old
		mu.Unlock()
	})

	dir := t.TempDir()
	t.Setenv("APP_ENV", "local")
	cfg := LoadFrom(dir)
	if !cfg.Install.Env.IsDevelopment() {
		t.Fatal("APP_ENV=local must be detected as development")
	}

	t.Setenv("APP_ENV", "production")
	t.Setenv("MADONG_INSTALL_ENVIRONMENT", "development")
	t.Setenv("MADONG_INSTALL_AUTO_CREATE_DIRS", "true")
	t.Setenv("MADONG_INSTALL_ALLOW_IN_PRODUCTION", "false")
	t.Setenv("MADONG_INSTALL_BASE_PATH", "/srv/madong")
	cfg = LoadFrom(dir)
	if !cfg.Install.Env.IsDevelopment() {
		t.Fatal("MADONG_INSTALL_ENVIRONMENT must override APP_ENV")
	}
	if !cfg.Install.Env.AutoCreateEnabled() {
		t.Fatal("MADONG_INSTALL_AUTO_CREATE_DIRS=true must enable auto creation")
	}
	if cfg.Install.Env.BasePath != "/srv/madong" {
		t.Fatalf("base_path = %q, want /srv/madong", cfg.Install.Env.BasePath)
	}
	// Development mode always allows operations even when allow_in_production=false.
	if !cfg.Install.Env.AllowsOperation() {
		t.Fatal("development operations must not be blocked by allow_in_production=false")
	}

	t.Setenv("MADONG_INSTALL_ENVIRONMENT", "production")
	cfg = LoadFrom(dir)
	if cfg.Install.Env.AllowsOperation() {
		t.Fatal("allow_in_production=false must block production operations")
	}
}

func TestInstallEnvLocalConfigMerge(t *testing.T) {
	old := Get()
	t.Cleanup(func() {
		mu.Lock()
		current = old
		mu.Unlock()
	})

	dir := t.TempDir()
	raw := `{"install":{"env":{"environment":"production","base_path":"/opt/madong","auto_create_dirs":false,"allow_in_production":false}}}`
	if err := os.WriteFile(filepath.Join(dir, "config.local.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "development")
	cfg := LoadFrom(dir)
	if !cfg.Install.Env.IsProduction() || cfg.Install.Env.BasePath != "/opt/madong" || cfg.Install.Env.AllowsOperation() {
		t.Fatalf("config.local.json overrides failed: %+v", cfg.Install.Env)
	}
}

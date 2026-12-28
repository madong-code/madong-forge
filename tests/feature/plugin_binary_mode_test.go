package feature_test

import (
	"fmt"
	"go.laravel.com/db"
	"madong/config"
	"madong/core/plugin"
	"madong/tests"
	"os"
	"path/filepath"
	"testing"
)

// TestPluginBinaryModeLifecycle verifies install/uninstall with no frontend
// source projects: public/admin supplies the prebuilt pages, template source
// deployment and npm merging are skipped, while migrations, seeds, menus and
// the SSE contract stay identical to source mode.
func TestPluginBinaryModeLifecycle(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "plugin")
	runtime := filepath.Join(tmp, "runtime")
	missingAdmin := filepath.Join(tmp, "no-template-admin")
	missingWeb := filepath.Join(tmp, "no-template-web")

	t.Setenv("MADONG_PLUGIN_MODE", "binary")
	t.Setenv("MADONG_PLUGIN_ROOT", root)
	t.Setenv("MADONG_PLUGIN_RUNTIME", runtime)
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", missingAdmin)
	t.Setenv("MADONG_PLUGIN_WEB_TEMPLATE", missingWeb)
	config.LoadFrom("..")
	t.Cleanup(func() {
		_ = os.Setenv("MADONG_PLUGIN_MODE", "auto")
		config.Load()
	})

	key := "binary_mode_demo"
	backendBase, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	p := writePluginFixture(t, backendBase, root, key, "1.0.0", true)
	if err := os.WriteFile(p.ManifestPath(key), []byte(`{"key":"`+key+`","title":"Binary Mode Demo","version":"1.0.0","type":"madong:app","uninstall":{"drop_tables":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	table := key + "_items"
	base := "0000_01_01_000000_create_" + table
	migrationName := "plugin:" + key + ":" + base
	migration := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (id BIGINT UNSIGNED NOT NULL PRIMARY KEY, title VARCHAR(64) NOT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;\n", table)
	if err := os.WriteFile(filepath.Join(p.MigrationsDir(key), base+".up.sql"), []byte(migration), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.MigrationsDir(key), base+".down.sql"), []byte("DROP TABLE IF EXISTS "+table+";\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.SeedersDir(key), table+".json"), []byte(`[{"id":1,"title":"binary seed"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	menu := fmt.Sprintf(`[{"name":"Binary Demo","component":"/%s/views/%s/index","title":"Binary Demo"}]`, key, key)
	if err := os.WriteFile(p.MenuPath(key), []byte(menu), 0o644); err != nil {
		t.Fatal(err)
	}

	client := tests.New(t, tests.IsolatedDB("ddl"))
	ctx := client.Context()

	if !p.IsBinary() {
		t.Fatal("expected binary mode")
	}
	report := plugin.CheckInstall(ctx, p, key)
	if report.OverallStatus != "failed" {
		t.Fatalf("unbaked plugin should fail check: %+v", report)
	}
	plugin.MarkBaked(key)
	report = plugin.CheckInstall(ctx, p, key)
	if report.OverallStatus != "success" {
		t.Fatalf("baked plugin check = %+v", report)
	}
	for _, dir := range []string{missingAdmin, missingWeb} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("binary mode must not create %s", dir)
		}
	}

	send, names := collectEvents(t)
	if err := plugin.Install(ctx, p, key, "local", send); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !hasEvent(*names, "progress") || !hasEvent(*names, "completed") {
		t.Fatalf("install events = %v", *names)
	}

	marker, ok := plugin.LoadInstalled(p, key)
	if !ok {
		t.Fatal("installed marker missing")
	}
	if marker.TemplatesPending || marker.DependencyStatus != "none" {
		t.Fatalf("unexpected binary marker: %+v", marker)
	}
	for _, dir := range []string{missingAdmin, missingWeb} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("binary mode must not deploy templates into %s", dir)
		}
	}

	var migrations []struct {
		Migration string `db:"migration"`
	}
	if err := db.SelectInto(ctx, &migrations, "SELECT migration FROM migrations WHERE migration = ?", migrationName); err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 1 {
		t.Fatalf("plugin migration record = %v, want 1", migrations)
	}
	var rows []struct {
		ID    int64  `db:"id"`
		Title string `db:"title"`
	}
	if err := db.SelectInto(ctx, &rows, "SELECT id, title FROM "+table); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Title != "binary seed" {
		t.Fatalf("seeded rows = %v", rows)
	}
	var menuCount int
	if err := db.From(ctx).QueryRowContext(ctx, "SELECT COUNT(*) FROM sys_menu WHERE source = ?", "plugin:"+key).Scan(&menuCount); err != nil || menuCount == 0 {
		t.Fatalf("plugin menus = %d, err = %v", menuCount, err)
	}

	send, names = collectEvents(t)
	if err := plugin.Uninstall(ctx, p, key, send); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if !hasEvent(*names, "completed") {
		t.Fatalf("uninstall events = %v", *names)
	}
	if _, ok := plugin.LoadInstalled(p, key); ok {
		t.Fatal("installed marker must be removed")
	}
	var remaining int
	if err := db.From(ctx).QueryRowContext(ctx, "SELECT COUNT(*) FROM migrations WHERE migration = ?", migrationName).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("plugin migration record after uninstall = %d, err = %v", remaining, err)
	}
	if err := db.SelectInto(ctx, &rows, "SELECT id, title FROM "+table); err == nil {
		t.Fatalf("table %s should be dropped by .down.sql", table)
	}
	if err := db.From(ctx).QueryRowContext(ctx, "SELECT COUNT(*) FROM sys_menu WHERE source = ?", "plugin:"+key).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("plugin menus after uninstall = %d, err = %v", remaining, err)
	}
	if info, err := os.Stat(filepath.Join(p.PublicAdminDir(), "index.html")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("public/admin must stay untouched: %v", err)
	}
}

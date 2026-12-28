package feature_test

import (
	"crypto/md5"
	"encoding/hex"
	"go.laravel.com/web"
	"madong/apps/shared/enum"
	"madong/bootstrap"
	"madong/config"
	"madong/core/foundation/enums"
	"madong/core/foundation/sse"
	corelang "madong/core/lang"
	"madong/core/plugin"
	"madong/tests"
	"os"
	"path/filepath"
	"testing"
)

func writePluginFixture(t *testing.T, base, root, key, version string, modern bool) plugin.Paths {
	t.Helper()
	pkg := filepath.Join(root, key)
	sqlDir := filepath.Join(pkg, "resource", "database")
	var menuPath, adminTemplate, manifestPath string
	if modern {
		menuPath = filepath.Join(pkg, "resource", "data", "menu")
		adminTemplate = filepath.Join(pkg, "resource", "template", "admin", "views", key)
		manifestPath = filepath.Join(pkg, "config", "plugin.json")
	} else {
		menuPath = filepath.Join(pkg, "menu")
		adminTemplate = filepath.Join(pkg, "admin", "views", key)
		manifestPath = filepath.Join(pkg, "plugin.json")
	}
	for _, dir := range []string{
		filepath.Dir(manifestPath), filepath.Join(sqlDir, "migrations"),
		filepath.Join(sqlDir, "seeders"), menuPath, adminTemplate,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"key":"` + key + `","title":"Lifecycle Test","version":"` + version + `","type":"madong:app"}`
	files := map[string]string{
		manifestPath:                              manifest,
		filepath.Join(menuPath, "admin.json"):     "[]\n",
		filepath.Join(adminTemplate, "index.vue"): "<template><div>" + key + " " + version + "</div></template>\n",
		filepath.Join(sqlDir, "migrations", "0000_01_01_000000_create_"+key+".up.sql"):   "-- version " + version + "\n",
		filepath.Join(sqlDir, "migrations", "0000_01_01_000000_create_"+key+".down.sql"): "-- rollback\n",
		filepath.Join(sqlDir, "seeders", key+".json"):                                    "[]\n",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := plugin.ResolvePaths(base)
	if p.MigrationsDir(key) != filepath.Join(sqlDir, "migrations") {
		t.Fatalf("MigrationsDir = %q", p.MigrationsDir(key))
	}
	if p.MenuPath(key) != filepath.Join(menuPath, "admin.json") {
		t.Fatalf("MenuPath = %q", p.MenuPath(key))
	}
	return p
}

func collectEvents(t *testing.T) (plugin.Sender, *[]string) {
	t.Helper()
	var names []string
	return func(ev sse.Event) error {
		names = append(names, ev.Name)
		return nil
	}, &names
}

func hasEvent(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}

func TestPluginLifecycleNewLayout(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "plugin")
	runtime := filepath.Join(tmp, "runtime")
	adminTarget := filepath.Join(tmp, "frontend", "admin")
	t.Setenv("MADONG_PLUGIN_ROOT", root)
	t.Setenv("MADONG_PLUGIN_RUNTIME", runtime)
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", adminTarget)
	config.LoadFrom("..")

	key := "lifecycle_new"
	base, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	p := writePluginFixture(t, base, root, key, "1.0.0", true)
	send, names := collectEvents(t)
	client := tests.New(t)
	ctx := client.Context()

	if err := plugin.Install(ctx, p, key, "local", send); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !hasEvent(*names, "progress") || !hasEvent(*names, "completed") {
		t.Fatalf("install events = %v", *names)
	}
	source := filepath.Join(p.ResourceDir(key), "template", "admin", "views", key, "index.vue")
	deployed := filepath.Join(p.AdminTemplateDir(key), "views", key, "index.vue")
	src, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := os.ReadFile(deployed)
	if err != nil {
		t.Fatalf("deployed template missing: %v", err)
	}
	if md5.Sum(src) != md5.Sum(dst) {
		t.Fatalf("template MD5 mismatch: %s vs %s", hex.EncodeToString(src), hex.EncodeToString(dst))
	}
	if _, err := os.Stat(p.RegistryPath()); err != nil {
		t.Fatalf("dependency registry missing: %v", err)
	}

	// Upgrade to 2.0.0
	manifest := `{"key":"` + key + `","title":"Lifecycle Test","version":"2.0.0","type":"madong:app"}`
	if err := os.WriteFile(p.ManifestPath(key), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("<template><div>"+key+" 2.0.0</div></template>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	send, names = collectEvents(t)
	if err := plugin.Upgrade(ctx, p, key, send); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if !hasEvent(*names, "completed") {
		t.Fatalf("upgrade events = %v", *names)
	}
	installed, ok := plugin.LoadInstalled(p, key)
	if !ok || installed.Version != "2.0.0" {
		t.Fatalf("installed marker after upgrade = %#v, %v", installed, ok)
	}
	if backups, _ := filepath.Glob(filepath.Join(p.BackupDir(), key+"-1.0.0.json")); len(backups) != 1 {
		t.Fatalf("upgrade backup missing: %v", backups)
	}

	send, names = collectEvents(t)
	if err := plugin.Uninstall(ctx, p, key, send); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if !hasEvent(*names, "completed") {
		t.Fatalf("uninstall events = %v", *names)
	}
	if _, err := os.Stat(deployed); !os.IsNotExist(err) {
		t.Fatalf("deployed template should be removed on uninstall")
	}
}

func TestPluginLegacyLayout(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "plugin")
	runtime := filepath.Join(tmp, "runtime")
	adminTarget := filepath.Join(tmp, "frontend", "admin")
	t.Setenv("MADONG_PLUGIN_ROOT", root)
	t.Setenv("MADONG_PLUGIN_RUNTIME", runtime)
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", adminTarget)
	config.LoadFrom("..")

	key := "lifecycle_legacy"
	base, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	p := writePluginFixture(t, base, root, key, "1.0.0", false)
	send, names := collectEvents(t)
	ctx := tests.New(t).Context()
	if err := plugin.Install(ctx, p, key, "local", send); err != nil {
		t.Fatalf("legacy install: %v", err)
	}
	if !hasEvent(*names, "completed") {
		t.Fatalf("legacy install events = %v", *names)
	}
	send, _ = collectEvents(t)
	if err := plugin.Uninstall(ctx, p, key, send); err != nil {
		t.Fatalf("legacy uninstall: %v", err)
	}
}

func TestPluginTemplateConfigOverride(t *testing.T) {
	tmp := t.TempDir()
	workspace := filepath.Join(tmp, "workspace")
	backend := filepath.Join(workspace, "backend")
	root := filepath.Join(backend, "plugin")
	runtime := filepath.Join(backend, "storage", "plugin")
	for _, dir := range []string{
		filepath.Join(workspace, "template", "admin"),
		filepath.Join(workspace, "template", "web"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MADONG_PLUGIN_ROOT", root)
	t.Setenv("MADONG_PLUGIN_RUNTIME", runtime)
	// No MADONG_PLUGIN_*_TEMPLATE override: manifest template config applies.
	config.LoadFrom("..")

	key := "template_override"
	p := writePluginFixture(t, backend, root, key, "1.0.0", true)
	manifest := `{"key":"` + key + `","title":"Template Override","version":"1.0.0","type":"madong:app","template":{"admin":"template/standalone/plugin"}}`
	if err := os.WriteFile(p.ManifestPath(key), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	send, _ := collectEvents(t)
	ctx := tests.New(t).Context()
	if err := plugin.Install(ctx, p, key, "local", send); err != nil {
		t.Fatalf("install: %v", err)
	}
	custom := filepath.Join(workspace, "template", "standalone", "plugin", key, "views", key, "index.vue")
	if _, err := os.Stat(custom); err != nil {
		t.Fatalf("manifest template target not deployed: %v", err)
	}
	defaultTarget := filepath.Join(p.AdminTemplateDir(key), "views", key, "index.vue")
	if _, err := os.Stat(defaultTarget); !os.IsNotExist(err) {
		t.Fatalf("default template target should remain unused: %v", err)
	}

	send, _ = collectEvents(t)
	if err := plugin.Uninstall(ctx, p, key, send); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(custom); !os.IsNotExist(err) {
		t.Fatalf("manifest template target should be removed on uninstall: %v", err)
	}
}

func TestCompileTimePluginExtensions(t *testing.T) {
	plugin.ResetExtensions()
	defer plugin.ResetExtensions()

	plugin.RegisterEnums(plugin.EnumRegistration{
		Code:    "plugin.ExtTestStatus",
		Options: []enums.Option{{Label: "已编译", Value: 1, Color: "#1890ff"}},
		Aliases: []string{"sys_ext_test_status"},
	})
	plugin.RegisterTranslations(plugin.TranslationRegistration{
		PluginKey: "ext_test",
		Locale:    "zh_CN",
		File:      "common",
		Data:      map[string]any{"hello": "编译期插件"},
	})
	plugin.RegisterMigrations(plugin.MigrationRegistration{
		PluginKey: "ext_test",
		Name:      "0000_01_01_000000_create_ext_test",
	})
	plugin.RegisterRoutes(plugin.RouteRegistration{
		Method: "GET", Path: "/plugin-ext/ping", Permission: "",
		Handler: func(*web.Request) *web.Response { return nil },
	})
	plugin.RegisterAPIRoutes(plugin.RouteRegistration{
		Method: "GET", Path: "/web/plugin-ext/ping",
		Handler: func(*web.Request) *web.Response { return nil },
	})

	if ext := plugin.Collected(); len(ext.Enums) != 1 || len(ext.Translations) != 1 || len(ext.Routes) != 2 || len(ext.Migrations) != 1 {
		t.Fatalf("collected extensions = %#v", ext)
	}
	if got := plugin.MigrationsFor("ext_test"); len(got) != 1 || got[0].Name != "0000_01_01_000000_create_ext_test" {
		t.Fatalf("registered migrations = %+v", got)
	}
	if admin := plugin.RoutesFor(plugin.GroupAdmin); len(admin) != 1 || admin[0].Path != "/plugin-ext/ping" {
		t.Fatalf("admin routes = %#v", admin)
	}
	if api := plugin.RoutesFor(plugin.GroupAPI); len(api) != 1 || api[0].Path != "/web/plugin-ext/ping" {
		t.Fatalf("api routes = %#v", api)
	}
	// Apply through bootstrap (enums + translations) and verify namespace isolation.
	bootstrap.ApplyPluginExtensions()
	if got := enum.Lookup("sys_ext_test_status"); len(got) != 1 || got[0].Label != "已编译" {
		t.Fatalf("registered enum lookup = %+v", got)
	}
	if text, ok := corelang.Translate("zh_CN", "plugin.ext_test.common.hello", nil); !ok || text != "编译期插件" {
		t.Fatalf("registered translation = %q, %v", text, ok)
	}
}

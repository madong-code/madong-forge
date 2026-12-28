package feature_test

import (
	"archive/zip"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"
	"madong/apps/shared/enum"
	corelang "madong/core/lang"
	coreplugin "madong/core/plugin"
	"madong/tests"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDemoPluginOneStopFlow exercises the full shared-admin plugin lifecycle
// against the real madong_demo example Go plugin:
// market list -> environment check -> develop build/publish -> install SSE ->
// demo API/enum/translation -> uninstall SSE -> install from published zip ->
// uninstall -> delete package + release.
func TestDemoPluginOneStopFlow(t *testing.T) {
	const key = "madong_demo"
	// Keep deployed frontend templates inside the test's temp tree so the
	// uninstall/develop DELETE cleanup never wipes template/admin/src/plugin.
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", filepath.Join(t.TempDir(), "admin-plugin"))
	t.Setenv("MADONG_PLUGIN_WEB_TEMPLATE", filepath.Join(t.TempDir(), "web-plugin"))
	client := tests.New(t, tests.IsolatedDB("ddl"))
	auth := loginSuper(t, client)
	ctx := auth.Context()
	p := coreplugin.ResolvePaths("../..")
	backup := filepath.Join(t.TempDir(), key+"_source")
	if err := copyPluginTree(p.PluginDir(key), backup); err != nil {
		t.Fatalf("backup demo plugin source: %v", err)
	}

	// Clean any residue from an interrupted run before starting.
	resetDemoPlugin(t, auth, p, key, backup)
	t.Cleanup(func() {
		resetDemoPlugin(t, auth, p, key, backup)
	})

	// 1. Market + develop listings both see the packaged demo plugin.
	list := object(t, okData(t, auth.Get("/adminapi/plugin?limit=100").AssertOK()))
	found := false
	for _, raw := range list["items"].([]any) {
		item := raw.(map[string]any)
		if item["code"] == key {
			found = true
			if item["is_local"].(float64) != 1 || item["is_installed"].(bool) {
				t.Fatalf("demo plugin should be local and uninstalled: %v", item)
			}
		}
	}
	if !found {
		t.Fatalf("demo plugin missing from market list: %v", list["items"])
	}

	develop := object(t, okData(t, auth.Get("/adminapi/plugin/develop?keyword="+key).AssertOK()))
	rows := develop["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("expected 1 develop row for %s, got %v", key, rows)
	}
	id := rows[0].(map[string]any)["id"].(string)

	// 2. Install environment check passes.
	env := object(t, okData(t, auth.Get("/adminapi/plugin/check-environment?code="+key).AssertOK()))
	if env["overall_status"] != nil && env["overall_status"] != "success" {
		t.Fatalf("environment check failed: %v", env)
	}
	for _, raw := range env["paths"].([]any) {
		check := raw.(map[string]any)
		if check["status"] != "success" {
			t.Fatalf("environment check row failed: %v", check)
		}
	}

	// 3. Build/publish produces a zip + release descriptor + sys_plugin row.
	build := object(t, okData(t, auth.PostJSON("/adminapi/plugin/develop/"+id+"/build", map[string]any{})))
	if build["plugin_key"] != key || build["has_frontend"] != true {
		t.Fatalf("build response mismatch: %v", build)
	}
	zipPath, _ := build["zip_path"].(string)
	if !strings.HasSuffix(zipPath, key+".zip") {
		t.Fatalf("unexpected zip_path: %q", zipPath)
	}
	release := object(t, build["release"].(map[string]any))
	sha, _ := release["sha256"].(string)
	if len(sha) != 64 {
		t.Fatalf("expected sha256 in release, got %v", release)
	}
	showRelease := object(t, okData(t, auth.Get("/adminapi/plugin/"+key+"/release").AssertOK()))
	if showRelease["sha256"] != sha {
		t.Fatalf("release endpoint sha mismatch: %v", showRelease)
	}
	download := object(t, okData(t, auth.Get("/adminapi/plugin/"+key+"/download").AssertOK()))
	if download["sha256"] != sha || download["downloaded"] != true {
		t.Fatalf("download info missing release: %v", download)
	}
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open published zip: %v", err)
	}
	packed := map[string]bool{}
	for _, file := range archive.File {
		packed[file.Name] = true
		if strings.Contains(file.Name, "installed.json") {
			t.Fatalf("published zip must not contain installed.json: %s", file.Name)
		}
	}
	_ = archive.Close()
	for _, want := range []string{
		".gitignore",
		"config/plugin.json",
		"resource/data/menu/admin.json",
		"resource/template/admin/views/madong_demo/index.vue",
	} {
		if !packed[want] {
			t.Fatalf("published zip missing %s: %v", want, packed)
		}
	}

	// 4. Install via the shared SSE contract.
	install := auth.Get("/adminapi/plugin/" + key + "/install?source=local").AssertOK()
	for _, want := range []string{
		"event: progress", "event: completed", "插件安装完成",
		"madong_demo: beforeInstall", "madong_demo: 菜单注入完成", "madong_demo: afterInstall",
	} {
		if !strings.Contains(install.Body, want) {
			t.Fatalf("install SSE missing %q: %s", want, install.Body)
		}
	}
	if _, ok := coreplugin.LoadInstalled(p, key); !ok {
		t.Fatal("installed.json missing after install")
	}
	if !fileExists(filepath.Join(p.AdminTemplateDir(key), "views", key, "index.vue")) {
		t.Fatal("demo admin template was not deployed")
	}
	menus, err := db.Table("sys_menu").WhereEq("source", "plugin:"+key).Get[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err != nil || len(menus) != 3 {
		t.Fatalf("expected 3 injected demo menus, got %d, err=%v", len(menus), err)
	}
	notes, err := db.Table("demo_notes").Get[struct {
		ID    int64  `db:"id"`
		Title string `db:"title"`
	}](ctx)
	if err != nil || len(notes) != 1 || notes[0].Title != "欢迎使用 madong_demo" {
		t.Fatalf("migration seed missing: %+v, err=%v", notes, err)
	}
	migrationRows, err := db.Select[struct {
		Migration string `db:"migration"`
	}](ctx, "SELECT migration FROM migrations WHERE migration LIKE ?", "plugin:"+key+":%")
	if err != nil || len(migrationRows) != 1 || migrationRows[0].Migration != "plugin:"+key+":0000_01_01_000000_create_demo_notes" {
		t.Fatalf("plugin migration record missing: %+v, err=%v", migrationRows, err)
	}
	columns, err := schema.Columns(ctx, "demo_notes")
	if err != nil {
		t.Fatalf("inspect demo_notes columns: %v", err)
	}
	colTypes := map[string]string{}
	colComments := map[string]string{}
	for _, col := range columns {
		colTypes[col.Name] = col.Type
		colComments[col.Name] = col.Comment
	}
	if colTypes["id"] != "bigint" || colTypes["created_at"] != "int" || colTypes["status"] != "tinyint" || colComments["title"] != "便签标题" {
		t.Fatalf("Go migration schema mismatch: types=%+v comments=%+v", colTypes, colComments)
	}
	pluginRow, err := db.Table("sys_plugin").WhereEq("key", key).First[struct {
		ID          int64  `db:"id"`
		InstalledAt *int64 `db:"installed_at"`
	}](ctx)
	if err != nil || pluginRow.ID == 0 || pluginRow.InstalledAt == nil {
		t.Fatalf("sys_plugin row / installed_at missing after install: %+v, err=%v", pluginRow, err)
	}

	// 5. Compiled-in extension: routes, enum, translation, command.
	listed, ok := okData(t, auth.Get("/adminapi/demo/notes").AssertOK()).([]any)
	if !ok || len(listed) != 1 {
		t.Fatalf("demo notes endpoint mismatch: %v", listed)
	}
	created := object(t, okData(t, auth.PostJSON("/adminapi/demo/notes", map[string]any{
		"title":   "一条龙测试便签",
		"content": "由 feature 测试创建",
	})))
	if created["title"] != "一条龙测试便签" {
		t.Fatalf("demo notes create mismatch: %v", created)
	}
	public, ok := okData(t, auth.Get("/adminapi/web/demo/notes/public").AssertOK()).([]any)
	if !ok || len(public) != 2 {
		t.Fatalf("plugin api endpoint mismatch: %v", public)
	}
	if got := enum.Lookup("sys_demo_note_status"); len(got) != 2 {
		t.Fatalf("demo enum not registered: %+v", got)
	}
	if text, ok := corelang.Translate("zh_CN", "plugin.madong_demo.common.title", nil); !ok || text != "Go 示例插件" {
		t.Fatalf("demo translation missing: %q, %v", text, ok)
	}

	// 6. Uninstall reverses SQL, menus, templates and marker.
	uninstall := auth.Get("/adminapi/plugin/" + key + "/uninstall").AssertOK()
	for _, want := range []string{
		"event: completed", "插件卸载成功",
		"madong_demo: beforeUninstall", "madong_demo: 模板清理完成", "madong_demo: afterUninstall",
	} {
		if !strings.Contains(uninstall.Body, want) {
			t.Fatalf("uninstall SSE missing %q: %s", want, uninstall.Body)
		}
	}
	if _, ok := coreplugin.LoadInstalled(p, key); ok {
		t.Fatal("installed.json should be removed on uninstall")
	}
	if fileExists(filepath.Join(p.AdminTemplateDir(key), "views", key, "index.vue")) {
		t.Fatal("deployed template should be removed on uninstall")
	}
	if count := tableCount(t, ctx, "demo_notes"); count != 0 {
		t.Fatalf("down migration should drop demo_notes, got count=%d", count)
	}
	remaining, err := db.Select[struct {
		Migration string `db:"migration"`
	}](ctx, "SELECT migration FROM migrations WHERE migration LIKE ?", "plugin:"+key+":%")
	if err != nil || len(remaining) != 0 {
		t.Fatalf("plugin migration records should be removed on uninstall: %+v, err=%v", remaining, err)
	}
	if count := pluginMenuCount(t, ctx, key); count != 0 {
		t.Fatalf("menus should be cleared on uninstall, got %d", count)
	}
	uninstalledRow, err := db.Table("sys_plugin").WhereEq("key", key).First[struct {
		InstalledAt *int64 `db:"installed_at"`
	}](ctx)
	if err != nil || uninstalledRow.InstalledAt != nil {
		t.Fatalf("sys_plugin.installed_at should be cleared on uninstall: %+v, err=%v", uninstalledRow, err)
	}

	// 7. Publish-to-install: remove the package dir and install from the zip.
	if err := os.RemoveAll(p.PluginDir(key)); err != nil {
		t.Fatal(err)
	}
	reinstall := auth.Get("/adminapi/plugin/" + key + "/install?source=release").AssertOK()
	for _, want := range []string{"event: progress", "event: completed", "解包发布包", "插件安装完成"} {
		if !strings.Contains(reinstall.Body, want) {
			t.Fatalf("release install SSE missing %q: %s", want, reinstall.Body)
		}
	}
	if !fileExists(p.ManifestPath(key)) || tableCount(t, ctx, "demo_notes") != 1 {
		t.Fatal("release install did not restore package + demo_notes seed")
	}
	auth.Get("/adminapi/plugin/" + key + "/uninstall").AssertOK()

	// 8. Delete removes the package, zip, release descriptor and sys_plugin row.
	okData(t, auth.Delete("/adminapi/plugin/develop/"+id).AssertOK())
	if p.Exists(key) || fileExists(p.ZipPath(key)) || fileExists(p.ReleasePath(key)) {
		t.Fatal("delete left package/release files behind")
	}
	if count := pluginLogCount(t, ctx, key); count != 0 {
		t.Fatalf("delete should remove plugin logs, got %d", count)
	}
}

func tableCount(t *testing.T, ctx context.Context, table string) int {
	t.Helper()
	rows, err := db.Table(table).Get[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err != nil {
		// Table may legitimately be dropped by the down migration.
		return 0
	}
	return len(rows)
}

func pluginMenuCount(t *testing.T, ctx context.Context, key string) int {
	t.Helper()
	rows, err := db.Table("sys_menu").WhereEq("source", "plugin:"+key).Get[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func pluginLogCount(t *testing.T, ctx context.Context, key string) int {
	t.Helper()
	rows, err := db.Table("sys_plugin_log").WhereEq("key", key).Get[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err != nil {
		t.Fatal(err)
	}
	return len(rows)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// resetDemoPlugin brings the demo plugin back to its packaged, uninstalled,
// unpublished state so tests are repeatable, restoring the source tree from
// the test's backup when a develop DELETE removed it.
func resetDemoPlugin(t *testing.T, auth *laraveltest.Client, p coreplugin.Paths, key, backup string) {
	t.Helper()
	ctx := auth.Context()

	if _, ok := coreplugin.LoadInstalled(p, key); ok {
		_ = auth.Get("/adminapi/plugin/" + key + "/uninstall")
	}
	_, _ = db.Table("sys_menu").WhereEq("source", "plugin:"+key).Delete(ctx)
	_, _ = db.Table("sys_plugin_log").WhereEq("key", key).Delete(ctx)
	_, _ = db.Table("sys_plugin").WhereEq("key", key).Delete(ctx)
	_, _ = db.Unprepared(ctx, "DROP TABLE IF EXISTS demo_notes")
	coreplugin.RemoveRelease(p, key)
	_ = os.RemoveAll(p.AdminTemplateDir(key))
	_ = os.RemoveAll(p.WebTemplateDir(key))

	if !p.Exists(key) {
		if err := copyPluginTree(backup, p.PluginDir(key)); err != nil {
			t.Fatalf("restore demo plugin source: %v", err)
		}
	}
}

func copyPluginTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, raw, 0o644)
	})
}

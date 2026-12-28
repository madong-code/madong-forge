package feature_test

import (
	coreplugin "madong/core/plugin"
	"madong/tests"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// object casts the envelope data from okData to a JSON object.
func object(t *testing.T, data any) map[string]any {
	t.Helper()
	obj, ok := data.(map[string]any)
	if !ok {
		t.Fatalf("expected object data, got %T: %v", data, data)
	}

	return obj
}

// TestPluginDevelopAndDispatch covers the declarative plugin develop surface
// and the {rest...} dispatcher that replaces the PHP overlapping route group.
func TestPluginDevelopAndDispatch(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	list := object(t, okData(t, auth.Get("/adminapi/plugin").AssertOK()))
	if _, ok := list["items"]; !ok {
		t.Fatalf("plugin market list missing items: %v", list)
	}

	if _, ok := okData(t, auth.Get("/adminapi/plugin/select").AssertOK()).([]any); !ok {
		t.Fatal("plugin select should be an array")
	}

	env := object(t, okData(t, auth.Get("/adminapi/plugin/check-environment?code=demo_test_plugin").AssertOK()))
	if _, ok := env["paths"]; !ok {
		t.Fatalf("check-environment missing paths: %v", env)
	}

	key := "feature_demo"
	paths := coreplugin.ResolvePaths("../..")
	dir := paths.PluginDir(key)
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
		_ = os.RemoveAll(filepath.Join(paths.RuntimeDir(), key+".zip"))
		_ = os.RemoveAll(filepath.Join(paths.RuntimeDir(), key+".release.json"))
	})
	_ = os.RemoveAll(dir)

	created := object(t, okData(t, auth.PostJSON("/adminapi/plugin/develop", map[string]any{
		"key":   key,
		"title": "Feature Demo",
		"desc":  "from feature test",
	})))
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("missing plugin id: %v", created)
	}

	// The scaffold mirrors the host four-layer layout: config/ and resource/
	// sit beside internal/, database uses versioned migrations + JSON seeders,
	// and .gitignore excludes config/installed.json from builds.
	internalDir := paths.InternalDir(key)
	for _, sub := range []string{
		"handlers/admin/" + key, "handlers/api/" + key,
		"services", "shared", "models",
		"middleware", "routes", "commands", "lang/zh_CN",
	} {
		want := filepath.Join(internalDir, filepath.FromSlash(sub))
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("scaffold missing %s: %v", want, err)
		}
	}
	resourceDir := paths.ResourceDir(key)
	for _, sub := range []string{
		"data/menu", "template/admin/views/" + key, "template/admin/api",
		"database/migrations", "database/seeders",
	} {
		want := filepath.Join(resourceDir, filepath.FromSlash(sub))
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("scaffold missing resource %s: %v", want, err)
		}
	}
	for _, want := range []string{paths.ManifestPath(key), paths.IgnorePath(key)} {
		if info, err := os.Stat(want); err != nil || info.IsDir() {
			t.Fatalf("scaffold missing file %s: %v", want, err)
		}
	}
	for _, obsolete := range []string{"dao", "schema", "adminapi"} {
		want := filepath.Join(internalDir, obsolete)
		if _, err := os.Stat(want); !os.IsNotExist(err) {
			t.Fatalf("scaffold should not create %s", want)
		}
	}

	show := object(t, okData(t, auth.Get("/adminapi/plugin/develop/"+id).AssertOK()))
	if show["key"] != key {
		t.Fatalf("develop show key mismatch: %v", show)
	}

	okData(t, auth.PutJSON("/adminapi/plugin/develop/"+id, map[string]any{"title": "Feature Demo v2"}))
	build := object(t, okData(t, auth.PostJSON("/adminapi/plugin/develop/"+id+"/build", map[string]any{})))
	if build["plugin_key"] != key {
		t.Fatalf("build response mismatch: %v", build)
	}

	detail := object(t, okData(t, auth.Get("/adminapi/plugin/"+key).AssertOK()))
	if detail["code"] != key {
		t.Fatalf("detail response mismatch: %v", detail)
	}

	// The local install SSE pipeline streams events over a single response.
	res := auth.Get("/adminapi/plugin/" + key + "/install?source=local").AssertOK()
	if !strings.Contains(res.Body, "event:") {
		t.Fatalf("install expected SSE frames, got: %s", res.Body)
	}

	uninstall := auth.Get("/adminapi/plugin/" + key + "/uninstall").AssertOK()
	if !strings.Contains(uninstall.Body, "event:") {
		t.Fatalf("uninstall expected SSE frames, got: %s", uninstall.Body)
	}

	okData(t, auth.Delete("/adminapi/plugin/develop/"+id).AssertOK())

	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("plugin directory should be removed: %v", err)
	}
}

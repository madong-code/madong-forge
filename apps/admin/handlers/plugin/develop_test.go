package plugin

import (
	"encoding/base64"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreplugin "madong/core/plugin"
)

func TestScaffoldPackageMirrorsFrameworkLayout(t *testing.T) {
	root := t.TempDir()
	engine := coreplugin.Paths{Base: filepath.Join(root, "backend"), Project: root}
	key := "test-plugin"
	err := scaffoldPackage(engine, struct {
		Title   string `json:"title"`
		Key     string `json:"key"`
		Desc    string `json:"desc"`
		Version string `json:"version"`
		Author  string `json:"author"`
		Type    string `json:"type"`
		Icon    string `json:"icon"`
		Cover   string `json:"cover"`
	}{Title: "Test Plugin", Key: key, Desc: "scaffold test"})
	if err != nil {
		t.Fatalf("scaffoldPackage: %v", err)
	}

	dir := engine.PluginDir(key)
	goFiles := []string{
		filepath.Join(dir, "register.go"),
		filepath.Join(dir, "install.go"),
		filepath.Join(engine.ResourceDir(key), "database", "migrations", "0000_01_01_000000_create_"+key+"_tables.go"),
		filepath.Join(dir, "tests", "plugin_test.go"),
	}
	for _, path := range goFiles {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("missing scaffold file %s: %v", path, err)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), path, raw, parser.AllErrors); err != nil {
			t.Fatalf("generated Go file %s does not parse: %v", path, err)
		}
	}

	register, _ := os.ReadFile(goFiles[0])
	if !strings.Contains(string(register), "package test_plugin") ||
		!strings.Contains(string(register), `_ "madong/plugin/test-plugin/resource/database/migrations"`) {
		t.Fatalf("register.go missing framework registration: %s", register)
	}
	install, _ := os.ReadFile(goFiles[1])
	if !strings.Contains(string(install), "RegisterInstallHooks") ||
		!strings.Contains(string(install), "DefaultInstallMenus") {
		t.Fatalf("install.go missing install hooks: %s", install)
	}
	migration, _ := os.ReadFile(goFiles[2])
	if !strings.Contains(string(migration), "RegisterMigrations") ||
		!strings.Contains(string(migration), `pluginKey     = "test-plugin"`) {
		t.Fatalf("migration missing compile-time registration: %s", migration)
	}

	testFile, _ := os.ReadFile(goFiles[3])
	if !strings.Contains(string(testFile), "package test_plugin_test") ||
		!strings.Contains(string(testFile), `coreplugin.ResolvePaths("../../..")`) {
		t.Fatalf("tests/plugin_test.go missing framework assertions: %s", testFile)
	}
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, "_test.go") && filepath.Dir(path) != filepath.Join(dir, "tests") {
			t.Fatalf("test file must stay under tests/, found %s", path)
		}
		return nil
	})

	sqlFiles, err := filepath.Glob(filepath.Join(engine.MigrationsDir(key), "*.sql"))
	if err != nil || len(sqlFiles) != 0 {
		t.Fatalf("scaffold must not generate SQL migrations, found %v (%v)", sqlFiles, err)
	}

	manifest, err := coreplugin.LoadManifest(engine, key)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if manifest.Template["admin"] != "template/admin/src/plugin" || manifest.Template["web"] != "template/web/app/plugin" {
		t.Fatalf("manifest missing template locations: %+v", manifest.Template)
	}
	if !manifest.Uninstall.DropTables || !manifest.Uninstall.RemoveDeps {
		t.Fatalf("manifest uninstall defaults not set: %+v", manifest.Uninstall)
	}

	for _, sub := range []string{
		"resource/database/seeders/" + key + ".json",
		"resource/data/menu/admin.json",
		"resource/template/admin/api/" + key + ".ts",
		"resource/template/admin/views/" + key + "/index.vue",
		"internal/lang/zh_CN/common.json",
		"internal/lang/en/common.json",
		"public/icon.png",
		"public/cover.png",
	} {
		path := filepath.Join(dir, filepath.FromSlash(sub))
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			t.Fatalf("scaffold missing %s: %v", path, err)
		}
	}
}

func TestWriteBase64ImageAcceptsUploadPaths(t *testing.T) {
	root := t.TempDir()
	engine := coreplugin.Paths{Base: root, Project: root}

	uploadDir := filepath.Join(root, "storage", "app", "public", "avatar", "202612")
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("\x89PNG\r\n\x1a\nuploaded-plugin-icon")
	uploadPath := filepath.Join(uploadDir, "icon.png")
	if err := os.WriteFile(uploadPath, want, 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		data string
	}{
		{"upload path", "/upload/avatar/202612/icon.png"},
		{"upload url", "http://127.0.0.1:8500/upload/avatar/202612/icon.png"},
		{"data uri", "data:image/png;base64," + base64.StdEncoding.EncodeToString(want)},
		{"absolute path", uploadPath},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(root, "out", tc.name+".png")
			if err := writeBase64Image(engine, out, tc.data); err != nil {
				t.Fatalf("writeBase64Image(%q): %v", tc.data, err)
			}
			got, err := os.ReadFile(out)
			if err != nil || string(got) != string(want) {
				t.Fatalf("image bytes mismatch: got %q, err %v", got, err)
			}
		})
	}

	// Broken input must fall back to the placeholder instead of aborting creation.
	out := filepath.Join(root, "out", "fallback.png")
	if err := writeBase64Image(engine, out, "/upload/avatar/202612/missing.png"); err != nil {
		t.Fatalf("fallback should not fail: %v", err)
	}
	got, err := os.ReadFile(out)
	expected, _ := base64.StdEncoding.DecodeString(tinyPNG)
	if err != nil || string(got) != string(expected) {
		t.Fatalf("expected tinyPNG fallback, got %q (%v)", got, err)
	}
}

func TestGoPackageName(t *testing.T) {
	cases := map[string]string{
		"test":         "test",
		"madong_demo":  "madong_demo",
		"test-plugin":  "test_plugin",
		"1plugin":      "plugin_1plugin",
		"type":         "plugin_type",
		"package-name": "package_name",
	}
	for key, want := range cases {
		if got := goPackageName(key); got != want {
			t.Errorf("goPackageName(%q) = %q, want %q", key, got, want)
		}
	}
}

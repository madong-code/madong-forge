package plugin_test

import (
	"archive/zip"
	"madong/config"
	"madong/core/plugin"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestPathPreferenceAndLegacyFallback(t *testing.T) {
	temp := t.TempDir()
	root := filepath.Join(temp, "plugin")
	key := "manifest_demo"
	configDir := filepath.Join(root, key, "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := plugin.ResolvePaths(temp)

	legacy := filepath.Join(configDir, "plugin.json")
	if err := os.WriteFile(legacy, []byte(`{"key":"`+key+`","version":"1.0.0","type":"madong:app"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := p.ManifestPath(key); got != legacy {
		t.Fatalf("legacy ManifestPath = %q, want %q", got, legacy)
	}
	if m, err := plugin.LoadManifest(p, key); err != nil || m.Version != "1.0.0" {
		t.Fatalf("legacy LoadManifest = %+v, %v", m, err)
	}

	info := filepath.Join(configDir, "info.json")
	if err := os.WriteFile(info, []byte(`{"key":"`+key+`","version":"2.0.0","type":"madong:app"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := p.ManifestPath(key); got != info {
		t.Fatalf("preferred ManifestPath = %q, want %q", got, info)
	}
	if m, err := plugin.LoadManifest(p, key); err != nil || m.Version != "2.0.0" {
		t.Fatalf("preferred LoadManifest = %+v, %v", m, err)
	}
}

func TestBuildZipRespectsIgnoreList(t *testing.T) {
	temp := t.TempDir()
	root := filepath.Join(temp, "plugin")
	key := "ignore_demo"
	pkg := filepath.Join(root, key)
	if err := os.MkdirAll(filepath.Join(pkg, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pkg, "resource", "template", "admin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pkg, "storage", "cache"), 0o755); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"config/info.json":                     `{"key":"ignore_demo","version":"1.0.0","type":"madong:app"}`,
		"config/installed.json":                `{"status":"installed"}`,
		".gitignore":                           "/config/installed.json\n/storage/\n*.tmp\n",
		"resource/template/admin/index.vue":    "<template>demo</template>\n",
		"storage/cache/scratch.txt":            "ignore me",
		"resource/template/admin/leftover.tmp": "ignore me too",
	}
	for rel, content := range files {
		path := filepath.Join(pkg, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("MADONG_PLUGIN_ROOT", root)
	t.Setenv("MADONG_PLUGIN_RUNTIME", filepath.Join(temp, "runtime"))
	config.Load()
	p := plugin.ResolvePaths(temp)

	zipPath, count, err := plugin.BuildZip(p, key)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	if count != 3 {
		t.Fatalf("packed files = %d, want 3 (manifest, .gitignore, vue)", count)
	}

	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()

	packed := map[string]bool{}
	for _, file := range archive.File {
		packed[file.Name] = true
		if strings.Contains(file.Name, "installed.json") || strings.Contains(file.Name, "storage/") || strings.HasSuffix(file.Name, ".tmp") {
			t.Errorf("ignored file packed: %s", file.Name)
		}
	}
	for _, want := range []string{
		"config/info.json",
		".gitignore",
		"resource/template/admin/index.vue",
	} {
		if !packed[want] {
			t.Errorf("missing expected file %s in %v", want, packed)
		}
	}
}

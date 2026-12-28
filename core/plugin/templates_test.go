package plugin

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExtraClientEndpointTemplates(t *testing.T) {
	root := t.TempDir()
	for _, project := range []string{"template/admin", "template/web"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(project)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	engine := Paths{Base: filepath.Join(root, "backend"), Project: root}
	key := "client_demo"

	configDir := engine.ConfigDir(key)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestJSON := `{
		"key": "client_demo",
		"title": "Client Demo",
		"template": {"cms": "template/cms/src/plugin", "h5": "custom/h5/src/plugin", "../escape": "bad"}
	}`
	if err := os.WriteFile(filepath.Join(configDir, "info.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest, err := LoadManifest(engine, key)
	if err != nil {
		t.Fatal(err)
	}

	wantEndpoints := []string{"admin", "web", "cms", "h5", "uniapp"}
	for _, endpoint := range wantEndpoints {
		dir := filepath.Join(engine.TemplateSourceDir(key, endpoint, manifest), "pages")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, endpoint+".vue"), []byte("<template/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if got := engine.TemplateEndpoints(key, manifest); !reflect.DeepEqual(got, wantEndpoints) {
		t.Fatalf("TemplateEndpoints = %v, want %v", got, wantEndpoints)
	}

	targets := map[string]string{
		"admin":  filepath.Join(root, "template", "admin", "src", "plugin", key),
		"web":    filepath.Join(root, "template", "web", "app", "plugin", key),
		"cms":    filepath.Join(root, "template", "cms", "src", "plugin", key),
		"h5":     filepath.Join(root, "custom", "h5", "src", "plugin", key),
		"uniapp": filepath.Join(root, "template", "uniapp", "src", "plugin", key),
	}
	for endpoint, want := range targets {
		if got := engine.TemplateTargetDir(key, endpoint, manifest); got != want {
			t.Errorf("TemplateTargetDir(%q) = %q, want %q", endpoint, got, want)
		}
	}

	results, err := CopyTemplates(engine, key)
	if err != nil {
		t.Fatalf("CopyTemplates: %v", err)
	}
	if len(results) != len(wantEndpoints) {
		t.Fatalf("CopyTemplates deployed %d endpoints, want %d: %+v", len(results), len(wantEndpoints), results)
	}
	for endpoint, target := range targets {
		file := filepath.Join(target, "pages", endpoint+".vue")
		if _, err := os.Stat(file); err != nil {
			t.Errorf("endpoint %q template not deployed to %s: %v", endpoint, file, err)
		}
	}

	if err := DeleteTemplates(engine, key); err != nil {
		t.Fatalf("DeleteTemplates: %v", err)
	}
	for endpoint, target := range targets {
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("endpoint %q template not cleaned at %s (err %v)", endpoint, target, err)
		}
	}
}

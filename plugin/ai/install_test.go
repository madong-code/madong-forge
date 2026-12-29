package ai

import (
	"os"
	"path/filepath"
	"testing"

	coreplugin "madong/core/plugin"
)

func TestDeployStandaloneTemplatesToDeclaredTarget(t *testing.T) {
	root := t.TempDir()
	backend := filepath.Join(root, "backend")
	p := coreplugin.Paths{Base: backend, Project: root}
	key := "ai"

	manifestDir := p.ConfigDir(key)
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("config", "info.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manifestDir, "info.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	source := p.TemplateSourceDir(key, "ai-client", nil)
	if err := os.MkdirAll(filepath.Join(source, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "src", "workbench.ts"), []byte("export {}"), 0o644); err != nil {
		t.Fatal(err)
	}

	results, err := deployStandaloneTemplates(p, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "template", "ai-client")
	if len(results) != 1 || results[0].Endpoint != "ai-client" || results[0].Target != want {
		t.Fatalf("unexpected standalone results: %+v, want target %s", results, want)
	}
	if _, err := os.Stat(filepath.Join(want, "src", "workbench.ts")); err != nil {
		t.Fatalf("standalone template not deployed to %s: %v", want, err)
	}
	if _, err := os.Stat(filepath.Join(want, "src", "plugin", "ai")); !os.IsNotExist(err) {
		t.Fatalf("standalone template leaked into generic endpoint target (err %v)", err)
	}
}

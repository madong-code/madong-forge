package config_test

import (
	"madong/config"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigPriority(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MADONG_PLUGIN_ROOT", "")
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", "")
	t.Setenv("MADONG_PLUGIN_WEB_TEMPLATE", "")
	t.Setenv("MADONG_LANG_DEFAULT", "")

	cfg := config.LoadFrom(base)
	if cfg.Plugin.Root != "plugin" || cfg.Plugin.Runtime != "storage/plugin" || cfg.Lang.Default != "zh_CN" {
		t.Fatalf("embedded defaults = %#v", cfg)
	}

	if err := os.WriteFile(filepath.Join(base, "config.local.json"), []byte(`{
		"plugin":{"root":"custom_plugin","runtime":"storage/custom"},
		"lang":{"default":"en"}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = config.LoadFrom(base)
	if cfg.Plugin.Root != "custom_plugin" || cfg.Plugin.Runtime != "storage/custom" || cfg.Lang.Default != "en" {
		t.Fatalf("local override = %#v", cfg)
	}

	t.Setenv("MADONG_PLUGIN_ROOT", "env_plugin")
	t.Setenv("MADONG_PLUGIN_ADMIN_TEMPLATE", "env/admin-plugin")
	t.Setenv("MADONG_PLUGIN_WEB_TEMPLATE", "env/web-plugin")
	t.Setenv("MADONG_LANG_DEFAULT", "zh_CN")
	cfg = config.LoadFrom(base)
	if cfg.Plugin.Root != "env_plugin" || cfg.Plugin.AdminTemplate != "env/admin-plugin" ||
		cfg.Plugin.WebTemplate != "env/web-plugin" || cfg.Lang.Default != "zh_CN" {
		t.Fatalf("env override = %#v", cfg)
	}
	if got := cfg.Abs("env_plugin"); got != filepath.Join(base, "env_plugin") {
		t.Fatalf("Abs = %q", got)
	}
}

func TestBinaryModeAnchorsProjectPath(t *testing.T) {
	base := t.TempDir()
	t.Setenv("MADONG_PLUGIN_MODE", "binary")
	cfg := config.LoadFrom(base)
	if cfg.Plugin.Mode != "binary" || !cfg.IsBinaryMode() {
		t.Fatalf("binary mode config = %#v", cfg.Plugin)
	}
	want := filepath.Join(base, "template", "admin", "src", "plugin")
	if got := cfg.ProjectPath("template/admin/src/plugin"); got != want {
		t.Fatalf("ProjectPath = %q, want %q", got, want)
	}

	t.Setenv("MADONG_PLUGIN_MODE", "auto")
	cfg = config.LoadFrom(base)
	if cfg.IsBinaryMode() {
		t.Fatal("auto mode should not be reported as binary")
	}
}

func TestWorkspaceRootIgnoresBackendDirectoryName(t *testing.T) {
	t.Setenv("MADONG_PLUGIN_MODE", "auto")

	workspace := t.TempDir()
	backend := filepath.Join(workspace, "madong-server")
	if err := os.MkdirAll(filepath.Join(backend, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "template", "admin"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.LoadFrom(backend)
	if got, want := config.WorkspaceRoot(backend, false), workspace; got != want {
		t.Fatalf("WorkspaceRoot = %q, want %q", got, want)
	}
	if got, want := cfg.ProjectPath("template/admin/src/plugin"), filepath.Join(workspace, "template", "admin", "src", "plugin"); got != want {
		t.Fatalf("ProjectPath = %q, want %q", got, want)
	}

	// Self-contained deployment with template/ inside the application root.
	selfContained := filepath.Join(workspace, "deployed")
	if err := os.MkdirAll(filepath.Join(selfContained, "template", "admin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := config.WorkspaceRoot(selfContained, false); got != selfContained {
		t.Fatalf("self-contained WorkspaceRoot = %q, want %q", got, selfContained)
	}
	if got := config.WorkspaceRoot(backend, true); got != backend {
		t.Fatalf("binary WorkspaceRoot = %q, want %q", got, backend)
	}
}

func TestInstallDownloadDefaultsEmbedded(t *testing.T) {
	dl := config.LoadFrom(t.TempDir()).Install.Download
	if dl.Mirror != "github" || dl.Method != "git" || dl.DefaultBranch != "main" {
		t.Fatalf("unexpected download defaults: %+v", dl)
	}
	if got := dl.Mirrors["github"].Repositories["single"]; got != "https://github.com/madong-code/madong-single.git" {
		t.Fatalf("default single repo = %q", got)
	}
	if dl.Templates["admin"] != "template/admin" || dl.Extra["skills"] != "skills" {
		t.Fatalf("unexpected template targets: %+v %+v", dl.Templates, dl.Extra)
	}
}

func TestMCPConfigPriority(t *testing.T) {
	t.Setenv("MADONG_MCP_ENABLE", "")
	t.Setenv("MADONG_MCP_ENDPOINT", "")
	t.Setenv("MADONG_MCP_STATELESS", "")
	t.Setenv("MADONG_MCP_ALLOW_ANONYMOUS", "")
	t.Setenv("MADONG_MCP_API_KEY", "")

	base := t.TempDir()
	cfg := config.LoadFrom(base)
	if !cfg.MCP.Enabled() || cfg.MCP.Endpoint != "/mcp" || cfg.MCP.IsStateless() ||
		!cfg.MCP.AllowAnonymous() || cfg.MCP.Auth.APIKeys["dev-editor-key-local"].Name != "dev-editor" {
		t.Fatalf("unexpected MCP defaults: %+v", cfg.MCP)
	}

	if err := os.WriteFile(filepath.Join(base, "config.local.json"), []byte(`{
		"mcp":{"enable":false,"endpoint":"/ai/mcp","stateless":true,"auth":{"allow_anonymous":false},"tools":{"db_query":false}}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = config.LoadFrom(base)
	if cfg.MCP.Enabled() || cfg.MCP.Endpoint != "/ai/mcp" || !cfg.MCP.IsStateless() ||
		cfg.MCP.AllowAnonymous() || cfg.MCP.Tools["db_query"] {
		t.Fatalf("local MCP override = %+v", cfg.MCP)
	}

	t.Setenv("MADONG_MCP_ENABLE", "true")
	t.Setenv("MADONG_MCP_ALLOW_ANONYMOUS", "1")
	t.Setenv("MADONG_MCP_API_KEY", "local-test-key")
	cfg = config.LoadFrom(base)
	if !cfg.MCP.Enabled() || !cfg.MCP.AllowAnonymous() ||
		cfg.MCP.Auth.APIKeys["local-test-key"].Name != "env" {
		t.Fatalf("env MCP override = %+v", cfg.MCP)
	}
}

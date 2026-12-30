package terminal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"madong/config"
)

func writeTerminalConfig(t *testing.T, dir, content string) {
	t.Helper()
	cfgDir := filepath.Join(dir, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "app.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "terminal.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadStaticTerminalFromConfigFile(t *testing.T) {
	root := t.TempDir()
	writeTerminalConfig(t, root, `{
		"enabled": false,
		"npm_package_manager": "npm",
		"extra_path": ["{project_root}/.tools/custom/bin"],
		"execution": {"timeout": 120},
		"commands": {
			"custom.hello": {
				"name": "自定义问候",
				"description": "配置化命令",
				"group": "custom",
				"cwd": "{backend_root}",
				"args": ["echo", "hello"],
				"windows_args": ["cmd", "/c", "echo hello"]
			}
		},
		"command_groups": [
			{"id": "custom", "name": "自定义命令", "icon": "icon", "commands": ["custom.hello"]}
		]
	}`)

	original := config.Get().BasePath
	defer func() { _ = config.LoadFrom(original) }()
	config.LoadFrom(root)

	loaded := loadStaticTerminal()
	if len(loaded.Commands) != 1 {
		t.Fatalf("expected 1 configured command, got %d", len(loaded.Commands))
	}
	spec, ok := loaded.Commands["custom.hello"]
	if !ok {
		t.Fatalf("custom.hello missing from config commands")
	}
	if spec.Key != "custom.hello" || spec.Name != "自定义问候" || spec.Group != "custom" {
		t.Errorf("unexpected command spec: %+v", spec)
	}
	if runtime.GOOS == "windows" && strings.Join(spec.Args, " ") != "cmd /c echo hello" {
		t.Errorf("windows_args not applied: %v", spec.Args)
	}
	if len(loaded.ExtraPaths) != 1 || loaded.ExtraPaths[0] != "{project_root}/.tools/custom/bin" {
		t.Errorf("extra_path = %v", loaded.ExtraPaths)
	}
	if len(loaded.Groups) != 1 || loaded.Groups[0].Commands[0] != "custom.hello" {
		t.Errorf("command_groups = %+v", loaded.Groups)
	}
	if loaded.Defaults.Enabled || loaded.Defaults.NpmPackageManager != "npm" || loaded.Defaults.Timeout != 120 {
		t.Errorf("defaults not loaded from config: %+v", loaded.Defaults)
	}
}

func TestLoadStaticTerminalFallsBackOnMalformedConfig(t *testing.T) {
	root := t.TempDir()
	writeTerminalConfig(t, root, `{not valid json`)

	original := config.Get().BasePath
	defer func() { _ = config.LoadFrom(original) }()
	config.LoadFrom(root)

	loaded := loadStaticTerminal()
	if _, ok := loaded.Commands["check.go"]; !ok {
		t.Fatalf("built-in check.go missing after malformed config")
	}
	if len(loaded.ExtraPaths) == 0 || len(loaded.Groups) != 4 {
		t.Errorf("unexpected fallback: extra=%v groups=%d", loaded.ExtraPaths, len(loaded.Groups))
	}
}

func TestExecuteResolvedWithConfiguredExtraPath(t *testing.T) {
	toolDir := t.TempDir()
	bin := "toolchain_probe"
	if runtime.GOOS == "windows" {
		bin += ".cmd"
	}
	content := "@echo off\necho configured-toolchain-ok\n"
	if runtime.GOOS != "windows" {
		content = "#!/bin/sh\necho configured-toolchain-ok\n"
	}
	if err := os.WriteFile(filepath.Join(toolDir, bin), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}

	args := resolveBinaryInExtraPath([]string{bin}, []string{toolDir})
	if args[0] == bin {
		t.Fatalf("binary %s was not resolved from configured extra_path", bin)
	}

	var output strings.Builder
	result, err := ExecuteResolved(context.Background(), Resolved{
		Key:       "probe",
		Name:      "probe",
		Display:   strings.Join(args, " "),
		Args:      args,
		Dir:       toolDir,
		ExtraPath: toolDir,
		Timeout:   execTimeout,
	}, func(chunk string) error {
		output.WriteString(chunk)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success || !strings.Contains(result.Output, "configured-toolchain-ok") {
		t.Fatalf("command did not use configured extra_path: %+v / %q", result, output.String())
	}
}

func TestDefaultConfigDoesNotShareMaps(t *testing.T) {
	const payload = `{"package_managers":{"npm":{"install":"npm i"}},"registries":{"npm":"https://example.test"}}`
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg := defaultConfig()
			if err := json.Unmarshal([]byte(payload), &cfg); err != nil {
				t.Errorf("unmarshal config: %v", err)
			}
			cfg.PackageManagers["probe"] = map[string]string{"op": "x"}
			cfg.Registries["probe"] = "x"
		}()
	}
	wg.Wait()

	if _, ok := staticTerminal.Defaults.PackageManagers["probe"]; ok {
		t.Fatal("defaultConfig shared package_managers map with staticTerminal.Defaults")
	}
	if _, ok := staticTerminal.Defaults.Registries["probe"]; ok {
		t.Fatal("defaultConfig shared registries map with staticTerminal.Defaults")
	}
}

func TestPublishBuiltDistAndExecuteResolved(t *testing.T) {
	spec := staticTerminal.Commands["build.admin"]
	if spec.PublishDist == nil || spec.PublishDist.From != "{project_root}/template/admin/dist" ||
		spec.PublishDist.To != "{backend_root}/public/admin" {
		t.Fatalf("build.admin publish_dist not configured: %+v", spec)
	}

	root := t.TempDir()
	dist := filepath.Join(root, "template", "admin", "dist")
	public := filepath.Join(root, "backend", "public", "admin")
	if err := os.MkdirAll(filepath.Join(dist, "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "js", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(public, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(public, "stale.js"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	args := []string{"echo", "build ok"}
	if runtime.GOOS == "windows" {
		args = []string{"cmd", "/c", "echo build ok"}
	}
	result, err := ExecuteResolved(context.Background(), Resolved{
		Key:         "build.admin",
		Name:        "构建Admin前端",
		Display:     strings.Join(args, " "),
		Args:        args,
		Dir:         dist,
		PublishFrom: dist,
		PublishTo:   public,
		Timeout:     execTimeout,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Success || !strings.Contains(result.Output, "已同步构建产物到") {
		t.Fatalf("publish did not succeed: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(public, "stale.js")); !os.IsNotExist(err) {
		t.Fatal("stale public asset was not replaced")
	}
	index, err := os.ReadFile(filepath.Join(public, "index.html"))
	if err != nil || string(index) != "v1" {
		t.Fatalf("published index.html mismatch: %q (%v)", index, err)
	}
	if _, err := os.Stat(filepath.Join(public, "js", "app.js")); err != nil {
		t.Fatalf("published nested asset missing: %v", err)
	}

	// Missing dist must fail the command rather than silently leaving old assets.
	result, err = ExecuteResolved(context.Background(), Resolved{
		Key:         "build.admin",
		Args:        args,
		Dir:         dist,
		PublishFrom: filepath.Join(root, "missing-dist"),
		PublishTo:   public,
		Timeout:     execTimeout,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Success || !strings.Contains(result.Output, "构建产物同步失败") {
		t.Fatalf("missing dist should fail publish: %+v", result)
	}
}

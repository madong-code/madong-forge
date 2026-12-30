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

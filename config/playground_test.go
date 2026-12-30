package config_test

import (
	"madong/config"
	"os"
	"path/filepath"
	"testing"
)

func TestPlaygroundDefaultsOff(t *testing.T) {
	t.Setenv("PLAYGROUND_ENABLE", "")
	t.Setenv("MADONG_PLAYGROUND_ENABLE", "")

	cfg := config.LoadFrom(t.TempDir())
	if cfg.Playground.Enabled() {
		t.Fatal("playground must be disabled by default")
	}
	if cfg.Playground.Message != "演示环境,不支持当前操作" {
		t.Fatalf("message = %q", cfg.Playground.Message)
	}
	if len(cfg.Playground.Routes) == 0 {
		t.Fatal("embedded routes must not be empty")
	}
	if len(cfg.Playground.RouteMethods) == 0 {
		t.Fatal("embedded route_methods must not be empty")
	}
	if len(cfg.Playground.BypassUIDs) != 1 || cfg.Playground.BypassUIDs[0] != 1 {
		t.Fatalf("bypass_uids = %v, want [1]", cfg.Playground.BypassUIDs)
	}
}

func TestPlaygroundEnvAndLocalOverride(t *testing.T) {
	base := t.TempDir()
	t.Setenv("PLAYGROUND_ENABLE", "")
	t.Setenv("MADONG_PLAYGROUND_ENABLE", "")

	if err := os.WriteFile(filepath.Join(base, "config.local.json"), []byte(`{
		"playground":{"enable":true,"bypass_uids":[1,99],"message":"演示关闭"}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.LoadFrom(base)
	if !cfg.Playground.Enabled() || cfg.Playground.Message != "演示关闭" {
		t.Fatalf("local playground override = %+v", cfg.Playground)
	}
	if len(cfg.Playground.BypassUIDs) != 2 || cfg.Playground.BypassUIDs[1] != 99 {
		t.Fatalf("bypass_uids = %v, want [1 99]", cfg.Playground.BypassUIDs)
	}

	// PLAYGROUND_ENABLE (PHP env key) turns it on; MADONG_ alias wins when both set.
	t.Setenv("PLAYGROUND_ENABLE", "false")
	cfg = config.LoadFrom(base)
	if cfg.Playground.Enabled() {
		t.Fatal("PLAYGROUND_ENABLE=false must disable playground")
	}

	t.Setenv("PLAYGROUND_ENABLE", "true")
	cfg = config.LoadFrom(base)
	if !cfg.Playground.Enabled() {
		t.Fatal("PLAYGROUND_ENABLE=true must enable playground")
	}

	t.Setenv("PLAYGROUND_ENABLE", "true")
	t.Setenv("MADONG_PLAYGROUND_ENABLE", "false")
	cfg = config.LoadFrom(base)
	if cfg.Playground.Enabled() {
		t.Fatal("MADONG_PLAYGROUND_ENABLE must take precedence over PLAYGROUND_ENABLE")
	}
}

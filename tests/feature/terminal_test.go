package feature_test

import (
	"strings"
	"testing"

	"madong/tests"
)

// TestTerminalCommandGroups verifies the shared admin terminal toolbar shape
// (4 groups with the PHP keys, including the PM-suffixed install/build keys).
func TestTerminalCommandGroups(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	groups := okData(t, auth.Get("/adminapi/terminal/commands").AssertOK()).([]any)
	if len(groups) != 4 {
		t.Fatalf("expected 4 command groups, got %d", len(groups))
	}

	wantIDs := []string{"test", "install", "build", "custom"}
	wantKeys := [][]string{
		{"check.go", "check.node", "check.npm", "check.pnpm"},
		{"install.server", "install.admin"},
		{"build.server", "build.admin"},
		{"custom.test", "custom.list-files", "migrate.status", "cache.clear", "lang.check"},
	}
	for i, raw := range groups {
		group := raw.(map[string]any)
		if group["id"] != wantIDs[i] {
			t.Errorf("group %d id = %v, want %s", i, group["id"], wantIDs[i])
		}
		if group["icon"] == nil || group["icon"] == "" {
			t.Errorf("group %s missing icon", wantIDs[i])
		}
		commands := group["commands"].([]any)
		gotKeys := make([]string, 0, len(commands))
		for _, c := range commands {
			gotKeys = append(gotKeys, c.(map[string]any)["key"].(string))
		}
		if strings.Join(gotKeys, ",") != strings.Join(wantKeys[i], ",") {
			t.Errorf("group %s keys = %v, want %v", wantIDs[i], gotKeys, wantKeys[i])
		}
	}

	cfg := asMap(t, okData(t, auth.Get("/adminapi/terminal/config").AssertOK()))
	if cfg["npm_package_manager"] != "pnpm" {
		t.Errorf("npm_package_manager = %v, want pnpm", cfg["npm_package_manager"])
	}
	if _, found := cfg["composer_registry"]; found {
		t.Errorf("composer_registry should not be exposed by the Go backend")
	}
}

// TestTerminalSSEExecution drives the EventSource endpoint exactly as the
// shared frontend does (query token, uuid, PM suffix) and checks the SSE
// frame names and nested payload shape.
func TestTerminalSSEExecution(t *testing.T) {
	client := tests.New(t)
	token := loginAs(t, client, "admin", "123456")["access_token"].(string)

	stream := client.Get("/adminapi/terminal?command=custom.test.pnpm&uuid=task_1&token=Bearer%20" + token).AssertOK()
	if !strings.Contains(stream.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q; body: %s", stream.Header.Get("Content-Type"), stream.Body)
	}
	for _, want := range []string{
		"event: progress",
		`"stage":"connected"`,
		`"uuid":"task_1"`,
		"Hello, World!",
		"event: completed",
		`"success":true`,
	} {
		if !strings.Contains(stream.Body, want) {
			t.Errorf("SSE stream missing %q:\n%s", want, stream.Body)
		}
	}

	invalid := client.Get("/adminapi/terminal?command=../../etc/passwd&uuid=task_2&token=Bearer%20" + token).AssertOK()
	if !strings.Contains(invalid.Body, "event: error") || !strings.Contains(invalid.Body, "命令不允许执行或不存在") {
		t.Fatalf("expected SSE error for unknown command, got %s", invalid.Body)
	}

	missing := client.Get("/adminapi/terminal?command=check.node&token=Bearer%20" + token).AssertOK()
	if !strings.Contains(missing.Body, "event: error") || !strings.Contains(missing.Body, "参数错误") {
		t.Fatalf("expected SSE error for missing uuid, got %s", missing.Body)
	}
}

// TestTerminalConfigUpdatePUT covers the shared frontend's PUT /terminal/config
// and rejects unknown package managers.
func TestTerminalConfigUpdatePUT(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	auth.PutJSON("/adminapi/terminal/config", map[string]any{"npm_package_manager": "npm"}).AssertOK()
	cfg := asMap(t, okData(t, auth.Get("/adminapi/terminal/config").AssertOK()))
	if cfg["npm_package_manager"] != "npm" {
		t.Fatalf("npm_package_manager = %v, want npm", cfg["npm_package_manager"])
	}

	failEnvelope(t, auth.PutJSON("/adminapi/terminal/config", map[string]any{"npm_package_manager": "sh"}), "不支持的包管理器: sh")
}

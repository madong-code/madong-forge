package feature_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"madong/tests"
)

// TestInstallWizardSSEAndDuplicateGuard covers the shared install frontend's
// EventSource call (GET /adminapi/install?...) and the install.lock guard.
func TestInstallWizardSSEAndDuplicateGuard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	client := tests.New(t)

	uninstalled := client.Get("/adminapi/install/check").AssertOK()
	if !strings.Contains(uninstalled.Body, `"installed":false`) {
		t.Fatalf("expected uninstalled check, got %s", uninstalled.Body)
	}

	// Shared frontend metadata endpoints must remain anonymous.
	for _, path := range []string{
		"/adminapi/install/mode",
		"/adminapi/install/edition",
		"/adminapi/install/framework",
	} {
		res := okData(t, client.Get(path).AssertOK())
		if res == nil {
			t.Errorf("%s returned no data", path)
		}
	}

	const installTime = "2026-12-27 17:11:15"
	storageLock := filepath.Join(dir, "storage", "install.lock")
	if err := os.MkdirAll(filepath.Dir(storageLock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storageLock, []byte(installTime), 0o644); err != nil {
		t.Fatal(err)
	}

	installed := client.Get("/adminapi/install/check").AssertOK()
	if !strings.Contains(installed.Body, `"installed":true`) || !strings.Contains(installed.Body, installTime) {
		t.Fatalf("expected installed check with time, got %s", installed.Body)
	}

	// EventSource drives a GET with query parameters; duplicate attempts must
	// fail immediately with runtime_error and never emit progress frames.
	stream := client.Get("/adminapi/install?db_host=127.0.0.1&db_database=madong_go" +
		"&admin_username=admin&admin_password=123456&admin_email=admin@example.com&install_database=1").AssertOK()
	if !strings.Contains(stream.Body, "event: runtime_error") || !strings.Contains(stream.Body, "系统已安装，请勿重复安装") {
		t.Fatalf("expected duplicate install runtime_error, got %s", stream.Body)
	}
	if strings.Contains(stream.Body, "event: progress") {
		t.Fatalf("duplicate install must not emit progress: %s", stream.Body)
	}

	// The legacy root lock remains honored after upgrading from older releases.
	if err := os.Remove(storageLock); err != nil {
		t.Fatal(err)
	}
	legacyLock := filepath.Join(dir, "install.lock")
	if err := os.WriteFile(legacyLock, []byte(installTime), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := client.Get("/adminapi/install/check").AssertOK()
	if !strings.Contains(legacy.Body, `"installed":true`) || !strings.Contains(legacy.Body, installTime) {
		t.Fatalf("expected legacy lock to stay installed, got %s", legacy.Body)
	}
	if err := os.Remove(legacyLock); err != nil {
		t.Fatal(err)
	}

	// APP_INSTALLED declares installation on a read-only release root;
	// APP_ALLOW_INSTALL explicitly unlocks the wizard for reinstallation.
	t.Setenv("APP_INSTALLED", "true")
	byEnv := client.Get("/adminapi/install/check").AssertOK()
	if !strings.Contains(byEnv.Body, `"installed":true`) || strings.Contains(byEnv.Body, "install_time") {
		t.Fatalf("expected env-only installed state without install_time, got %s", byEnv.Body)
	}
	t.Setenv("APP_ALLOW_INSTALL", "true")
	unlocked := client.Get("/adminapi/install/check").AssertOK()
	if !strings.Contains(unlocked.Body, `"installed":false`) {
		t.Fatalf("expected APP_ALLOW_INSTALL to unlock the wizard, got %s", unlocked.Body)
	}
}

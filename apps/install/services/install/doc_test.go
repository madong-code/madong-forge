package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallLockLivesInStorage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)

	if InstallLockExists() || IsInstalled() {
		t.Fatal("expected uninstalled state on a fresh directory")
	}

	const installTime = "2026-12-28 10:00:00"
	if err := WriteLock(installTime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "install.lock")); !os.IsNotExist(err) {
		t.Fatalf("WriteLock must not create a root lock, got err=%v", err)
	}
	if !InstallLockExists() || !IsInstalled() {
		t.Fatal("expected storage/install.lock to lock the installer")
	}
	if got := ReadLockTime(); got != installTime {
		t.Fatalf("ReadLockTime = %q, want %q", got, installTime)
	}
}

func TestLegacyRootLockStillLocks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)

	const installTime = "2026-12-27 17:11:15"
	if err := os.WriteFile(filepath.Join(dir, "install.lock"), []byte(installTime), 0o644); err != nil {
		t.Fatal(err)
	}
	if !InstallLockExists() || !IsInstalled() {
		t.Fatal("expected legacy root install.lock to lock the installer")
	}
	if got := ReadLockTime(); got != installTime {
		t.Fatalf("ReadLockTime = %q, want %q", got, installTime)
	}
}

func TestInstallEnvFlags(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	t.Setenv("APP_INSTALLED", "true")
	t.Setenv("APP_ALLOW_INSTALL", "")

	if !IsInstalled() {
		t.Fatal("APP_INSTALLED=true must lock the installer without a lock file")
	}
	if got := ReadLockTime(); got != "" {
		t.Fatalf("env-only install must have empty install_time, got %q", got)
	}

	const installTime = "2026-12-28 10:00:00"
	if err := WriteLock(installTime); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ALLOW_INSTALL", "1")
	if IsInstalled() {
		t.Fatal("APP_ALLOW_INSTALL=true must explicitly unlock the installer")
	}
	if got := ReadLockTime(); got != installTime {
		t.Fatalf("ReadLockTime = %q, want %q", got, installTime)
	}
}

func TestInstallLockIgnoresDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	if err := os.MkdirAll(filepath.Join(dir, "storage", "install.lock"), 0o755); err != nil {
		t.Fatal(err)
	}
	if InstallLockExists() || IsInstalled() {
		t.Fatal("a directory named install.lock must not lock the installer")
	}
}

func TestEnvironmentCheckDoesNotCreateFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	t.Setenv("APP_ALLOW_INSTALL", "1")

	nested := filepath.Join(dir, "apps", "admin", "handlers", "web")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(nested); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	env, err := Environment()
	if err != nil {
		t.Fatal(err)
	}
	if env["all_requirements_met"] == true {
		t.Fatal("fresh directory must not report all requirements met")
	}
	for _, name := range []string{".env", "public", "runtime", "storage"} {
		if _, err := os.Stat(filepath.Join(nested, name)); !os.IsNotExist(err) {
			t.Fatalf("nested dir must stay clean: %s (err=%v)", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); !os.IsNotExist(err) {
		t.Fatalf("environment check must not write .env (err=%v)", err)
	}
}

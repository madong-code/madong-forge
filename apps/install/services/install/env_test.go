package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveDatabaseConfigKeepsRedisIndependent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("REDIS_PORT=3306\nREDIS_PASSWORD=root\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	dbCfg := map[string]any{
		"host": "127.0.0.1", "port": "3306", "username": "root",
		"password": "root", "database": "madong_go",
	}
	rawBody := map[string]any{
		"db_host": "127.0.0.1", "db_port": "3306", "db_password": "root",
	}
	if err := SaveDatabaseConfig(dbCfg, rawBody); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, want := range []string{"REDIS_URL=redis://127.0.0.1:6379", "REDIS_PORT=6379", "REDIS_PASSWORD=\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q in .env:\n%s", want, text)
		}
	}
}

func TestDefaultEnvKeepsPlaygroundOff(t *testing.T) {
	if !strings.Contains(defaultEnvContent, "PLAYGROUND_ENABLE=false") {
		t.Fatalf("default .env must keep PLAYGROUND_ENABLE=false:\n%s", defaultEnvContent)
	}
}

func TestSaveDatabaseConfigEmbedsRedisPasswordInURL(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APP_BASE_PATH", dir)
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("REDIS_URL=redis://127.0.0.1:6379\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	dbCfg := map[string]any{
		"host": "127.0.0.1", "port": "3306", "username": "root",
		"password": "root", "database": "madong_go",
	}
	rawBody := map[string]any{
		"redis": map[string]any{"host": "127.0.0.1", "port": "6379", "password": "s3cr3t"},
	}
	if err := SaveDatabaseConfig(dbCfg, rawBody); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, want := range []string{"REDIS_URL=redis://:s3cr3t@127.0.0.1:6379", "REDIS_PASSWORD=s3cr3t\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q in .env:\n%s", want, text)
		}
	}
}

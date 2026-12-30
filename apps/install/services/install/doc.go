// Package install holds the business logic for the installation wizard
// (/install/*): environment checks, config validation, SSE install flow,
// .env generation and admin creation. Data access lives in services/install.
package install

import (
	"encoding/json"
	"fmt"
	"madong/config"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// dbNamePattern mirrors InstallService::validateDatabaseConfig's regex.
var dbNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// emailPattern mirrors PHP FILTER_VALIDATE_EMAIL.
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// basePath resolves the application root containing .env and storage/.
// Priority: APP_BASE_PATH > config install.env.base_path > the backend root
// captured by config.Load() > an upward search from the working directory.
// This prevents a sub-directory working directory from creating .env, public/,
// runtime/ and storage/ inside source packages.
func basePath() string {
	if raw := strings.TrimSpace(os.Getenv("APP_BASE_PATH")); raw != "" {
		return raw
	}
	cfg := config.Get()
	if cfg != nil {
		if raw := strings.TrimSpace(cfg.Install.Env.BasePath); raw != "" {
			return raw
		}
		if cfg.BasePath != "" {
			return cfg.BasePath
		}
	}
	return detectAppRoot()
}

// detectAppRoot walks upwards from the working directory looking for a Go
// backend root (go.mod + config/install.json) or a deployed root (.env +
// storage), then falls back to the executable directory and finally ".".
func detectAppRoot() string {
	start, err := os.Getwd()
	if err == nil {
		for dir := start; ; {
			if isRegularFile(filepath.Join(dir, "go.mod")) && isRegularFile(filepath.Join(dir, "config", "install.json")) {
				return dir
			}
			if isRegularFile(filepath.Join(dir, ".env")) && isDir(filepath.Join(dir, "storage")) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if isDir(filepath.Join(dir, "storage")) || isRegularFile(filepath.Join(dir, ".env")) {
			return dir
		}
	}
	if start != "" {
		return start
	}
	return "."
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// OperationAllowed keeps install/uninstall/update available in deployed
// environments by default. It only returns an error when the configuration
// explicitly disables production operations (install.env.allow_in_production=false).
func OperationAllowed(action string) error {
	cfg := config.Get()
	if cfg != nil && !cfg.Install.Env.AllowsOperation() {
		return fmt.Errorf("%s已被配置禁用：install.env.allow_in_production=false（当前为生产环境）", action)
	}
	return nil
}

// lockFilePath is the primary install marker, stored in the writable runtime
// directory instead of the application root (which may be read-only when the
// binary is deployed).
func lockFilePath() string {
	return filepath.Join(basePath(), "storage", "install.lock")
}

// legacyLockFilePath is the old root-level marker, still honored so upgrading
// an installed system does not unlock the wizard.
func legacyLockFilePath() string { return filepath.Join(basePath(), "install.lock") }
func envFilePath() string        { return filepath.Join(basePath(), ".env") }

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func envFlagEnabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// InstallLockExists reports whether an install lock file is present in
// storage/ (current) or at the application root (legacy).
func InstallLockExists() bool {
	return isRegularFile(lockFilePath()) || isRegularFile(legacyLockFilePath())
}

// IsInstalled reports whether the setup wizard must be locked. APP_INSTALLED=true
// locks a deployment whose release root is read-only; APP_ALLOW_INSTALL=true
// explicitly unlocks the wizard for reinstallation.
func IsInstalled() bool {
	if envFlagEnabled("APP_ALLOW_INSTALL") {
		return false
	}
	return envFlagEnabled("APP_INSTALLED") || InstallLockExists()
}

// ReadLockTime returns the install time recorded in the active lock file, or
// an empty string when installation was declared solely via APP_INSTALLED.
func ReadLockTime() string {
	for _, path := range []string{lockFilePath(), legacyLockFilePath()} {
		content, err := os.ReadFile(path)
		if err == nil {
			if text := strings.TrimSpace(string(content)); text != "" {
				return text
			}
		}
	}
	return ""
}

// WriteLock writes the install.lock marker under storage/, creating the
// directory when needed.
func WriteLock(installTime string) error {
	if err := os.MkdirAll(filepath.Dir(lockFilePath()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(lockFilePath(), []byte(installTime), 0o644)
}

// asMap extracts a nested object from a decoded JSON body.
func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// asString flattens a decoded JSON value to its string form.
func asString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(buf)
	}
}

// asInt converts a decoded JSON value to int64 like the PHP (int) cast.
func asInt(value any) int64 {
	switch v := value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		return int64(n)
	case float64:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case json.Number:
		n, err := v.Float64()
		if err != nil {
			return 0
		}
		return int64(n)
	default:
		return 0
	}
}

// asBool mirrors PHP truthiness.
func asBool(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case float64:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	case json.Number:
		s := v.String()
		return s != "" && s != "0"
	default:
		return true
	}
}

// extractPrefixed mirrors InstallService::extractPrefixedData.
func extractPrefixed(body map[string]any, prefix string) map[string]any {
	out := map[string]any{}
	for key, value := range body {
		if strings.HasPrefix(key, prefix) {
			out[strings.TrimPrefix(key, prefix)] = value
		}
	}
	return out
}

// mergeConfig merges layered config maps (later layers win).
func mergeConfig(layers ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, layer := range layers {
		for key, value := range layer {
			out[key] = value
		}
	}
	return out
}

// DatabaseParams accepts nested {database:{...}}, db_-prefixed fields, and
// flat fields, so both the wizard API and the SSE installer work.
func DatabaseParams(body map[string]any) map[string]any {
	nested := asMap(body["database"])
	prefixed := extractPrefixed(body, "db_")
	flat := map[string]any{}
	for _, key := range []string{"host", "port", "username", "password", "database", "prefix"} {
		if value, ok := body[key]; ok {
			flat[key] = value
		}
	}

	return mergeConfig(flat, nested, prefixed)
}

// AdminParams accepts nested {admin:{...}}, admin_-prefixed fields, and flat
// username/password/email fields.
func AdminParams(body map[string]any) map[string]any {
	nested := asMap(body["admin"])
	prefixed := extractPrefixed(body, "admin_")
	flat := map[string]any{}
	for _, key := range []string{"username", "password", "email"} {
		if value, ok := body[key]; ok {
			flat[key] = value
		}
	}

	return mergeConfig(flat, nested, prefixed)
}

// redisParams accepts prefixed redis_* fields and nested redis object.
func redisParams(body map[string]any) map[string]any {
	nested := asMap(body["redis"])
	prefixed := extractPrefixed(body, "redis_")
	flat := map[string]any{}
	for _, key := range []string{"host", "port", "password"} {
		if value, ok := body[key]; ok {
			flat[key] = value
		}
	}

	return mergeConfig(flat, nested, prefixed)
}

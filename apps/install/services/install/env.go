package install

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// defaultEnvContent is written when neither .env nor a template exists,
// following the Go backend's .env format (DATABASE_URL + JWT_SECRET).
const defaultEnvContent = `APP_NAME=MadongAdmin
APP_ENV=local
APP_DEBUG=false
APP_URL=http://127.0.0.1:8500

LOG_CHANNEL=stderr
LOG_LEVEL=info

DATABASE_URL=mysql://root:root@127.0.0.1:3306/madong

JWT_SECRET=
JWT_ISSUER=webman
JWT_ACCESS_TTL=7200
JWT_REFRESH_TTL=604800
JWT_LOGIN_MODE=multi

REDIS_URL=redis://127.0.0.1:6379
CACHE_STORE=database
QUEUE_CONNECTION=database
FILESYSTEM_DISK=local
SESSION_DRIVER=

# 演示/沙盒环境开关（默认关闭；true 时拦截敏感路由的写操作）
PLAYGROUND_ENABLE=false
`

// ensureJWTSecret replaces a blank, short, or placeholder JWT_SECRET with a
// freshly generated 64-hex random secret while preserving a valid existing one.
func ensureJWTSecret(content string) string {
	existing := ""
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "JWT_SECRET=") {
			existing = strings.TrimSpace(strings.TrimPrefix(line, "JWT_SECRET="))
			break
		}
	}

	if isStrongSecret(existing) {
		return content
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return content
	}
	secret := hex.EncodeToString(buf)

	re := regexp.MustCompile(`(?m)^\s*JWT_SECRET\s*=.*$`)
	if re.MatchString(content) {
		return re.ReplaceAllString(content, "JWT_SECRET="+secret)
	}

	return strings.TrimRight(content, "\r\n") + "\nJWT_SECRET=" + secret + "\n"
}

func isStrongSecret(secret string) bool {
	if len(secret) < 32 || strings.Contains(strings.ToLower(secret), "please-change") {
		return false
	}
	return true
}

// replaceEnvValues updates or appends each KEY=value pair, tolerating both
// "KEY=value" and "KEY = value" spacing.
func replaceEnvValues(content string, values map[string]string) string {
	for key, value := range values {
		pattern := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(key) + `\s*=.*$`)
		line := key + "=" + value
		if pattern.MatchString(content) {
			content = pattern.ReplaceAllString(content, line)
		} else {
			content = strings.TrimRight(content, "\r\n") + "\n" + line + "\n"
		}
	}

	return content
}

// writeEnvFile writes the .env file at the application root.
func writeEnvFile(content string) error {
	return os.WriteFile(envFilePath(), []byte(ensureJWTSecret(content)), 0o600)
}

// SaveDatabaseConfig mirrors InstallService::saveDatabaseConfig with the Go
// backend's .env keys: it updates DB_*/REDIS_* plus DATABASE_URL. rawBody is
// passed separately so DB port/password never leak into Redis settings.
func SaveDatabaseConfig(cfg, rawBody map[string]any) error {
	content := ""
	if raw, err := os.ReadFile(envFilePath()); err == nil && len(raw) > 0 {
		content = string(raw)
	} else {
		content = defaultEnvContent
	}

	host := strings.TrimSpace(asString(cfg["host"]))
	if host == "" {
		host = "127.0.0.1"
	}
	driver := databaseDriver(cfg)
	port := asString(cfg["port"])
	if port == "" {
		port = defaultPort(driver)
	}
	database := asString(cfg["database"])
	username := asString(cfg["username"])
	password := asString(cfg["password"])
	prefix := asString(cfg["prefix"])

	values := map[string]string{
		"DB_CONNECTION": driver,
		"DB_HOST":       host,
		"DB_PORT":       port,
		"DB_DATABASE":   database,
		"DB_USERNAME":   username,
		"DB_PASSWORD":   password,
		"DB_PREFIX":     prefix,
		"DATABASE_URL":  databaseURL(cfg),
	}

	redis := redisParams(rawBody)
	redisHost := firstNonBlank(asString(redis["host"]), "127.0.0.1")
	redisPort := firstNonBlank(asString(redis["port"]), "6379")
	redisPassword := asString(redis["password"])
	if redisPassword == "" || redisPassword == "null" {
		redisPassword = ""
	}
	values["REDIS_HOST"] = redisHost
	values["REDIS_PORT"] = redisPort
	values["REDIS_PASSWORD"] = redisPassword
	values["REDIS_URL"] = redisURL(redisHost, redisPort, redisPassword)

	return writeEnvFile(replaceEnvValues(content, values))
}

// redisURL builds the connection URL the Go framework and the AI plugin read
// from REDIS_URL. The password must be embedded (url.UserPassword) because
// the framework's redis driver and the AI plugin only read REDIS_URL, not
// REDIS_PASSWORD; a protected Redis server otherwise answers NOAUTH.
func redisURL(host, port, password string) string {
	u := &url.URL{
		Scheme: "redis",
		Host:   net.JoinHostPort(host, port),
	}
	if password = strings.TrimSpace(password); password != "" {
		u.User = url.UserPassword("", password)
	}
	return u.String()
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// databaseURL builds the framework connection URL for the selected driver.
func databaseURL(cfg map[string]any) string {
	driver := databaseDriver(cfg)
	database := asString(cfg["database"])
	if driver == DriverSQLite {
		return "sqlite:" + database
	}
	host := firstNonBlank(asString(cfg["host"]), "127.0.0.1")
	port := firstNonBlank(asString(cfg["port"]), defaultPort(driver))
	scheme := driver
	if driver == DriverMySQL && strings.EqualFold(strings.TrimSpace(asString(cfg["driver"])), "mariadb") {
		scheme = "mariadb"
	}

	return (&url.URL{
		Scheme: scheme,
		User:   url.UserPassword(asString(cfg["username"]), asString(cfg["password"])),
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + database,
	}).String()
}

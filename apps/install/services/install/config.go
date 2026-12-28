package install

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	mysql "github.com/go-sql-driver/mysql"
	"net"
	"strconv"
	"strings"
	"time"
)

// ValidateDatabaseConfig mirrors InstallService::validateDatabaseConfig.
func ValidateDatabaseConfig(cfg map[string]any) []string {
	errors := []string{}
	for _, field := range []string{"host", "port", "username", "password", "database"} {
		if asString(cfg[field]) == "" {
			errors = append(errors, "数据库"+field+"不能为空")
		}
	}

	port, err := strconv.ParseFloat(strings.TrimSpace(asString(cfg["port"])), 64)
	if err != nil || port <= 0 || port > 65535 {
		errors = append(errors, "数据库端口必须为1-65535之间的数字")
	}

	if !dbNamePattern.MatchString(strings.TrimSpace(asString(cfg["database"]))) {
		errors = append(errors, "数据库名称格式不正确")
	}

	return errors
}

// ValidateAdminConfig mirrors InstallService::validateAdminConfig.
func ValidateAdminConfig(cfg map[string]any) []string {
	errors := []string{}
	for _, field := range []string{"username", "password", "email"} {
		if asString(cfg[field]) == "" {
			errors = append(errors, "管理员"+field+"不能为空")
		}
	}

	if !emailPattern.MatchString(strings.TrimSpace(asString(cfg["email"]))) {
		errors = append(errors, "邮箱格式不正确")
	}
	if len(asString(cfg["password"])) < 6 {
		errors = append(errors, "密码长度不能少于6位")
	}

	return errors
}

// TestDatabase validates, pings MySQL (and optional Redis), then saves
// database parameters into .env.
func TestDatabase(ctx context.Context, cfg, rawBody map[string]any) (map[string]any, []string, error) {
	if errs := ValidateDatabaseConfig(cfg); len(errs) > 0 {
		return nil, errs, nil
	}

	result, err := testDatabaseConnection(ctx, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("数据库连接测试失败: %w", err)
	}

	if err := SaveDatabaseConfig(cfg, rawBody); err != nil {
		return nil, nil, fmt.Errorf("数据库连接测试失败: %w", err)
	}

	return result, nil, nil
}

// ValidateConfig answers POST /install/validate-config.
func ValidateConfig(body map[string]any) (map[string]any, map[string]any) {
	dbCfg := DatabaseParams(body)
	adminCfg := AdminParams(body)

	if errs := ValidateDatabaseConfig(dbCfg); len(errs) > 0 {
		return nil, map[string]any{"database": errs}
	}
	if errs := ValidateAdminConfig(adminCfg); len(errs) > 0 {
		return nil, map[string]any{"admin": errs}
	}

	return dbCfg, nil
}

// testDatabaseConnection opens a root DSN without a database name, pings
// MySQL, and optionally checks Redis without failing the install on Redis.
func testDatabaseConnection(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	pool, err := openMySQLPool(cfg, "")
	if err != nil {
		return nil, err
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		return nil, err
	}

	message := "数据库连接成功"
	redisConnected := false
	redis := redisParams(cfg)
	if host := strings.TrimSpace(asString(redis["host"])); host != "" {
		port := firstNonBlank(asString(redis["port"]), "6379")
		if err := pingRedis(host, port, asString(redis["password"])); err != nil {
			message += "，Redis 连接失败: " + err.Error()
		} else {
			redisConnected = true
			message += "，Redis 连接成功"
		}
	}

	return map[string]any{
		"connected":       true,
		"redis_connected": redisConnected,
		"message":         message,
	}, nil
}

// openMySQLPool builds a safe mysql.Config DSN (no SQL/DSN injection).
func openMySQLPool(cfg map[string]any, database string) (*sql.DB, error) {
	host := strings.TrimSpace(asString(cfg["host"]))
	port := firstNonBlank(asString(cfg["port"]), "3306")

	mysqlCfg := mysql.Config{
		User:                 asString(cfg["username"]),
		Passwd:               asString(cfg["password"]),
		Net:                  "tcp",
		Addr:                 net.JoinHostPort(host, port),
		DBName:               database,
		AllowNativePasswords: true,
		Timeout:              5 * time.Second,
	}

	return sql.Open("mysql", mysqlCfg.FormatDSN())
}

// pingRedis performs a minimal RESP AUTH/PING probe without adding a driver.
func pingRedis(host, port, password string) error {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	reader := bufio.NewReader(conn)
	if password != "" && password != "null" {
		if _, err := fmt.Fprintf(conn, "AUTH %d\r\n%s\r\n", len(password), password); err != nil {
			return err
		}
		line, err := reader.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "+OK") {
			return fmt.Errorf("Redis 认证失败")
		}
	}

	if _, err := conn.Write([]byte("PING\r\n")); err != nil {
		return err
	}
	line, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "+PONG") {
		return fmt.Errorf("Redis 未响应 PING")
	}

	return nil
}

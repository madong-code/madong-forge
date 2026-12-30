package install

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"madong/core/foundation/sse"
	"madong/database/seeders"
	"strings"
	"time"
)

// Sender is the PHP Sse generator's Go counterpart.
type Sender func(sse.Event) error

// Run answers GET/POST /install: the PHP SSE installer (create database,
// migrate, seed, create admin, write .env, write storage/install.lock). The
// caller must register the route with Timeout(0) so the stream is not cancelled.
func Run(ctx context.Context, body map[string]any, send Sender) error {
	sessionID := "install_" + uuid.NewString()
	progress := func(message string, percent int) error {
		return send(sse.Progress(message, percent, nil, sessionID, nil, nil))
	}
	runtimeError := func(message string) error {
		return send(sse.RuntimeError(message, nil, sessionID, nil, nil))
	}

	// Reject a repeated installation before emitting any progress, so a stale
	// wizard tab cannot restart migrations or seeders on an installed system.
	if IsInstalled() {
		return runtimeError("系统已安装，请勿重复安装")
	}
	if err := OperationAllowed("系统安装"); err != nil {
		return runtimeError(err.Error())
	}

	if err := progress("> 执行安装", 1); err != nil {
		return err
	}

	// 1/6 验证安装状态
	if err := progress("> 1/6 验证安装状态", 5); err != nil {
		return err
	}
	if IsInstalled() {
		return runtimeError("系统已安装，请勿重复安装")
	}

	// 2/6 环境检测
	if err := progress("> 2/6 环境检测...", 12); err != nil {
		return err
	}
	env, err := checkEnvironmentWith(true)
	if err != nil || env["all_requirements_met"] != true {
		return runtimeError("系统环境不满足安装要求")
	}

	// 3/6 数据库配置验证
	if err := progress("> 3/6 数据库配置验证", 17); err != nil {
		return err
	}
	dbCfg := DatabaseParams(body)
	if errs := ValidateDatabaseConfig(dbCfg); len(errs) > 0 {
		return runtimeError("安装参数验证失败: " + strings.Join(errs, ", "))
	}

	// 4/6 参数配置验证
	if err := progress("> 4/6 参数配置验证", 22); err != nil {
		return err
	}
	adminCfg := AdminParams(body)
	if errs := ValidateAdminConfig(adminCfg); len(errs) > 0 {
		return runtimeError("安装参数验证失败: " + strings.Join(errs, ", "))
	}

	// 测试数据库连接
	if err := progress("> 测试数据库连接", 28); err != nil {
		return err
	}
	if _, err := testDatabaseConnection(ctx, dbCfg); err != nil {
		return runtimeError("数据库连接失败: " + err.Error())
	}

	installDatabase := true
	if raw, ok := body["install_database"]; ok {
		installDatabase = asBool(raw)
	}

	// 5/6 执行数据库安装或仅创建系统管理员
	var closeTarget func()
	defer func() {
		if closeTarget != nil {
			closeTarget()
		}
	}()
	if installDatabase {
		if err := progress("> 5/6 执行数据库安装", 30); err != nil {
			return err
		}
		closeTarget, err = installDatabaseTables(ctx, dbCfg, adminCfg, sessionID, send)
		if err != nil {
			return runtimeError("数据库安装失败: " + err.Error())
		}
	} else {
		if err := progress("> 5/6 创建系统管理员", 30); err != nil {
			return err
		}
		var installCtx context.Context
		installCtx, closeTarget, err = openTargetContext(ctx, dbCfg)
		if err != nil {
			return runtimeError("数据库连接失败: " + err.Error())
		}
		if err := createAdmin(installCtx, adminCfg); err != nil {
			return runtimeError("管理员创建失败: " + err.Error())
		}
	}

	// 发布前端静态资源（前端构建产物由 Phase 10 落盘，无需在 Go 端复制）
	if err := progress("> 发布前端静态资源", 80); err != nil {
		return err
	}

	// 6/6 创建 .env 配置文件
	if err := progress("> 6/6 创建.env配置文件", 90); err != nil {
		return err
	}
	if err := SaveDatabaseConfig(dbCfg, body); err != nil {
		return runtimeError("创建.env配置文件失败: " + err.Error())
	}

	// 创建安装锁（必须在 .env 之后）
	if err := progress("> 创建安装锁", 98); err != nil {
		return err
	}
	installTime := time.Now().Format("2006-01-02 15:04:05")
	if err := WriteLock(installTime); err != nil {
		return runtimeError("创建安装锁失败: " + err.Error())
	}

	return send(sse.Completed("安装完成", map[string]any{"install_time": installTime}, sessionID, nil, nil))
}

// openTargetContext opens a framework DB pool bound to the target database,
// so migrations and seeders run on the submitted connection rather than the
// process's startup connection.
func openTargetContext(ctx context.Context, cfg map[string]any) (context.Context, func(), error) {
	return OpenTarget(ctx, DBConfig{
		URL:      databaseURL(cfg),
		BasePath: basePath(),
	})
}

// installDatabaseTables creates the database when missing, runs every Go
// migration and seeder, and creates the administrator account.
func installDatabaseTables(ctx context.Context, dbCfg, adminCfg map[string]any, sessionID string, send Sender) (func(), error) {
	pool, err := openMySQLPool(dbCfg, "")
	if err != nil {
		return nil, err
	}
	defer pool.Close()

	// The database name is constrained by dbNamePattern before reaching here.
	_, err = pool.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS `"+asString(dbCfg["database"])+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	if err != nil {
		return nil, fmt.Errorf("创建数据库失败: %w", err)
	}

	installCtx, closeTarget, err := openTargetContext(ctx, dbCfg)
	if err != nil {
		return nil, err
	}

	if _, err := Migrate(installCtx, func(name string) {
		_ = send(sse.Progress("> 迁移: "+name, 35, nil, sessionID, nil, nil))
	}); err != nil {
		closeTarget()
		return nil, fmt.Errorf("执行迁移失败: %w", err)
	}
	_ = send(sse.Progress("> 数据库结构安装完成", 40, nil, sessionID, nil, nil))

	for _, seeder := range seeders.All {
		if seeder.Name == "admin" {
			continue // the wizard creates the admin with submitted credentials
		}
		if err := seeder.Run(installCtx); err != nil {
			closeTarget()
			return nil, fmt.Errorf("导入 %s 失败: %w", seeder.Name, err)
		}
		_ = send(sse.Progress("📝 导入"+seeder.Name, 45, nil, sessionID, nil, nil))
	}

	if err := createAdmin(installCtx, adminCfg); err != nil {
		closeTarget()
		return nil, fmt.Errorf("创建管理员失败: %w", err)
	}
	_ = send(sse.Progress("✅ 所有种子数据执行完成", 52, nil, sessionID, nil, nil))

	return closeTarget, nil
}

// createAdmin mirrors InstallService's AdminTrait::createAdmin: id=1 super
// administrator with the submitted username/password/email.
func createAdmin(ctx context.Context, cfg map[string]any) error {
	username := firstNonBlank(asString(cfg["username"]), "admin")
	password := firstNonBlank(asString(cfg["password"]), "123456")
	email := firstNonBlank(asString(cfg["email"]), "admin@example.com")

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	exists, err := AdminExists(ctx, 1)
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	if exists {
		return UpdateAdmin(ctx, 1, db.Values{
			"user_name":  username,
			"password":   string(hash),
			"email":      email,
			"updated_at": now,
		})
	}

	return InsertAdmin(ctx, db.Values{
		"id":         int64(1),
		"user_name":  username,
		"real_name":  "超级管理员",
		"nick_name":  "超级管理员",
		"password":   string(hash),
		"email":      email,
		"is_super":   int64(1),
		"enabled":    int64(1),
		"created_at": now,
		"updated_at": now,
	})
}

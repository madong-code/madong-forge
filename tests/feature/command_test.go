package feature_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/schedule"

	svcops "madong/apps/admin/services/ops"
	"madong/apps/commands"
	"madong/core/foundation/snowflake"
	coreplugin "madong/core/plugin"
	"madong/tests"
)

func TestCommandsRegistered(t *testing.T) {
	want := []string{
		"madong:migrate-admin-menu", "madong:migrate-web-menu",
		"madong:permission:collect", "madong-plugin:list",
		"madong-plugin:install", "madong-plugin:uninstall", "madong-plugin:delete",
		"madong-plugin:migrate", "madong-plugin:install-deps",
		"jwt:secret", "madong:lang:check",
		"make:controller", "make:service", "make:model", "make:enum",
		"madong-download:template",
	}
	got := map[string]bool{}
	for _, c := range commands.Commands() {
		if c.Name() == "" || c.Description() == "" {
			t.Fatalf("command missing name/description: %#v", c)
		}
		if got[c.Name()] {
			t.Fatalf("duplicate command name: %s", c.Name())
		}
		got[c.Name()] = true
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("missing command: %s", name)
		}
	}
	if !got["demo:notes-count"] {
		t.Error("baked plugin command demo:notes-count missing from CLI")
	}
	if src := commands.SourceOf("demo:notes-count"); src != "plugin" {
		t.Errorf("plugin command source = %q, want plugin", src)
	}

	allowed := strings.Join(svcops.RegisteredCommands(), ",")
	for _, name := range []string{"verify", "madong:lang:check", "madong-plugin:list", "cache:clear", "demo:notes-count", "madong-download:template"} {
		if !strings.Contains(allowed, name) {
			t.Errorf("crontab whitelist missing %s", name)
		}
	}
}

func TestCommandCenterAppAndPluginRegistration(t *testing.T) {
	// Application module registration through the same Entry API.
	commands.Register(commands.Entry{
		Source: "app:install",
		Target: "feature:app-command",
		Handler: func(_ context.Context, args []string) (string, error) {
			return "app-command:" + strings.Join(args, ","), nil
		},
	})
	if source := commands.SourceOf("feature:app-command"); source != "app:install" {
		t.Fatalf("app command source = %q", source)
	}
	res, err := commands.ExecuteTarget(context.Background(), "command:feature:app-command one two")
	if err != nil || res.Stdout != "app-command:one,two" {
		t.Fatalf("app target execute = %+v, %v", res, err)
	}

	// Plugin command registration via core/plugin.CommandRegistration.
	called := false
	commands.RegisterPlugin(coreplugin.CommandRegistration{
		Name:        "feature:plugin-command",
		Description: "feature test plugin command",
		Run: func(_ context.Context, _ []string) error {
			called = true
			return nil
		},
	})
	if source := commands.SourceOf("feature:plugin-command"); source != "plugin" {
		t.Fatalf("plugin command source = %q", source)
	}
	found := false
	for _, c := range commands.Commands() {
		if c.Name() == "feature:plugin-command" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("plugin command missing from CLI registry")
	}
	if _, err := commands.ExecuteTarget(context.Background(), "feature:plugin-command"); err != nil || !called {
		t.Fatalf("plugin target execute: called=%v err=%v", called, err)
	}
}

func TestCrontabExecuteWhitelistedTarget(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	insertCrontab := func(target string) int64 {
		t.Helper()
		id := snowflake.Next()
		now := time.Now().Unix()
		if err := db.Table("sys_crontab").Insert(ctx, db.Values{
			"id": id, "title": "cmd-test", "rule": "0 5 3 * * *",
			"target": target, "singleton": 1, "enabled": 1,
			"created_at": now, "updated_at": now,
		}); err != nil {
			t.Fatalf("insert crontab: %v", err)
		}
		return id
	}

	goodID := insertCrontab("verify")
	data, err := svcops.CrontabExecute(ctx, goodID)
	if err != nil {
		t.Fatalf("execute whitelisted target: %v", err)
	}
	logText, _ := data["log"].(string)
	if !strings.Contains(logText, "verify ok") || !strings.Contains(logText, "return_code=0") {
		t.Fatalf("unexpected execution log: %s", logText)
	}
	var logRow struct {
		ReturnCode  int64  `db:"return_code"`
		RunningTime string `db:"running_time"`
		Log         string `db:"log"`
	}
	if err := db.Table("sys_crontab_log").WhereEq("crontab_id", goodID).FirstInto(ctx, &logRow); err != nil {
		t.Fatalf("query execution log: %v", err)
	}
	if logRow.ReturnCode != 0 || logRow.RunningTime == "" || !strings.Contains(logRow.Log, "verify ok") {
		t.Fatalf("unexpected sys_crontab_log row: %+v", logRow)
	}

	// Shell strings must never be executed.
	badID := insertCrontab("verify; echo pwned")
	data, err = svcops.CrontabExecute(ctx, badID)
	if err != nil {
		t.Fatalf("execute rejected target should still log: %v", err)
	}
	if data["code"] != 1 {
		t.Fatalf("expected code=1 for unregistered target, got %v", data["code"])
	}
	if err := db.Table("sys_crontab_log").WhereEq("crontab_id", badID).FirstInto(ctx, &logRow); err != nil {
		t.Fatalf("query rejected log: %v", err)
	}
	if logRow.ReturnCode != 1 || !strings.Contains(logRow.Log, "未注册的命令") {
		t.Fatalf("unexpected rejected log: %+v", logRow)
	}
}

func TestMigrateMenuSyncCommand(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	var stdout, stderr bytes.Buffer
	c := console.New(strings.NewReader(""), &stdout, &stderr)
	cmd := &commands.MigrateMenuCommand{Endpoint: "admin", Sync: true}
	if err := cmd.Run(ctx, c); err != nil {
		t.Fatalf("migrate-admin-menu --sync: %v", err)
	}
	count, err := db.Table("sys_menu").Count(ctx)
	if err != nil || count == 0 {
		t.Fatalf("sys_menu should contain seeded rows: count=%d err=%v", count, err)
	}
}

func TestScheduleRegistersSixFieldCrontabs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := snowflake.Next()
	now := time.Now().Unix()
	if err := db.Table("sys_crontab").Insert(ctx, db.Values{
		"id": id, "title": "sched-test", "rule": "0 */5 * * * *",
		"target": "verify", "singleton": 1, "enabled": 1,
		"created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	s := schedule.New(schedule.Config{})
	commands.Schedule(ctx, s)
	found := false
	for _, task := range s.Tasks() {
		if strings.Contains(task.Name, "sched-test") && task.Expression == "*/5 * * * *" {
			found = true
		}
	}
	if !found {
		t.Fatalf("six-field cron was not converted to five-field schedule task: %+v", s.Tasks())
	}
}

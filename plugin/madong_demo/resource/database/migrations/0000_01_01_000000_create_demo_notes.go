// Package migrations defines madong_demo's compile-time database migrations,
// mirroring the framework's database/migrations/*.go style. The parent
// register.go blank-imports this package so its init() registers the migration
// with core/plugin before install/upgrade/rollback runs.
package migrations

import (
	"context"

	"go.laravel.com/schema"
	coreplugin "madong/core/plugin"
)

const (
	pluginKey     = "madong_demo"
	migrationName = "0000_01_01_000000_create_demo_notes"
)

func init() {
	coreplugin.RegisterMigrations(coreplugin.MigrationRegistration{
		PluginKey: pluginKey,
		Name:      migrationName,
		Up:        createDemoNotes,
		Down:      dropDemoNotes,
	})
}

func createDemoNotes(ctx context.Context) error {
	return schema.Create(ctx, "demo_notes", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("title").Length(128).Comment("便签标题")
		table.Text("content").Nullable().Comment("便签内容")
		table.TinyInteger("status").Default(1).Comment("状态: 1正常 0隐藏")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
	})
}

func dropDemoNotes(ctx context.Context) error {
	return schema.DropIfExists(ctx, "demo_notes")
}

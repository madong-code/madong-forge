package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/db"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Plugin database lifecycle lives in resource/database:
//
//	migrations/0000_01_01_000000_create_demo_notes.up.sql
//	migrations/0000_01_01_000000_create_demo_notes.down.sql
//	seeders/demo_notes.json
//
// Migrations are versioned and recorded in the framework's `migrations` table
// under the `plugin:<key>:<name>` namespace, so installs, upgrades and
// uninstalls all follow the same deterministic lifecycle as the host app.
// One-off install.sql / uninstall.sql scripts are intentionally not supported.

const pluginMigrationNamespace = "plugin:"

// RunMigrations applies versioned *.up.sql files through db.Migrator and then
// inserts declarative JSON seeders. It returns the number of applied
// migrations plus inserted seed rows.
func RunMigrations(ctx context.Context, p Paths, key string) (int, error) {
	dir := p.MigrationsDir(key)
	seedDir := p.SeedersDir(key)

	upFiles, err := sortedSQLFiles(dir, ".up.sql")
	if err != nil {
		return 0, err
	}
	seedFiles, err := sortedJSONFiles(seedDir)
	if err != nil {
		return 0, err
	}
	if len(upFiles) == 0 && len(seedFiles) == 0 {
		return 0, nil
	}

	applied := 0
	if len(upFiles) > 0 {
		migrations := make([]db.Migration, 0, len(upFiles))
		for _, file := range upFiles {
			base := strings.TrimSuffix(filepath.Base(file), ".up.sql")
			raw, err := os.ReadFile(file)
			if err != nil {
				return 0, err
			}
			statements := splitSQL(string(raw))
			migrations = append(migrations, db.Migration{
				Name: pluginMigrationNamespace + key + ":" + base,
				Run: func(ctx context.Context) error {
					for _, statement := range statements {
						if _, err := db.Unprepared(ctx, statement); err != nil {
							return fmt.Errorf("迁移 %s 执行失败: %w", base, err)
						}
					}
					return nil
				},
			})
		}

		count, err := runPluginMigrations(ctx, migrations)
		if err != nil {
			return 0, err
		}
		applied = count
	}

	seeded, err := RunSeeders(ctx, p, key)
	if err != nil {
		return applied, err
	}

	return applied + seeded, nil
}

// RunSeeders inserts declarative rows from resource/database/seeders/*.json.
// Each file is named after its target table and holds a JSON array of row
// objects. Rows carrying an `id` are skipped when that id already exists, so
// reinstalls and repeated seeds stay idempotent.
func RunSeeders(ctx context.Context, p Paths, key string) (int, error) {
	files, err := sortedJSONFiles(p.SeedersDir(key))
	if err != nil {
		return 0, err
	}

	inserted := 0
	for _, file := range files {
		table := strings.TrimSuffix(filepath.Base(file), ".json")
		raw, err := os.ReadFile(file)
		if err != nil {
			return inserted, err
		}
		var rows []map[string]any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&rows); err != nil {
			return inserted, fmt.Errorf("种子 %s 格式错误: %w", table, err)
		}
		for _, row := range rows {
			if id, ok := row["id"]; ok && id != nil {
				exists, err := db.Table(table).WhereEq("id", id).Exists(ctx)
				if err != nil {
					return inserted, err
				}
				if exists {
					continue
				}
			}
			if err := db.Table(table).Insert(ctx, db.Values(row)); err != nil {
				return inserted, fmt.Errorf("种子 %s 写入失败: %w", table, err)
			}
			inserted++
		}
	}

	return inserted, nil
}

// RollbackMigrations reverses applied plugin migrations in reverse order when
// the package ships *.down.sql files, then removes their migration records.
func RollbackMigrations(ctx context.Context, p Paths, key string) error {
	prefix := pluginMigrationNamespace + key + ":"
	records, err := db.Select[struct {
		Migration string `db:"migration"`
	}](ctx, "SELECT migration FROM migrations WHERE migration LIKE ? ORDER BY id DESC", prefix+"%")
	if err != nil {
		return err
	}

	dir := p.MigrationsDir(key)
	for _, record := range records {
		if !strings.HasPrefix(record.Migration, prefix) {
			continue
		}
		base := strings.TrimPrefix(record.Migration, prefix)
		down := filepath.Join(dir, base+".down.sql")
		raw, err := os.ReadFile(down)
		if err != nil {
			return fmt.Errorf("缺少回滚脚本 %s: %w", filepath.Base(down), err)
		}
		for _, statement := range splitSQL(string(raw)) {
			if _, err := db.Unprepared(ctx, statement); err != nil {
				return fmt.Errorf("回滚迁移 %s 失败: %w", base, err)
			}
		}
		if _, err := db.Table("migrations").WhereEq("migration", record.Migration).Delete(ctx); err != nil {
			return err
		}
	}

	return nil
}

// runPluginMigrations uses the framework Migrator against a connection pool,
// and mirrors its recording semantics on a transaction-bound DB (used by
// feature tests), where Migrator refuses to acquire its deployment lock.
func runPluginMigrations(ctx context.Context, migrations []db.Migration) (int, error) {
	conn := db.From(ctx)
	if !conn.InTransaction() {
		return (db.Migrator{DB: conn, Migrations: migrations}).Migrate(ctx)
	}

	schema := conn.Schema()
	exists, err := schema.HasTable(ctx, "migrations")
	if err != nil {
		return 0, err
	}
	if !exists {
		if err := schema.Create(ctx, "migrations", func(table *db.Blueprint) {
			table.Increments("id")
			table.String("migration")
			table.Integer("batch")
		}); err != nil {
			return 0, err
		}
	}

	records, err := db.Select[struct {
		Migration string `db:"migration"`
	}](ctx, "SELECT migration FROM migrations")
	if err != nil {
		return 0, err
	}
	ran := make(map[string]bool, len(records))
	for _, record := range records {
		ran[record.Migration] = true
	}

	var batch int
	if err := conn.QueryRowContext(ctx, "SELECT COALESCE(MAX(batch), 0) FROM migrations").Scan(&batch); err != nil {
		return 0, err
	}
	batch++

	sort.Slice(migrations, func(i, j int) bool { return migrations[i].Name < migrations[j].Name })
	count := 0
	for _, migration := range migrations {
		if ran[migration.Name] {
			continue
		}
		if err := migration.Run(ctx); err != nil {
			return count, fmt.Errorf("migration `%s` failed: %w", migration.Name, err)
		}
		if err := db.Table("migrations").Insert(ctx, db.Values{"migration": migration.Name, "batch": batch}); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func sortedSQLFiles(dir, suffix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), suffix) {
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func sortedJSONFiles(dir string) ([]string, error) {
	return sortedSQLFiles(dir, ".json")
}

// splitSQL strips line comments and splits on semicolons so the MySQL driver
// never depends on multiStatements=true in the DSN.
func splitSQL(script string) []string {
	lines := strings.Split(script, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cleaned = append(cleaned, line)
	}

	out := []string{}
	for _, part := range strings.Split(strings.Join(cleaned, "\n"), ";") {
		if statement := strings.TrimSpace(part); statement != "" {
			out = append(out, statement)
		}
	}

	return out
}

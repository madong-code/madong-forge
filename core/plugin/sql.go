package plugin

import (
	"context"
	"fmt"
	"go.laravel.com/db"
	"os"
	"strings"
)

// The SQL steps replace the PHP MigrationTrait/SeedTrait: the package's
// install.sql is one idempotent script (CREATE TABLE IF NOT EXISTS plus
// seed INSERTs) and uninstall.sql is the optional drop-table script executed
// when the manifest's uninstall.drop_tables is true.

// RunInstallSQL executes plugins/{key}/install.sql. A missing script is a
// no-op (a plugin may ship menus only).
func RunInstallSQL(ctx context.Context, p Paths, key string) (int, error) {
	raw, err := os.ReadFile(p.InstallSQLPath(key))
	if err != nil {
		if isNotExist(err) {
			return 0, nil
		}

		return 0, err
	}

	statements := splitSQL(string(raw))
	if len(statements) == 0 {
		return 0, nil
	}

	for _, statement := range statements {
		if _, err := db.Unprepared(ctx, statement); err != nil {
			return 0, fmt.Errorf("install.sql 执行失败: %w", err)
		}
	}

	return len(statements), nil
}

// RunUninstallSQL executes plugins/{key}/uninstall.sql when present.
func RunUninstallSQL(ctx context.Context, p Paths, key string) error {
	raw, err := os.ReadFile(p.UninstallSQLPath(key))
	if err != nil {
		if isNotExist(err) {
			return nil
		}

		return err
	}

	for _, statement := range splitSQL(string(raw)) {
		if _, err := db.Unprepared(ctx, statement); err != nil {
			return fmt.Errorf("uninstall.sql 执行失败: %w", err)
		}
	}

	return nil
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

// Package mcp hosts MCP-specific application services that need database
// access, keeping the MCP tool layer thin and respecting layer boundaries.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"go.laravel.com/db"
)

const maxRows = 100

var (
	reBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reLineComment  = regexp.MustCompile(`(?m)(--|#)[^\r\n]*`)
	reStringLit    = regexp.MustCompile(`'(?:''|[^'])*'|"(?:""|[^"])*"`)
	reSemicolon    = regexp.MustCompile(`;`)
	reDangerous    = regexp.MustCompile(`(?i)\b(insert|update|delete|drop|alter|truncate|create|replace|grant|revoke|lock|unlock|set|load_file|into\s+outfile|into\s+dumpfile)\b`)
	reTable        = regexp.MustCompile(`(?i)\b(?:from|join)\s+([` + "`" + `"\[]?[a-zA-Z0-9_]+[` + "`" + `"\]]?)`)
	reLimit        = regexp.MustCompile(`(?i)\blimit\s+(\d+)(?:\s*,\s*(\d+))?`)
	reIdent        = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
)

// Query executes a tightly constrained read-only SELECT statement. Table names
// must match one of the configured logical prefixes and the result is capped
// at maxRows.
func Query(ctx context.Context, rawSQL string, allowedPrefixes []string) ([]map[string]any, error) {
	sql := strings.TrimSpace(rawSQL)
	if sql == "" {
		return nil, errors.New("sql 不能为空")
	}

	// Strip comments and string literals before syntax checks so they cannot
	// hide extra statements or write keywords.
	cleaned := reBlockComment.ReplaceAllString(sql, " ")
	cleaned = reLineComment.ReplaceAllString(cleaned, " ")
	normalized := strings.ToLower(strings.Join(strings.Fields(cleaned), " "))
	if !strings.HasPrefix(normalized, "select ") {
		return nil, errors.New("仅允许 SELECT 语句")
	}
	stripped := reStringLit.ReplaceAllString(normalized, "''")
	if reSemicolon.MatchString(stripped) {
		return nil, errors.New("禁止多语句执行")
	}
	if reDangerous.MatchString(stripped) {
		return nil, errors.New("SQL 包含禁止的写操作关键字")
	}

	tables := reTable.FindAllStringSubmatch(stripped, -1)
	if len(tables) == 0 {
		return nil, errors.New("未识别到查询表")
	}
	for _, match := range tables {
		table := strings.Trim(match[1], "`\"[]")
		if !reIdent.MatchString(table) || !allowed(table, allowedPrefixes) {
			return nil, fmt.Errorf("表 %q 不在只读白名单内", table)
		}
	}

	if match := reLimit.FindStringSubmatch(stripped); match != nil {
		limit := parseInt(match[1])
		if len(match) > 2 && match[2] != "" {
			limit = parseInt(match[2])
		}
		if limit > maxRows {
			return nil, fmt.Errorf("LIMIT 不得超过 %d", maxRows)
		}
	} else {
		sql = fmt.Sprintf("%s LIMIT %d", strings.TrimSuffix(sql, ";"), maxRows)
	}

	sqlRows, err := db.From(ctx).QueryContext(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("SQL 执行失败: %w", err)
	}
	defer sqlRows.Close()

	columns, err := sqlRows.Columns()
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for sqlRows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := sqlRows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("SQL 扫描失败: %w", err)
		}
		row := make(map[string]any, len(columns))
		for i, col := range columns {
			if raw, ok := values[i].([]byte); ok {
				row[col] = string(raw)
			} else {
				row[col] = values[i]
			}
		}
		rows = append(rows, row)
	}
	if err := sqlRows.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

func allowed(table string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(table, prefix) {
			return true
		}
	}
	return false
}

func parseInt(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return maxRows + 1
		}
		n = n*10 + int(r-'0')
		if n > maxRows {
			return n
		}
	}
	return n
}

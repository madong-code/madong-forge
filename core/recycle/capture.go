// Package recycle mirrors PHP BaseModel::onAfterDelete: before a row is
// deleted (soft or hard), a snapshot of the row and its configured relations
// is stored in sys_recycle_bin so that /system/recycle can restore it.
package recycle

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/web"
	"madong/config"
	"madong/core/foundation/jwt"
)

const TableRecycleBin = "sys_recycle_bin"

var safeTable = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Meta records the request context attached to a recycle snapshot.
type Meta struct {
	IP        string
	OperateBy int64
}

// MetaFromContext builds a Meta from the JWT claims on ctx alone.
func MetaFromContext(ctx context.Context) Meta {
	uid, _ := strconv.ParseInt(jwt.UserID(ctx), 10, 64)
	return Meta{OperateBy: uid}
}

// MetaFromRequest builds a Meta including the real client IP, mirroring PHP
// request()->getRealIp().
func MetaFromRequest(r *web.Request) Meta {
	meta := MetaFromContext(r.Context())
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		meta.IP = strings.TrimSpace(strings.Split(ip, ",")[0])
	} else if ip := r.Header.Get("X-Real-IP"); ip != "" {
		meta.IP = strings.TrimSpace(ip)
	} else {
		meta.IP = r.IP()
	}
	return meta
}

// TableConfig returns the merged recycle_bin config for a table and whether
// capturing is enabled. sys_recycle_bin is always excluded to avoid recursion.
func TableConfig(table string) (config.RecycleBinTableConfig, bool) {
	cfg := config.Get().RecycleBin
	if table == TableRecycleBin || !safeTable.MatchString(table) || !cfg.EnabledFor(table) {
		return config.RecycleBinTableConfig{}, false
	}
	return cfg.Tables[table], true
}

// Capture stores a snapshot of each existing row in table for ids. It must be
// called before the rows are deleted; callers normally use Delete instead.
func Capture(ctx context.Context, table string, ids []int64, meta Meta) error {
	tableCfg, enabled := TableConfig(table)
	if !enabled || len(ids) == 0 {
		return nil
	}

	columns, err := TableColumns(ctx, table)
	if err != nil {
		return err
	}
	exclude := excludedFields(tableCfg)
	rows, err := fetchRowsByIDs(ctx, table, ids)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	now := time.Now().Unix()
	for _, row := range rows {
		data := filterRow(row, columns, exclude)
		idVal, ok := data["id"]
		if !ok {
			continue
		}
		originalID, err := toInt64(idVal)
		if err != nil {
			return fmt.Errorf("recycle: invalid primary key %v on %s: %w", idVal, table, err)
		}
		data["original_id"] = originalID

		relations, err := captureRelations(ctx, tableCfg, row)
		if err != nil {
			return err
		}
		dataJSON, err := json.Marshal(data)
		if err != nil {
			return err
		}
		relationJSON, err := json.Marshal(relations)
		if err != nil {
			return err
		}
		if err := db.Table(TableRecycleBin).Insert(ctx, db.Values{
			"original_id":   originalID,
			"data":          string(dataJSON),
			"relation_data": string(relationJSON),
			"table_name":    table,
			"table_prefix":  "",
			"enabled":       0,
			"ip":            meta.IP,
			"operate_by":    meta.OperateBy,
			"created_at":    now,
			"updated_at":    now,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Delete captures snapshots and deletes the rows in one transaction, so a
// failed capture rolls back the deletion (mirroring PHP Crud::destroy +
// BaseModel::onAfterDelete). soft=true sets deleted_at, soft=false removes rows.
func Delete(ctx context.Context, table string, ids []int64, soft bool, meta Meta) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	deleted := make([]string, 0, len(ids))
	run := func(ctx context.Context) error {
		existing := make([]int64, 0, len(ids))
		for _, id := range ids {
			q := db.Table(table).WhereEq("id", id)
			if soft {
				q = q.WhereNull("deleted_at")
			}
			exists, err := q.Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				existing = append(existing, id)
			}
		}
		if len(existing) == 0 {
			return nil
		}
		if err := Capture(ctx, table, existing, meta); err != nil {
			return err
		}
		for _, id := range existing {
			if soft {
				if _, err := db.Table(table).WhereEq("id", id).
					Update(ctx, db.Values{"deleted_at": time.Now().Unix()}); err != nil {
					return err
				}
			} else {
				if _, err := db.Table(table).WhereEq("id", id).Delete(ctx); err != nil {
					return err
				}
			}
			deleted = append(deleted, strconv.FormatInt(id, 10))
		}
		return nil
	}
	if db.InTransaction(ctx) {
		return deleted, run(ctx)
	}
	return deleted, db.Transaction(ctx, run)
}

func captureRelations(ctx context.Context, tableCfg config.RecycleBinTableConfig, row map[string]any) (map[string][]map[string]any, error) {
	result := map[string][]map[string]any{}
	if len(tableCfg.Relations) == 0 {
		return result, nil
	}
	for _, rel := range tableCfg.Relations {
		if !safeTable.MatchString(rel.RelatedTable) || !safeTable.MatchString(rel.ForeignKey) || !safeTable.MatchString(rel.LocalKey) {
			continue
		}
		localVal, ok := row[rel.LocalKey]
		if !ok || localVal == nil {
			continue
		}
		relatedCols, err := TableColumns(ctx, rel.RelatedTable)
		if err != nil {
			return nil, err
		}
		items, err := fetchRowsByColumn(ctx, rel.RelatedTable, rel.ForeignKey, localVal)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			continue
		}
		filtered := make([]map[string]any, 0, len(items))
		for _, item := range items {
			filtered = append(filtered, filterRow(item, relatedCols, nil))
		}
		result[rel.Name] = filtered
	}
	return result, nil
}

func excludedFields(tableCfg config.RecycleBinTableConfig) map[string]bool {
	cfg := config.Get().RecycleBin
	exclude := make(map[string]bool, len(cfg.ExcludeFields)+len(tableCfg.ExcludeFields))
	for _, field := range cfg.ExcludeFields {
		exclude[field] = true
	}
	for _, field := range tableCfg.ExcludeFields {
		exclude[field] = true
	}
	return exclude
}

// TableColumns returns the live column names of table on ctx's connection.
func TableColumns(ctx context.Context, table string) (map[string]bool, error) {
	cols, err := db.From(ctx).Schema().Columns(ctx, table)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(cols))
	for _, c := range cols {
		out[c.Name] = true
	}
	return out, nil
}

func filterRow(row map[string]any, columns, exclude map[string]bool) map[string]any {
	out := make(map[string]any, len(row))
	for key, val := range row {
		if columns != nil && !columns[key] {
			continue
		}
		if exclude[key] {
			continue
		}
		out[key] = val
	}
	return out
}

// fetchRowsByIDs reads full rows for ids using the connection on ctx (including
// transactions), since Query.Get only scans into structs or scalar values.
func fetchRowsByIDs(ctx context.Context, table string, ids []int64) ([]map[string]any, error) {
	if len(ids) == 0 || !safeTable.MatchString(table) {
		return nil, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	query := "SELECT * FROM " + table + " WHERE id IN (" + strings.Join(placeholders, ",") + ")"
	return scanRows(ctx, query, args...)
}

func fetchRowsByColumn(ctx context.Context, table, column string, value any) ([]map[string]any, error) {
	if !safeTable.MatchString(table) || !safeTable.MatchString(column) {
		return nil, nil
	}
	return scanRows(ctx, "SELECT * FROM "+table+" WHERE "+column+" = ?", value)
}

func scanRows(ctx context.Context, query string, args ...any) ([]map[string]any, error) {
	rows, err := db.From(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, name := range cols {
			switch v := values[i].(type) {
			case []byte:
				row[name] = string(v)
			default:
				row[name] = v
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	case float64:
		return int64(n), nil
	case json.Number:
		return n.Int64()
	case string:
		return strconv.ParseInt(n, 10, 64)
	default:
		return strconv.ParseInt(fmt.Sprint(v), 10, 64)
	}
}

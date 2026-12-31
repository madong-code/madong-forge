// Package recycle holds the business logic for /system/recycle/*: hard
// deletes and snapshot restoration into original tables. Data access lives
// in services/recycle.
package recycle

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/db"
	"madong/config"
	"madong/core/crud"
	corerecycle "madong/core/recycle"
	"regexp"
	"strings"
)

// Options is the shared CRUD contract for /system/recycle.
var Options = crud.Options[Row]{
	Table:   TableRecycleBin,
	Columns: Columns,
	ID:      func(r *Row) int64 { return r.ID },
}

var safeTable = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Destroy hard-deletes each existing recycle-bin row and returns its id list.
func Destroy(ctx context.Context, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		exists, err := Exists(ctx, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if err := DeleteByID(ctx, id); err != nil {
			return nil, err
		}
		deleted = append(deleted, fmt.Sprintf("%d", id))
	}

	return deleted, nil
}

// RestoreOne replays the stored snapshot into its original table and removes
// the recycle entry, mirroring RecycleBinService::restoreRecycleBin.
func RestoreOne(ctx context.Context, id int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		return restoreOne(ctx, id)
	})
}

// BatchRestore replays every snapshot in one transaction, mirroring
// RecycleBinService::restoreRecycleBins.
func BatchRestore(ctx context.Context, ids []int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if err := restoreOne(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func restoreOne(ctx context.Context, id int64) error {
	record, err := FindByID(ctx, id)
	if err != nil {
		return err
	}
	if record == nil {
		return fmt.Errorf("回收站记录不存在")
	}

	if !safeTable.MatchString(record.TableName) {
		return fmt.Errorf("非法的还原表名: %s", record.TableName)
	}

	if record.Data == nil {
		return fmt.Errorf("回收站数据格式错误")
	}

	data, err := decodeObject(*record.Data)
	if err != nil || len(data) == 0 {
		return fmt.Errorf("回收站数据格式错误")
	}

	if err := restoreOriginalData(ctx, record, data); err != nil {
		return err
	}

	return DeleteByID(ctx, id)
}

func restoreOriginalData(ctx context.Context, record *Row, data map[string]any) error {
	columns, err := corerecycle.TableColumns(ctx, record.TableName)
	if err != nil {
		return err
	}
	values := make(db.Values, len(data))
	for key, value := range data {
		if columns[key] {
			values[key] = normalizeJSONValue(value)
		}
	}
	if len(values) == 0 {
		return fmt.Errorf("回收站数据为空")
	}

	// Soft-deleted rows stay in the original table with a deleted_at stamp;
	// re-inserting them would collide on the primary key, so revive in place.
	exists := false
	if pk := snapshotID(data, record.OriginalID); pk != 0 {
		exists, err = db.Table(record.TableName).WhereEq("id", pk).Exists(ctx)
		if err != nil {
			return err
		}
	}
	if exists {
		updateValues := make(db.Values, len(values))
		for key, value := range values {
			if key != "id" {
				updateValues[key] = value
			}
		}
		if columns["deleted_at"] {
			updateValues["deleted_at"] = nil
		}
		if _, err := db.Table(record.TableName).WhereEq("id", snapshotID(data, record.OriginalID)).
			Update(ctx, updateValues); err != nil {
			return err
		}
	} else if err := InsertInto(ctx, record.TableName, values); err != nil {
		return err
	}

	return restoreRelatedData(ctx, record)
}

func snapshotID(data map[string]any, fallback *int64) int64 {
	for _, key := range []string{"id", "original_id"} {
		if raw, ok := data[key]; ok {
			switch v := raw.(type) {
			case json.Number:
				if n, err := v.Int64(); err == nil {
					return n
				}
			case float64:
				return int64(v)
			case int64:
				return v
			case string:
				var n int64
				if _, err := fmt.Sscan(v, &n); err == nil {
					return n
				}
			}
		}
	}
	if fallback != nil {
		return *fallback
	}
	return 0
}

// restoreRelatedData replays relation_data using the configured related_table
// mapping (PHP RecycleBinService::restoreRelatedData), filtering unknown
// columns and surfacing insertion errors.
func restoreRelatedData(ctx context.Context, record *Row) error {
	if record.RelationData == nil {
		return nil
	}
	raw := strings.TrimSpace(*record.RelationData)
	if raw == "" || raw == "null" {
		return nil
	}
	var relations map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &relations); err != nil {
		return nil
	}

	tableCfg := config.Get().RecycleBin.Tables[record.TableName]
	for _, rel := range tableCfg.Relations {
		rawItems, ok := relations[rel.Name]
		if !ok {
			continue
		}
		var items []map[string]any
		dec := json.NewDecoder(bytes.NewReader(rawItems))
		dec.UseNumber()
		if err := dec.Decode(&items); err != nil {
			return fmt.Errorf("关联数据 %s 格式错误: %w", rel.Name, err)
		}
		if len(items) == 0 {
			continue
		}
		if !safeTable.MatchString(rel.RelatedTable) {
			return fmt.Errorf("非法的关联表名: %s", rel.RelatedTable)
		}
		columns, err := corerecycle.TableColumns(ctx, rel.RelatedTable)
		if err != nil {
			return err
		}
		for _, item := range items {
			rowValues := make(db.Values, len(item))
			for key, value := range item {
				if columns[key] {
					rowValues[key] = normalizeJSONValue(value)
				}
			}
			if len(rowValues) == 0 {
				continue
			}
			if pk := snapshotID(item, nil); pk != 0 && columns["id"] {
				exists, err := db.Table(rel.RelatedTable).WhereEq("id", pk).Exists(ctx)
				if err != nil {
					return err
				}
				if exists {
					continue
				}
			}
			if err := InsertInto(ctx, rel.RelatedTable, rowValues); err != nil {
				return err
			}
		}
	}
	return nil
}

// normalizeJSONValue preserves 64-bit integer precision (snowflake IDs) when
// replaying JSON snapshots into database columns.
func normalizeJSONValue(value any) any {
	num, ok := value.(json.Number)
	if !ok {
		return value
	}
	if n, err := num.Int64(); err == nil {
		return n
	}
	if f, err := num.Float64(); err == nil {
		return f
	}
	return num.String()
}

func decodeObject(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "null" {
		return nil, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	err := dec.Decode(&out)

	return out, err
}

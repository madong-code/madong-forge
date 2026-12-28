// Package recycle holds the business logic for /system/recycle/*: hard
// deletes and snapshot restoration into original tables. Data access lives
// in services/recycle.
package recycle

import (
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/db"
	"madong/core/crud"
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
// the recycle entry.
func RestoreOne(ctx context.Context, id int64) error {
	record, err := FindByID(ctx, id)
	if err != nil || record == nil {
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

	values := make(db.Values, len(data))
	for key, value := range data {
		if safeTable.MatchString(key) {
			values[key] = value
		}
	}
	if len(values) == 0 {
		return fmt.Errorf("回收站数据为空")
	}

	if err := InsertInto(ctx, record.TableName, values); err != nil {
		return err
	}

	if record.RelationData != nil && strings.TrimSpace(*record.RelationData) != "" && strings.TrimSpace(*record.RelationData) != "null" {
		var relations map[string]json.RawMessage
		if json.Unmarshal([]byte(*record.RelationData), &relations) == nil {
			for name, raw := range relations {
				if !safeTable.MatchString(name) {
					continue
				}
				var items []map[string]any
				if json.Unmarshal(raw, &items) != nil {
					continue
				}
				for _, item := range items {
					rowValues := db.Values{}
					for key, value := range item {
						if safeTable.MatchString(key) {
							rowValues[key] = value
						}
					}
					if len(rowValues) > 0 {
						_ = InsertInto(ctx, name, rowValues)
					}
				}
			}
		}
	}

	return DeleteByID(ctx, id)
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

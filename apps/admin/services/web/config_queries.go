package web

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/db"

	"madong/apps/shared/models"
	"madong/core/foundation/snowflake"
)

// FetchConfigMap reads one enabled sys_config row by code (+group) with its
// JSON content decoded, mirroring ConfigService::config.
func FetchConfigMap(ctx context.Context, code, groupCode string) (map[string]any, bool) {
	row, err := FindConfig(ctx, code, groupCode)
	if err != nil || row.Content == nil || strings.TrimSpace(*row.Content) == "" {
		return map[string]any{}, false
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(*row.Content), &decoded); err != nil || decoded == nil {
		return map[string]any{}, false
	}

	return decoded, true
}

// SaveConfigMap upserts one sys_config row by code (+group), mirroring
// ConfigService::update (whole content rewrite).
func SaveConfigMap(ctx context.Context, uid int64, hasUID bool, code, groupCode, name string, content map[string]any) error {
	buf, err := json.Marshal(content)
	if err != nil {
		return err
	}

	q := db.Table(TableConfig).WhereNull("deleted_at").WhereEq("code", code)
	if groupCode != "" {
		q = q.WhereEq("group_code", groupCode)
	}

	row, err := q.OrderBy("id").First[models.Config](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if !errors.As(err, &missing) {
			return err
		}
	}

	now := time.Now().Unix()
	if row.ID != 0 {
		data := db.Values{"content": string(buf), "updated_at": now}
		if hasUID {
			data["updated_by"] = uid
		}
		return UpdateConfig(ctx, row.ID, data)
	}

	data := db.Values{
		"id":         snowflake.Next(),
		"group_code": groupCode,
		"code":       code,
		"name":       name,
		"content":    string(buf),
		"is_sys":     int64(1),
		"enabled":    int64(1),
		"created_at": now,
		"updated_at": now,
	}
	if hasUID {
		data["created_by"] = uid
		data["updated_by"] = uid
	}

	return InsertConfig(ctx, data)
}

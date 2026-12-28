package seeders

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"time"
)

// seedConfig 对应 config/config.json 的一条配置。
type seedConfig struct {
	GroupCode *string         `json:"group_code"`
	Code      *string         `json:"code"`
	Name      *string         `json:"name"`
	Content   json.RawMessage `json:"content"`
	IsSys     *int64          `json:"is_sys"`
	Enabled   *int64          `json:"enabled"`
	CreatedAt *int64          `json:"created_at"`
	UpdatedAt *int64          `json:"updated_at"`
	DeletedAt *int64          `json:"deleted_at"`
	Remark    *string         `json:"remark"`
}

// seedConfigs 对齐原版 ConfigSeeder:resource/data/config/config.php → sys_config,
// content 数组 json_encode、source 固定 system、created_at/updated_at 缺省取当前时间。
func seedConfigs(ctx context.Context) error {
	if _, err := db.Table("sys_config").Delete(ctx); err != nil {
		return err
	}

	var configs []seedConfig
	if err := decodeSeed("config/config.json", &configs); err != nil {
		return err
	}

	now := time.Now().Unix()
	rows := make([]db.Values, 0, len(configs))
	for _, config := range configs {
		row := db.Values{
			"id":         snowflake.Next(),
			"group_code": str(config.GroupCode, "default"),
			"code":       str(config.Code, ""),
			"name":       str(config.Name, ""),
			"content":    compactJSON(config.Content),
			"is_sys":     num(config.IsSys, 0),
			"enabled":    num(config.Enabled, 1),
			"source":     "system",
			"remark":     str(config.Remark, ""),
		}
		if config.CreatedAt != nil {
			row["created_at"] = *config.CreatedAt
		} else {
			row["created_at"] = now
		}
		if config.UpdatedAt != nil {
			row["updated_at"] = *config.UpdatedAt
		} else {
			row["updated_at"] = now
		}
		if config.DeletedAt != nil {
			row["deleted_at"] = *config.DeletedAt
		}
		rows = append(rows, row)
	}

	return db.Table("sys_config").Insert(ctx, rows...)
}

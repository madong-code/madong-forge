package system

import (
	"context"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"time"
)

// InsertSnowflake mirrors the PHP BaseModel creating hook: mint a snowflake
// id, fill created_at/updated_at and stamp created_by when an admin is known.
func InsertSnowflake(ctx context.Context, table string, data db.Values, createdBy int64) (int64, error) {
	id := snowflake.Next()
	data["id"] = id
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = time.Now().Unix()
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	if createdBy > 0 && crud.IsBlank(data["created_by"]) {
		data["created_by"] = createdBy
	}
	if err := db.Table(table).Insert(ctx, data); err != nil {
		return 0, err
	}
	return id, nil
}

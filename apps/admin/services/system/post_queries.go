package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
)

const TablePost = "sys_post"

// PostColumns is the sys_post fillable whitelist.
var PostColumns = []string{
	"id", "dept_id", "code", "name", "sort", "enabled",
	"created_by", "updated_by", "created_at", "updated_at", "deleted_at", "remark",
}

// FindPost returns one live post by id.
func FindPost(ctx context.Context, id int64) (models.Post, error) {
	return db.Table(TablePost).WhereNull("deleted_at").Find[models.Post](ctx, id)
}

// InsertPost inserts one post row.
func InsertPost(ctx context.Context, values db.Values) error {
	return db.Table(TablePost).Insert(ctx, values)
}

// Package plugin holds data access for the sys_plugin registry.
package plugin

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
)

const TablePlugin = "sys_plugin"

// FindByKey returns the sys_plugin row with key, or found=false when missing.
func FindByKey(ctx context.Context, key string) (*models.Plugin, bool, error) {
	row, err := db.Table(TablePlugin).WhereEq("key", key).First[models.Plugin](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// FindByID returns the sys_plugin row with id, or found=false when missing.
func FindByID(ctx context.Context, id int64) (*models.Plugin, bool, error) {
	row, err := db.Table(TablePlugin).WhereEq("id", id).First[models.Plugin](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// ListPage returns the paged sys_plugin rows ordered by created_at desc with
// the total matching row count.
func ListPage(ctx context.Context, keyword string, page, limit int) ([]models.Plugin, int, error) {
	query := db.Table(TablePlugin)
	if keyword != "" {
		needle := "%" + keyword + "%"
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("title LIKE ?", needle).OrWhereRaw("`key` LIKE ?", needle)
		})
	}

	total, err := query.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	rows, err := query.OrderByDesc("created_at").ForPage(page, limit).Get[models.Plugin](ctx)
	if err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert adds one sys_plugin row.
func Insert(ctx context.Context, values db.Values) error {
	return db.Table(TablePlugin).Insert(ctx, values)
}

// UpdateByID applies values to one sys_plugin row by id.
func UpdateByID(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TablePlugin).WhereEq("id", id).Update(ctx, values)
	return err
}

// Package terminal holds data access for the terminal sys_config row.
package terminal

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
)

const TableConfig = "sys_config"

// FindConfig returns the non-trashed config row matching group_code+code,
// or found=false when missing.
func FindConfig(ctx context.Context, groupCode, code string) (*models.Config, bool, error) {
	row, err := db.Table(TableConfig).
		WhereNull("deleted_at").
		WhereEq("group_code", groupCode).
		WhereEq("code", code).
		First[models.Config](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// Insert adds one config row.
func Insert(ctx context.Context, values db.Values) error {
	return db.Table(TableConfig).Insert(ctx, values)
}

// UpdateByID applies values to one config row by id.
func UpdateByID(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableConfig).WhereEq("id", id).Update(ctx, values)
	return err
}

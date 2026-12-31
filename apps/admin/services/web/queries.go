package web

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"madong/core/recycle"
)

// Table names used by the web domain.
const (
	TableConfig = "sys_config"
	TableLink   = "web_link"
	TableMenu   = "web_menu"
)

// ErrNotFound is returned when a single-row lookup finds no record.
var ErrNotFound = errors.New("record not found")

func translate(err error) error {
	var missing *db.NotFoundError
	if errors.As(err, &missing) {
		return ErrNotFound
	}

	return err
}

// FindConfig returns one enabled, non-trashed sys_config row by code (+group)
// in id order.
func FindConfig(ctx context.Context, code, groupCode string) (*models.Config, error) {
	q := db.Table(TableConfig).WhereNull("deleted_at").WhereEq("code", code)
	if groupCode != "" {
		q = q.WhereEq("group_code", groupCode)
	}

	row, err := q.OrderBy("id").First[models.Config](ctx)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// InsertConfig inserts one sys_config row.
func InsertConfig(ctx context.Context, values db.Values) error {
	return db.Table(TableConfig).Insert(ctx, values)
}

// UpdateConfig updates one sys_config row by primary key.
func UpdateConfig(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableConfig).WhereEq("id", id).Update(ctx, values)
	return err
}

// Insert inserts one row into table.
func Insert(ctx context.Context, table string, values db.Values) error {
	return db.Table(table).Insert(ctx, values)
}

// DeleteByID captures a recycle snapshot and hard-deletes one row by id.
func DeleteByID(ctx context.Context, table string, id int64) error {
	_, err := recycle.Delete(ctx, table, []int64{id}, false, recycle.MetaFromContext(ctx))
	return err
}

// IsUniqueName reports whether name is unused on the table, ignoring id.
func IsUniqueName(ctx context.Context, table, name string, ignoreID int64) (bool, error) {
	q := db.Table(table).WhereEq("name", name)
	if ignoreID != 0 {
		q = q.WhereNe("id", ignoreID)
	}

	exists, err := q.Exists(ctx)
	if err != nil {
		return false, err
	}

	return !exists, nil
}

// FindMenuChildren returns the web_menu rows whose pid is parent.
func FindMenuChildren(ctx context.Context, parent int64) ([]MenuRow, error) {
	return db.Table(TableMenu).WhereEq("pid", parent).Get[MenuRow](ctx)
}

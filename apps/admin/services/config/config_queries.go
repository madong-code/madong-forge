// Package config holds data access for the sys_config key-value table.
package config

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"time"
)

const TableConfig = "sys_config"

// FindFirstByCode returns the first non-trashed row by code (+group_code)
// in id order. A missing row is reported as found=false, err=nil.
func FindFirstByCode(ctx context.Context, code, groupCode string, hasGroup bool) (*models.Config, bool, error) {
	q := db.Table(TableConfig).WhereNull("deleted_at").WhereEq("code", code)
	if hasGroup {
		q = q.WhereEq("group_code", groupCode)
	}

	row, err := q.OrderBy("id").First[models.Config](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// FindLiveByID returns the non-trashed row with id, or found=false.
func FindLiveByID(ctx context.Context, id int64) (*models.Config, bool, error) {
	row, err := db.Table(TableConfig).WhereNull("deleted_at").Find[models.Config](ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// FindByGroup returns the non-trashed rows in a group, optionally enabled only.
func FindByGroup(ctx context.Context, groupCode string, enabledOnly bool) ([]models.Config, error) {
	q := db.Table(TableConfig).WhereNull("deleted_at").WhereEq("group_code", groupCode)
	if enabledOnly {
		q = q.WhereEq("enabled", 1)
	}

	return q.Get[models.Config](ctx)
}

// FindAll returns non-trashed rows, optionally enabled only and group-filtered.
func FindAll(ctx context.Context, enabledOnly bool, groupFilter []string) ([]models.Config, error) {
	q := db.Table(TableConfig).WhereNull("deleted_at")
	if enabledOnly {
		q = q.WhereEq("enabled", 1)
	}
	if len(groupFilter) > 0 {
		q = q.WhereIn("group_code", groupFilter)
	}

	return q.Get[models.Config](ctx)
}

// ListItems returns the paged non-system rows ordered by code with the total.
func ListItems(ctx context.Context, keyword string, page, pageSize int) ([]models.Config, int64, error) {
	q := db.Table(TableConfig).WhereNull("deleted_at").WhereNe("is_sys", 1)
	if keyword != "" {
		q = q.WhereEq("code", keyword)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	rows, err := q.OrderBy("code").ForPage(page, pageSize).Get[models.Config](ctx)
	if err != nil {
		return nil, 0, err
	}

	return rows, int64(total), nil
}

// ExistsByCodeGroup reports whether a non-trashed row matches code+group_code.
func ExistsByCodeGroup(ctx context.Context, code, groupCode string) (bool, error) {
	return db.Table(TableConfig).WhereNull("deleted_at").
		WhereEq("code", code).WhereEq("group_code", groupCode).
		Exists(ctx)
}

// Insert adds one config row.
func Insert(ctx context.Context, values db.Values) error {
	return db.Table(TableConfig).Insert(ctx, values)
}

// UpdateByID applies values to one row by id.
func UpdateByID(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableConfig).WhereEq("id", id).Update(ctx, values)
	return err
}

// SoftDeleteByID stamps deleted_at on one row by id.
func SoftDeleteByID(ctx context.Context, id int64) error {
	_, err := db.Table(TableConfig).WhereEq("id", id).
		Update(ctx, db.Values{"deleted_at": time.Now().Unix()})
	return err
}

// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"time"
)

const (
	TableDict     = "sys_dict"
	TableDictItem = "sys_dict_item"
)

// DictColumns is the sys_dict fillable whitelist.
var DictColumns = []string{
	"id", "group_code", "name", "code", "sort", "data_type", "description",
	"enabled", "created_by", "updated_by", "created_at", "updated_at", "deleted_at",
}

// FindDictByCode returns the enabled, non-trashed dictionary with code.
func FindDictByCode(ctx context.Context, code string) (*models.Dict, error) {
	row, err := db.Table(TableDict).
		WhereNull("deleted_at").
		WhereEq("code", code).
		WhereEq("enabled", 1).
		First[models.Dict](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindLiveDictItems returns a dictionary's non-trashed items in display order.
func FindLiveDictItems(ctx context.Context, dictID int64) ([]models.DictItem, error) {
	return db.Table(TableDictItem).
		WhereNull("deleted_at").
		WhereEq("dict_id", dictID).
		OrderBy("sort").OrderBy("id").
		Get[models.DictItem](ctx)
}

// InsertDict inserts one dictionary row.
func InsertDict(ctx context.Context, values db.Values) error {
	return db.Table(TableDict).Insert(ctx, values)
}

// ExistsLiveDict reports whether a non-trashed dictionary row exists.
func ExistsLiveDict(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableDict).
		WhereNull("deleted_at").
		WhereEq("id", id).
		Exists(ctx)
}

// DeleteDictCascade soft-deletes a dictionary and all of its items, mirroring
// the PHP Dict::deleting hook.
func DeleteDictCascade(ctx context.Context, id int64) error {
	now := time.Now().Unix()
	if _, err := db.Table(TableDictItem).WhereNull("deleted_at").WhereEq("dict_id", id).
		Update(ctx, db.Values{"deleted_at": now}); err != nil {
		return err
	}
	_, err := db.Table(TableDict).WhereEq("id", id).Update(ctx, db.Values{"deleted_at": now})
	return err
}

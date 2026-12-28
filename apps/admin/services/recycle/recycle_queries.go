// Package recycle holds data access for sys_recycle_bin and snapshot restores.
package recycle

import (
	"context"
	"go.laravel.com/db"
)

const TableRecycleBin = "sys_recycle_bin"

// Row is one sys_recycle_bin record.
type Row struct {
	ID           int64   `db:"id" json:"id"`
	OriginalID   *int64  `db:"original_id" json:"original_id"`
	Data         *string `db:"data" json:"data"`
	RelationData *string `db:"relation_data" json:"relation_data"`
	TableName    string  `db:"table_name" json:"table_name"`
	TablePrefix  *string `db:"table_prefix" json:"table_prefix"`
	Enabled      *int64  `db:"enabled" json:"enabled"`
	IP           *string `db:"ip" json:"ip"`
	OperateBy    *int64  `db:"operate_by" json:"operate_by"`
	CreatedAt    int64   `db:"created_at" json:"created_at"`
	UpdatedAt    int64   `db:"updated_at" json:"updated_at"`
}

// Columns is the sys_recycle_bin whitelist.
var Columns = []string{
	"id", "original_id", "data", "relation_data", "table_name", "table_prefix",
	"enabled", "ip", "operate_by", "created_at", "updated_at",
}

// Exists reports whether a recycle-bin row with id is present.
func Exists(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableRecycleBin).WhereEq("id", id).Exists(ctx)
}

// DeleteByID hard-deletes one recycle-bin row.
func DeleteByID(ctx context.Context, id int64) error {
	_, err := db.Table(TableRecycleBin).WhereEq("id", id).Delete(ctx)
	return err
}

// FindByID returns the recycle-bin row with id, or nil when missing.
func FindByID(ctx context.Context, id int64) (*Row, error) {
	row, err := db.Table(TableRecycleBin).WhereEq("id", id).First[Row](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return &row, nil
}

// InsertInto inserts a snapshot row into a validated table.
func InsertInto(ctx context.Context, table string, values db.Values) error {
	return db.Table(table).Insert(ctx, values)
}

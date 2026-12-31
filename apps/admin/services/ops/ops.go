// Package ops holds data access for the ops tables (crontabs, logs, gateway
// rate rules and the admin accounts referenced by login logs).
package ops

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/core/recycle"
)

// Table names used by the ops domain.
const (
	TableCrontab          = "sys_crontab"
	TableCrontabLog       = "sys_crontab_log"
	TableLoginLog         = "sys_login_log"
	TableOperateLog       = "sys_operate_log"
	TableRateLimiter      = "sys_rate_limiter"
	TableRateRestrictions = "sys_rate_restrictions"
	TableAdmin            = "sys_admin"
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

// Exists reports whether a row with the given primary key exists.
func Exists(ctx context.Context, table string, id int64) (bool, error) {
	return db.Table(table).WhereEq("id", id).Exists(ctx)
}

// DeleteByID captures a recycle snapshot and hard-deletes one row by id.
func DeleteByID(ctx context.Context, table string, id int64) error {
	run := func(ctx context.Context) error {
		if err := recycle.Capture(ctx, table, []int64{id}, recycle.MetaFromContext(ctx)); err != nil {
			return err
		}
		_, err := db.Table(table).WhereEq("id", id).Delete(ctx)
		return err
	}
	if db.InTransaction(ctx) {
		return run(ctx)
	}
	return db.Transaction(ctx, run)
}

// Insert inserts one row into table.
func Insert(ctx context.Context, table string, values db.Values) error {
	return db.Table(table).Insert(ctx, values)
}

// UpdateByID updates one row by primary key.
func UpdateByID(ctx context.Context, table string, id int64, values db.Values) error {
	_, err := db.Table(table).WhereEq("id", id).Update(ctx, values)
	return err
}

// HardDestroy walks the PHP Crud::destroy loop for tables without SoftDeletes,
// capturing a recycle snapshot for every deleted row.
func HardDestroy(ctx context.Context, table string, ids []int64, meta recycle.Meta) ([]string, error) {
	return recycle.Delete(ctx, table, ids, false, meta)
}

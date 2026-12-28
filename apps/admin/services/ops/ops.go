// Package ops holds data access for the ops tables (crontabs, logs, gateway
// rate rules and the admin accounts referenced by login logs).
package ops

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"strconv"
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

// DeleteByID hard-deletes one row by primary key.
func DeleteByID(ctx context.Context, table string, id int64) error {
	_, err := db.Table(table).WhereEq("id", id).Delete(ctx)
	return err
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

// HardDestroy walks the PHP Crud::destroy loop for tables without SoftDeletes.
// Missing ids are skipped and the remaining ids are returned as strings.
func HardDestroy(ctx context.Context, table string, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		exists, err := Exists(ctx, table, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}

		if err := DeleteByID(ctx, table, id); err != nil {
			return nil, err
		}

		deleted = append(deleted, strconv.FormatInt(id, 10))
	}

	return deleted, nil
}

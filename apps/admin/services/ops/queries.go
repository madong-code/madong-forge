package ops

import (
	"context"
	"go.laravel.com/db"
)

// FindCrontab returns one sys_crontab row.
func FindCrontab(ctx context.Context, id int64) (*CrontabRow, error) {
	row, err := db.Table(TableCrontab).Find[CrontabRow](ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// FindCrontabLogsByCrontabIDs returns the logs of the given tasks,
// newest first.
func FindCrontabLogsByCrontabIDs(ctx context.Context, ids []int64) ([]CrontabLogRow, error) {
	if len(ids) == 0 {
		return []CrontabLogRow{}, nil
	}

	return db.Table(TableCrontabLog).WhereIn("crontab_id", ids).
		OrderByDesc("created_at").Get[CrontabLogRow](ctx)
}

// DeleteCrontabLogsByCrontabID removes all logs belonging to one task.
func DeleteCrontabLogsByCrontabID(ctx context.Context, id int64) error {
	_, err := db.Table(TableCrontabLog).WhereEq("crontab_id", id).Delete(ctx)
	return err
}

// FindLoginLog returns one sys_login_log row.
func FindLoginLog(ctx context.Context, id int64) (*LoginLogRow, error) {
	row, err := db.Table(TableLoginLog).Find[LoginLogRow](ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// FindAccountsByIDs returns the admin account fields referenced by login logs.
func FindAccountsByIDs(ctx context.Context, ids []int64) ([]AccountRow, error) {
	if len(ids) == 0 {
		return []AccountRow{}, nil
	}

	return db.Table(TableAdmin).WhereIn("id", ids).
		Select("id", "user_name", "real_name").Get[AccountRow](ctx)
}

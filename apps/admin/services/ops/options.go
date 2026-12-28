// Package ops holds business logic for the ops domain. It never touches
// web.Request/web.Response or go.laravel.com/db directly; controllers translate
// its results into the /adminapi response envelope.
package ops

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"madong/core/crud"
	"strconv"
)

// Row types and column whitelists re-exported from the ops DAO.
// ErrRecordNotFound is returned when a single-row lookup finds no record.
var ErrRecordNotFound = ErrNotFound

// CrontabLogOptions is the crud contract for /ops/crontab-log.
var CrontabLogOptions = crud.Options[CrontabLogRow]{
	Table:   TableCrontabLog,
	Columns: CrontabLogColumns,
	ID:      func(row *CrontabLogRow) int64 { return row.ID },
	Decorate: func(ctx context.Context, rows []*CrontabLogRow) ([]*CrontabLogRow, error) {
		for _, row := range rows {
			row.FillDates()
		}

		return rows, nil
	},
}

// CrontabOptions is the crud contract for /ops/crontab.
var CrontabOptions = crud.Options[CrontabRow]{
	Table:      TableCrontab,
	Columns:    CrontabColumns,
	ID:         func(row *CrontabRow) int64 { return row.ID },
	Decorate:   DecorateCrontabs,
	ForceOrder: "id",
}

// OperateLogOptions is the crud contract for /ops/operate-log.
var OperateLogOptions = crud.Options[OperateLogRow]{
	Table:   TableOperateLog,
	Columns: OperateLogColumns,
	ID:      func(row *OperateLogRow) int64 { return row.ID },
	Decorate: func(ctx context.Context, rows []*OperateLogRow) ([]*OperateLogRow, error) {
		for _, row := range rows {
			row.FillDates()
		}

		return rows, nil
	},
}

// LoginLogOptions is the crud contract for /ops/login-log.
var LoginLogOptions = crud.Options[LoginLogRow]{
	Table:    TableLoginLog,
	Columns:  LoginLogColumns,
	ID:       func(row *LoginLogRow) int64 { return row.ID },
	Decorate: DecorateLoginLogs,
}

// RateLimiterOptions is the crud contract for /ops/rate-limiter.
var RateLimiterOptions = crud.Options[RateLimiterRow]{
	Table:   TableRateLimiter,
	Columns: RateLimiterColumns,
	ID:      func(row *RateLimiterRow) int64 { return row.ID },
	Decorate: func(ctx context.Context, rows []*RateLimiterRow) ([]*RateLimiterRow, error) {
		for _, row := range rows {
			row.FillDates()
		}

		return rows, nil
	},
}

// RateRestrictionsOptions is the crud contract for /ops/rate-restrictions.
var RateRestrictionsOptions = crud.Options[RateRestrictionsRow]{
	Table:   TableRateRestrictions,
	Columns: RateRestrictionsColumns,
	ID:      func(row *RateRestrictionsRow) int64 { return row.ID },
	Decorate: func(ctx context.Context, rows []*RateRestrictionsRow) ([]*RateRestrictionsRow, error) {
		for _, row := range rows {
			row.FillDates()
		}

		return rows, nil
	},
}

// RateLimiterWriteOptions is the write contract for sys_rate_limiter.
var RateLimiterWriteOptions = crud.WriteOptions{Table: TableRateLimiter, Columns: RateLimiterColumns}

// RateRestrictionsWriteOptions is the write contract for sys_rate_restrictions.
var RateRestrictionsWriteOptions = crud.WriteOptions{
	Table:   TableRateRestrictions,
	Columns: RateRestrictionsColumns,
	Keep:    DateInputKeys,
}

// StampCreatedBy fills created_by from the authenticated user unless the body
// already provided a value.
func StampCreatedBy(uid int64, hasUID bool, data db.Values) {
	stampBy("created_by", uid, hasUID, data)
}

// StampUpdatedBy fills updated_by from the authenticated user unless the body
// already provided a value.
func StampUpdatedBy(uid int64, hasUID bool, data db.Values) {
	stampBy("updated_by", uid, hasUID, data)
}

func stampBy(field string, uid int64, hasUID bool, data db.Values) {
	if raw, ok := data[field]; ok && !crud.IsBlank(raw) {
		return
	}

	if hasUID {
		data[field] = uid
	}
}

// DecorateCrontabs fills dates, cycle fields, and each task's latest log.
func DecorateCrontabs(ctx context.Context, rows []*CrontabRow) ([]*CrontabRow, error) {
	for _, row := range rows {
		row.FillDates()
		row.ApplyCycleRule()
	}

	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return rows, nil
	}

	logs, err := FindCrontabLogsByCrontabIDs(ctx, ids)
	if err == nil {
		latest := make(map[int64]map[string]any)
		for _, log := range logs {
			if _, ok := latest[*log.CrontabID]; ok || log.CrontabID == nil {
				continue
			}
			encoded, err := json.Marshal(&log)
			if err != nil {
				continue
			}
			var entry map[string]any
			if json.Unmarshal(encoded, &entry) == nil {
				latest[*log.CrontabID] = entry
			}
		}
		for _, row := range rows {
			row.Logs = latest[row.ID]
		}
	}

	return rows, nil
}

// DecorateLoginLogs fills dates and each row's account relation.
func DecorateLoginLogs(ctx context.Context, rows []*LoginLogRow) ([]*LoginLogRow, error) {
	ids := make([]int64, 0, len(rows))
	seen := make(map[int64]bool)
	for _, row := range rows {
		row.FillDates()
		if row.UserID != nil && *row.UserID != 0 && !seen[*row.UserID] {
			seen[*row.UserID] = true
			ids = append(ids, *row.UserID)
		}
	}

	accounts := make(map[int64]map[string]any)
	if len(ids) > 0 {
		admins, err := FindAccountsByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}

		for _, admin := range admins {
			accounts[admin.ID] = map[string]any{
				"id":        strconv.FormatInt(admin.ID, 10),
				"user_name": admin.UserName,
				"real_name": admin.RealName,
			}
		}
	}

	for _, row := range rows {
		if row.UserID != nil {
			row.Account = accounts[*row.UserID]
		}
	}

	return rows, nil
}

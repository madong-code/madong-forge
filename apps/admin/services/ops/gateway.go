package ops

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// RateLimiterStore inserts one sys_rate_limiter row.
func RateLimiterStore(ctx context.Context, data db.Values, uid int64, hasUID bool) (int64, error) {
	now := time.Now().Unix()
	id := snowflake.Next()
	data["id"] = id
	data["created_at"] = now
	data["updated_at"] = now
	StampCreatedBy(uid, hasUID, data)
	StampUpdatedBy(uid, hasUID, data)

	if err := Insert(ctx, TableRateLimiter, data); err != nil {
		return 0, err
	}

	return id, nil
}

// RateLimiterUpdate updates one sys_rate_limiter row.
func RateLimiterUpdate(ctx context.Context, pathID int64, data db.Values, uid int64, hasUID bool) error {
	id := pathID
	if id == 0 {
		id, _ = crud.ToID(data["id"])
	}
	if id == 0 {
		return errors.New("参数异常缺少主键")
	}

	data["updated_at"] = time.Now().Unix()
	StampUpdatedBy(uid, hasUID, data)
	delete(data, "id")

	return UpdateByID(ctx, TableRateLimiter, id, data)
}

// RateLimiterChangeStatus updates one sys_rate_limiter row after checking it exists.
func RateLimiterChangeStatus(ctx context.Context, pathID int64, data db.Values, uid int64, hasUID bool) error {
	id, _ := crud.ToID(data["id"])
	if id == 0 {
		id = pathID
	}
	if id == 0 {
		return errors.New("参数异常缺少主键")
	}

	exists, err := Exists(ctx, TableRateLimiter, id)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("数据未找到")
	}

	delete(data, "id")
	data["updated_at"] = time.Now().Unix()
	StampUpdatedBy(uid, hasUID, data)

	return UpdateByID(ctx, TableRateLimiter, id, data)
}

// RateRestrictionsStore converts date inputs and inserts one row.
func RateRestrictionsStore(ctx context.Context, data db.Values, uid int64, hasUID bool) (int64, error) {
	convertDateInputs(data)

	now := time.Now().Unix()
	id := snowflake.Next()
	data["id"] = id
	data["created_at"] = now
	data["updated_at"] = now
	StampCreatedBy(uid, hasUID, data)
	StampUpdatedBy(uid, hasUID, data)

	if err := Insert(ctx, TableRateRestrictions, data); err != nil {
		return 0, err
	}

	return id, nil
}

// RateRestrictionsUpdate converts date inputs and updates one row.
func RateRestrictionsUpdate(ctx context.Context, pathID int64, data db.Values, uid int64, hasUID bool) error {
	id := pathID
	if id == 0 {
		id, _ = crud.ToID(data["id"])
	}
	if id == 0 {
		return errors.New("参数异常缺少主键")
	}

	convertDateInputs(data)
	data["updated_at"] = time.Now().Unix()
	StampUpdatedBy(uid, hasUID, data)
	delete(data, "id")

	return UpdateByID(ctx, TableRateRestrictions, id, data)
}

// RateRestrictionsChangeStatus converts date inputs and updates one row after
// checking it exists.
func RateRestrictionsChangeStatus(ctx context.Context, pathID int64, data db.Values, uid int64, hasUID bool) error {
	id, _ := crud.ToID(data["id"])
	if id == 0 {
		id = pathID
	}
	if id == 0 {
		return errors.New("参数异常缺少主键")
	}

	exists, err := Exists(ctx, TableRateRestrictions, id)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("数据未找到")
	}

	convertDateInputs(data)
	delete(data, "id")
	data["updated_at"] = time.Now().Unix()
	StampUpdatedBy(uid, hasUID, data)

	return UpdateByID(ctx, TableRateRestrictions, id, data)
}

func convertDateInputs(data db.Values) {
	if value, ok := data["start_date"]; ok && !crud.IsBlank(value) {
		if stamp, ok := parseDate(crud.ToString(value)); ok {
			data["start_time"] = stamp
		}
	}
	if value, ok := data["end_date"]; ok && !crud.IsBlank(value) {
		if stamp, ok := parseDate(crud.ToString(value)); ok {
			data["end_time"] = stamp
		}
	}

	delete(data, "start_date")
	delete(data, "end_date")
}

func parseDate(text string) (int64, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseInt(text, 10, 64); err == nil {
		return seconds, true
	}

	for _, layout := range []string{
		"2006-01-02 15:04:05", time.RFC3339, "2006-01-02T15:04:05",
		"2006-01-02 15:04", "2006-01-02",
	} {
		if parsed, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return parsed.Unix(), true
		}
	}

	return 0, false
}

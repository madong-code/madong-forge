package member

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/apps/api/services"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

type signRow struct {
	ID             int64   `db:"id" json:"id"`
	MemberID       int64   `db:"member_id" json:"member_id"`
	SignDate       string  `db:"sign_date" json:"sign_date"`
	Points         int64   `db:"points" json:"points"`
	ContinuousDays int64   `db:"continuous_days" json:"continuous_days"`
	IsResign       int64   `db:"is_resign" json:"is_resign"`
	DeviceIP       *string `db:"device_ip" json:"device_ip"`
	DeviceUA       *string `db:"device_ua" json:"device_ua"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
}

func dateOnly(t time.Time) string { return t.Format("2006-01-02") }

func parseSignDate(v any) string {
	switch x := v.(type) {
	case string:
		if len(x) >= 10 {
			return x[:10]
		}
	case time.Time:
		return dateOnly(x)
	case []byte:
		if len(x) >= 10 {
			return string(x[:10])
		}
	}
	return ""
}

func latestSignRow(ctx context.Context, memberID int64) (*signRow, error) {
	row, err := db.Table(tableSign).WhereEq("member_id", memberID).
		OrderByDesc("sign_date").First[signRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func signDates(ctx context.Context, memberID int64, from, to string) ([]string, error) {
	rows, err := db.Table(tableSign).WhereEq("member_id", memberID).
		WhereGe("sign_date", from).WhereLe("sign_date", to).
		OrderBy("sign_date").Get[signRow](ctx)
	if err != nil {
		return nil, err
	}
	dates := make([]string, 0, len(rows))
	for _, row := range rows {
		if d := parseSignDate(row.SignDate); d != "" {
			dates = append(dates, d)
		}
	}
	return dates, nil
}

// Sign performs the daily check-in, awarding one point.
func Sign(ctx context.Context, id, deviceIP, deviceUA string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	today := dateOnly(time.Now())
	yesterday := dateOnly(time.Now().AddDate(0, 0, -1))
	last, err := latestSignRow(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	if last != nil && parseSignDate(last.SignDate) == today {
		return nil, services.NewError(400, "今日已签到")
	}
	continuous := int64(1)
	if last != nil && parseSignDate(last.SignDate) == yesterday {
		continuous = last.ContinuousDays + 1
	}
	now := time.Now().Unix()
	rowID := snowflake.Next()
	err = db.Table(tableSign).Insert(ctx, db.Values{
		"id": rowID, "member_id": m.ID, "sign_date": today, "points": 0,
		"continuous_days": continuous, "is_resign": 0,
		"device_ip": strLimit(deviceIP, 50), "device_ua": strLimit(deviceUA, 50),
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return nil, err
	}
	balance, err := AddPoints(ctx, m.ID, 1, "每日签到", "sign_in", "")
	if err != nil {
		return nil, err
	}
	record := map[string]any{"id": strconv.FormatInt(rowID, 10), "member_id": strconv.FormatInt(m.ID, 10),
		"sign_date": today, "points": 0, "continuous_days": continuous, "is_resign": 0}
	return map[string]any{"points": balance, "continuous_days": continuous, "sign_date": today, "sign_record": record}, nil
}

func strLimit(v string, max int) string {
	if len(v) > max {
		return v[:max]
	}
	return v
}

func continuousDays(last *signRow, today string) int64 {
	if last == nil {
		return 0
	}
	d := parseSignDate(last.SignDate)
	if d == today || d == dateOnly(time.Now().AddDate(0, 0, -1)) {
		return last.ContinuousDays
	}
	return 0
}

// SignStatus returns the member's sign-in summary.
func SignStatus(ctx context.Context, id string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	today := dateOnly(time.Now())
	monthStart := dateOnly(time.Date(time.Now().Year(), time.Now().Month(), 1, 0, 0, 0, 0, time.Local))
	last, err := latestSignRow(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	total, err := db.Table(tableSign).WhereEq("member_id", m.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	monthDates, err := signDates(ctx, m.ID, monthStart, today)
	if err != nil {
		return nil, err
	}
	isSignedToday := last != nil && parseSignDate(last.SignDate) == today
	return map[string]any{
		"is_signed_today": isSignedToday,
		"continuous_days": continuousDays(last, today),
		"total_sign_days": total,
		"month_sign_days": len(monthDates),
		"today":           today,
		"points":          m.Points,
	}, nil
}

// SignCalendar returns the signed dates for a given year and month.
func SignCalendar(ctx context.Context, id string, year, month int) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if year <= 0 {
		year = now.Year()
	}
	if month <= 0 || month > 12 {
		month = int(now.Month())
	}
	start := fmt.Sprintf("%04d-%02d-01", year, month)
	end := dateOnly(time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.Local))
	dates, err := signDates(ctx, m.ID, start, end)
	if err != nil {
		return nil, err
	}
	return map[string]any{"year": year, "month": month, "calendar": dates}, nil
}

// SignStatistics returns sign-in statistics by month, week or year.
func SignStatistics(ctx context.Context, id, kind string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	today := dateOnly(now)
	last, err := latestSignRow(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "week":
		weekday := int(now.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := dateOnly(now.AddDate(0, 0, -(weekday - 1)))
		end := dateOnly(now.AddDate(0, 0, 7-weekday))
		dates, err := signDates(ctx, m.ID, start, end)
		if err != nil {
			return nil, err
		}
		return map[string]any{"week_start": start, "week_end": end, "sign_days": len(dates), "total_days": 7}, nil
	case "year":
		start := fmt.Sprintf("%04d-01-01", now.Year())
		end := fmt.Sprintf("%04d-12-31", now.Year())
		dates, err := signDates(ctx, m.ID, start, end)
		if err != nil {
			return nil, err
		}
		monthly := map[string]int{}
		for i := 1; i <= 12; i++ {
			monthly[strconv.Itoa(i)] = 0
		}
		for _, d := range dates {
			if len(d) >= 7 {
				mo := strings.TrimPrefix(d[5:7], "0")
				monthly[mo]++
			}
		}
		return map[string]any{"year": now.Year(), "total_sign_days": len(dates), "monthly_stats": monthly}, nil
	default:
		monthStart := dateOnly(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local))
		dates, err := signDates(ctx, m.ID, monthStart, today)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"total_sign_days": len(dates),
			"month_sign_days": len(dates),
			"continuous_days": continuousDays(last, today),
			"today_signed":    last != nil && parseSignDate(last.SignDate) == today,
		}, nil
	}
}

// ReSign performs a retroactive make-up sign-in (max 3 per calendar month).
func ReSign(ctx context.Context, id, signDate string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	today := dateOnly(now)
	if signDate == "" || signDate >= today {
		return nil, services.NewError(400, "只能补签今天之前的日期")
	}
	monthStart := dateOnly(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local))
	if signDate < monthStart {
		return nil, services.NewError(400, "只能补签本月内的日期")
	}
	if _, err := time.ParseInLocation("2006-01-02", signDate, time.Local); err != nil {
		return nil, services.NewError(400, "补签日期格式不正确")
	}
	exists, err := db.Table(tableSign).WhereEq("member_id", m.ID).WhereEq("sign_date", signDate).Exists(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, services.NewError(400, "该日期已签到，无需重复补签")
	}
	resigned, err := db.Table(tableSign).WhereEq("member_id", m.ID).WhereEq("is_resign", 1).
		WhereGe("sign_date", monthStart).WhereLe("sign_date", today).Count(ctx)
	if err != nil {
		return nil, err
	}
	if resigned >= 3 {
		return nil, services.NewError(400, "本月补签次数已用完（每月最多3次）")
	}
	d, _ := time.ParseInLocation("2006-01-02", signDate, time.Local)
	hasAdjacent, err := db.Table(tableSign).WhereEq("member_id", m.ID).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("sign_date", dateOnly(d.AddDate(0, 0, -1))).OrWhereEq("sign_date", dateOnly(d.AddDate(0, 0, 1)))
		}).Exists(ctx)
	if err != nil {
		return nil, err
	}
	if !hasAdjacent {
		return nil, services.NewError(400, "补签日期必须与已签到日期相邻")
	}
	ts := time.Now().Unix()
	rowID := snowflake.Next()
	if err := db.Table(tableSign).Insert(ctx, db.Values{
		"id": rowID, "member_id": m.ID, "sign_date": signDate, "points": 0,
		"continuous_days": 0, "is_resign": 1, "created_at": ts, "updated_at": ts,
	}); err != nil {
		return nil, err
	}
	// Recalculate continuous days backwards from the latest signed date.
	dates, err := signDates(ctx, m.ID, monthStart, today)
	if err != nil {
		return nil, err
	}
	streak := int64(0)
	prev := today
	for i := len(dates) - 1; i >= 0; i-- {
		if dates[i] != prev {
			break
		}
		streak++
		_, _ = db.Table(tableSign).WhereEq("member_id", m.ID).WhereEq("sign_date", dates[i]).
			Update(ctx, db.Values{"continuous_days": streak})
		parsed, err := time.ParseInLocation("2006-01-02", dates[i], time.Local)
		if err != nil {
			break
		}
		prev = dateOnly(parsed.AddDate(0, 0, -1))
	}
	balance, err := AddPoints(ctx, m.ID, 1, "补签奖励", "sign_in", "")
	if err != nil {
		return nil, err
	}
	record := map[string]any{"id": strconv.FormatInt(rowID, 10), "member_id": strconv.FormatInt(m.ID, 10),
		"sign_date": signDate, "points": 0, "continuous_days": streak, "is_resign": 1}
	return map[string]any{"points": balance, "continuous_days": streak, "sign_date": signDate, "sign_record": record}, nil
}

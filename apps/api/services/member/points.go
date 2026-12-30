package member

import (
	"context"
	"errors"
	"go.laravel.com/db"
	svcmember "madong/apps/admin/services/member"
	"madong/apps/api/services"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/snowflake"
	"time"
)

type pointsRow struct {
	ID        int64   `db:"id" json:"id"`
	MemberID  int64   `db:"member_id" json:"member_id"`
	Points    int64   `db:"points" json:"points"`
	Balance   *int64  `db:"balance" json:"balance"`
	Type      *int64  `db:"type" json:"type"`
	Source    *string `db:"source" json:"source"`
	Remark    *string `db:"remark" json:"remark"`
	Operator  *string `db:"operator" json:"operator"`
	OrderID   *string `db:"order_id" json:"order_id"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
}

// PointsRecords returns the member's paginated points ledger.
func PointsRecords(ctx context.Context, id string, in map[string]any) (map[string]any, error) {
	if _, err := CurrentMember(ctx, id); err != nil {
		return nil, err
	}
	page, limit := int64(1), int64(20)
	if v := svcauth.Int64(in, "page"); v > 0 {
		page = v
	}
	if v := svcauth.Int64(in, "limit"); v > 0 {
		limit = v
	}
	if limit > 100 {
		limit = 100
	}
	q := db.Table(tablePoints).WhereEq("member_id", id)
	if v := svcauth.Int64(in, "type"); v > 0 {
		q = q.WhereEq("type", v)
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.OrderByDesc("created_at").OrderByDesc("id").Offset(int((page - 1) * limit)).Limit(int(limit)).Get[pointsRow](ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": rows, "total": total, "page": page, "limit": limit}, nil
}

// PointsTotal returns current, monthly and lifetime points.
func PointsTotal(ctx context.Context, id string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	monthEnd := monthStart.AddDate(0, 1, 0).Add(-time.Second)
	monthly, err := db.Table(tablePoints).WhereEq("member_id", id).WhereEq("type", 1).
		WhereGe("created_at", monthStart.Unix()).WhereLe("created_at", monthEnd.Unix()).Sum[int64](ctx, "points")
	if err != nil {
		return nil, err
	}
	total, err := db.Table(tablePoints).WhereEq("member_id", id).WhereEq("type", 1).Sum[int64](ctx, "points")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"current_points": m.Points,
		"monthly_points": monthly,
		"total_points":   total,
	}, nil
}

type levelRow struct {
	ID int64 `db:"id" json:"id"`
}

// MemberLevel resolves the level matching the member's current points.
func MemberLevel(ctx context.Context, id string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	row, err := db.Table(tableLevel).WhereEq("enabled", 1).
		WhereLe("min_points", m.Points).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereGe("max_points", m.Points).OrWhereEq("max_points", 0)
		}).OrderByDesc("level").First[levelRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if !errors.As(err, &missing) {
			return nil, err
		}
		return map[string]any{"level_id": m.LevelID, "points": m.Points}, nil
	}
	return map[string]any{"level_id": row.ID, "points": m.Points}, nil
}

// AddPoints increases points, records a ledger row and recalculates the level.
func AddPoints(ctx context.Context, memberID int64, points int64, remark, source, orderID string) (int64, error) {
	m, err := svcmember.FindMember(ctx, memberID)
	if err != nil || m == nil {
		return 0, services.NewError(404, "会员不存在")
	}
	newBalance := m.Points + points
	now := time.Now().Unix()
	if _, err := db.Table(tableMember).WhereEq("id", memberID).Update(ctx, db.Values{
		"points": newBalance, "updated_at": now,
	}); err != nil {
		return 0, err
	}
	err = db.Table(tablePoints).Insert(ctx, db.Values{
		"id": snowflake.Next(), "member_id": memberID, "points": points,
		"balance": newBalance, "type": 1, "source": source, "remark": nullable(remark),
		"order_id": nullable(orderID), "created_at": now, "updated_at": now,
	})
	if err != nil {
		return 0, err
	}
	_ = recalcLevel(ctx, memberID, newBalance)
	return newBalance, nil
}

func recalcLevel(ctx context.Context, memberID, points int64) error {
	row, err := db.Table(tableLevel).WhereEq("enabled", 1).WhereLe("min_points", points).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereGe("max_points", points).OrWhereEq("max_points", 0)
		}).OrderByDesc("level").First[levelRow](ctx)
	if err != nil {
		return err
	}
	levelID := row.ID
	if levelID == 0 {
		return nil
	}
	_, err = db.Table(tableMember).WhereEq("id", memberID).Update(ctx, db.Values{"level_id": levelID})
	return err
}

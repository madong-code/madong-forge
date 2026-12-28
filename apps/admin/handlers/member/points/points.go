// Package points serves /member/points/*.
//
// Endpoints and required permission codes (PHP PointsController; no
// #[AllowAnonymous] on any action):
//
//	GET  /member/points      -> member:points:list   (Index)
//	GET  /member/points/{id} -> member:points:read   (Show)
//	POST /member/points      -> member:points:create (Store)
//
// Store mirrors MemberPointsService::operate plus PointsChangedListener:
// update member.points, append a member_points log row with a snowflake id,
// and recompute member.level_id from the enabled level ranges.
package points

import (
	"context"
	"errors"
	"go.laravel.com/web"
	svcmember "madong/apps/admin/services/member"
	"madong/core/crud"
	"madong/core/foundation/envelope"
)

// PointType values from app\enum\member\PointType.
const (
	TypeIncrease int64 = 1
	TypeDecrease int64 = 2
	TypeAdjust   int64 = 3
)

// Index answers GET /member/points with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcmember.PointsOptions)
}

// Show answers GET /member/points/{id}.
func Show(r *web.Request) *web.Response {
	row, err := svcmember.PointsShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcmember.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}

		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", row)
}

// Store answers POST /member/points: validate, compute the new balance, and
// write the member update plus the points log in one transaction.
func Store(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	memberID, _ := crud.ToID(body["member_id"])
	points, _ := crud.ToID(body["points"])
	pointType, _ := crud.ToID(body["type"])

	if memberID == 0 {
		return envelope.FailMsg("会员ID不能为空")
	}
	if points <= 0 {
		return envelope.FailMsg("积分数量必须大于0")
	}
	if pointType != TypeIncrease && pointType != TypeDecrease && pointType != TypeAdjust {
		return envelope.FailMsg("积分类型只能是1（增加）、2（减少）或3（调整）")
	}

	source := crud.ToString(body["source"])
	if source == "" {
		source = "admin"
	}
	remark := crud.ToString(body["remark"])
	operator := crud.ToString(body["operator"])

	if err := Apply(r.Context(), memberID, points, pointType, source, remark, operator); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", nil)
}

// Apply performs one points change: member.points update, member_points log
// insert, and level recalculation (the PHP PointsChangedEvent listener).
func Apply(ctx context.Context, memberID, points, pointType int64, source, remark, operator string) error {
	return svcmember.Apply(ctx, memberID, points, pointType, source, remark, operator)
}

// Adjust applies a signed delta to a member's points (MemberService::
// adjustPoints), recording an ADJUST log with the resulting balance.
func Adjust(ctx context.Context, memberID, delta int64, remark string) error {
	return svcmember.Adjust(ctx, memberID, delta, remark)
}

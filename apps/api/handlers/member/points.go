package member

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcmember "madong/apps/api/services/member"
)

// PointsRecord answers GET /api/member/points/record.
func PointsRecord(r *web.Request) *web.Response {
	data, err := svcmember.PointsRecords(r.Context(), id(r), handlers.Input(r))
	return respond("获取成功", data, err)
}

// PointsTotal answers GET /api/member/points/total.
func PointsTotal(r *web.Request) *web.Response {
	data, err := svcmember.PointsTotal(r.Context(), id(r))
	return respond("获取成功", data, err)
}

// PointsLevel answers GET /api/member/points/level.
func PointsLevel(r *web.Request) *web.Response {
	data, err := svcmember.MemberLevel(r.Context(), id(r))
	return respond("获取成功", data, err)
}

// PointsSign answers POST /api/member/points/sign.
func PointsSign(r *web.Request) *web.Response {
	data, err := svcmember.Sign(r.Context(), id(r), handlers.ClientIP(r), r.UserAgent())
	return respond("签到成功", data, err)
}

package member

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcmember "madong/apps/api/services/member"
	"madong/core/foundation/envelope"
)

// Sign answers POST /api/member/sign.
func Sign(r *web.Request) *web.Response {
	data, err := svcmember.Sign(r.Context(), id(r), handlers.ClientIP(r), r.UserAgent())
	return respond("签到成功", data, err)
}

// SignStatus answers GET /api/member/sign/status.
func SignStatus(r *web.Request) *web.Response {
	data, err := svcmember.SignStatus(r.Context(), id(r))
	return respond("获取成功", data, err)
}

// SignCalendar answers GET /api/member/sign/calendar.
func SignCalendar(r *web.Request) *web.Response {
	in := handlers.Input(r)
	data, err := svcmember.SignCalendar(r.Context(), id(r),
		int(handlers.Int64(in, "year")), int(handlers.Int64(in, "month")))
	return respond("获取成功", data, err)
}

// SignStatistics answers GET /api/member/sign/statistics.
func SignStatistics(r *web.Request) *web.Response {
	data, err := svcmember.SignStatistics(r.Context(), id(r), handlers.Str(handlers.Input(r), "type"))
	return respond("获取成功", data, err)
}

// ReSign answers POST /api/member/sign/resign.
func ReSign(r *web.Request) *web.Response {
	data, err := svcmember.ReSign(r.Context(), id(r), handlers.Str(handlers.Input(r), "sign_date"))
	return respond("补签成功", data, err)
}

// UploadAvatar answers POST /api/member/user/avatar.
func UploadAvatar(r *web.Request) *web.Response {
	file, err := handlers.UploadFile(r, "file")
	if err != nil {
		return envelope.FailMsg(err.Error())
	}
	host := "http://" + r.Host
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		host = "https://" + r.Host
	}
	data, err := svcmember.SaveAvatar(r.Context(), id(r), file, host)
	return respond("上传成功", data, err)
}

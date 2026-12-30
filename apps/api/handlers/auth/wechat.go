package auth

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/envelope"
)

// WeappLogin answers POST /api/auth/weapp.
func WeappLogin(r *web.Request) *web.Response {
	result, err := svcauth.HandleWeappLogin(r.Context(), handlers.Input(r), r.Header.Get("X-Tenant-Id"), handlers.ClientIP(r))
	return respondResult("ok", result, err)
}

// WechatLogin answers POST /api/auth/wechat.
func WechatLogin(r *web.Request) *web.Response {
	result, err := svcauth.HandleWechatOaLogin(r.Context(), handlers.Input(r), r.Header.Get("X-Tenant-Id"), handlers.ClientIP(r))
	return respondResult("ok", result, err)
}

// CheckWechatAvailability answers GET /api/auth/wechat/availability.
func CheckWechatAvailability(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", svcauth.CheckWechatAvailability(r.Context()))
}

// GenerateWechatQrCode answers POST /api/auth/wechat/scan.
func GenerateWechatQrCode(r *web.Request) *web.Response {
	result, err := svcauth.Authorize(r.Context(), 2, "login", "web_login",
		r.Header.Get("X-Tenant-Id"), "", r.Request)
	return respondResult("ok", result, err)
}

// CheckWechatScanStatus answers GET /api/auth/wechat/scan/status.
func CheckWechatScanStatus(r *web.Request) *web.Response {
	result, err := svcauth.Status(r.Context(), handlers.Str(handlers.Input(r), "scene_id"), r.Header.Get("X-Tenant-Id"))
	return respondResult("ok", result, err)
}

package auth

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcauth "madong/apps/api/services/auth"
	"madong/core/foundation/envelope"
)

// Providers answers GET /api/auth/third-party/providers.
func Providers(r *web.Request) *web.Response {
	scene := handlers.Str(handlers.Input(r), "render_scene")
	if scene == "" {
		scene = "web_login"
	}
	list, err := svcauth.Providers(r.Context(), scene)
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("ok", list)
}

// RegistrationConfig answers GET /api/auth/third-party/registration-config.
func RegistrationConfig(r *web.Request) *web.Response {
	return envelope.SuccessMsg("ok", svcauth.RegistrationConfig(r.Context()))
}

// Authorize answers POST /api/auth/third-party/authorize.
func Authorize(r *web.Request) *web.Response {
	in := handlers.Input(r)
	result, err := svcauth.Authorize(r.Context(), int(handlers.Int64(in, "platform")),
		handlers.Str(in, "purpose"), handlers.Str(in, "render_scene"),
		r.Header.Get("X-Tenant-Id"), memberID(r), r.Request)
	return respondResult("ok", result, err)
}

// Status answers GET /api/auth/third-party/status.
func Status(r *web.Request) *web.Response {
	in := handlers.Input(r)
	result, err := svcauth.Status(r.Context(), handlers.Str(in, "scene_id"), r.Header.Get("X-Tenant-Id"))
	return respondResult("ok", result, err)
}

// RelayCallback answers POST /api/auth/third-party/callback.
func RelayCallback(r *web.Request) *web.Response {
	in := handlers.Input(r)
	redirect, err := svcauth.RelayCallback(r.Context(), handlers.Str(in, "state"), handlers.Str(in, "code"),
		r.Header.Get("X-Tenant-Id"), r.Request)
	return respondResult("ok", map[string]any{"redirect_url": redirect}, err)
}

// BindTicket answers POST /api/auth/third-party/bind-ticket.
func BindTicket(r *web.Request) *web.Response {
	in := handlers.Input(r)
	result, err := svcauth.BindTicket(r.Context(), handlers.Str(in, "ticket"), r.Header.Get("X-Tenant-Id"),
		memberID(r), handlers.ClientIP(r))
	return respondResult("绑定成功", result, err)
}

// RegisterWithEmail answers POST /api/auth/third-party/register-email.
func RegisterWithEmail(r *web.Request) *web.Response {
	result, err := svcauth.RegisterWithEmail(r.Context(), handlers.Input(r), r.Header.Get("X-Tenant-Id"), handlers.ClientIP(r))
	return respondResult("绑定成功", result, err)
}

// RegisterWithMobileThirdParty answers POST /api/auth/third-party/register-mobile.
func RegisterWithMobileThirdParty(r *web.Request) *web.Response {
	result, err := svcauth.RegisterWithMobileThirdParty(r.Context(), handlers.Input(r), r.Header.Get("X-Tenant-Id"), handlers.ClientIP(r))
	return respondResult("绑定成功", result, err)
}

// SendMobileCode answers POST /api/auth/third-party/send-mobile-code.
func SendMobileCode(r *web.Request) *web.Response {
	in := handlers.Input(r)
	if err := svcauth.ValidateRegisterTicket(r.Context(), handlers.Str(in, "ticket"), r.Header.Get("X-Tenant-Id")); err != nil {
		return handlers.DecodeError(err)
	}
	result, err := svcauth.SendSmsCode(r.Context(), handlers.Str(in, "mobile"), "third_party_register")
	return respondResult("success", result, err)
}

// BindThirdParty answers POST /api/auth/third-party/bind.
func BindThirdParty(r *web.Request) *web.Response {
	result, err := svcauth.BindThirdParty(r.Context(), handlers.Input(r), r.Header.Get("X-Tenant-Id"),
		memberID(r), handlers.ClientIP(r))
	return respondResult("绑定成功", result, err)
}

// UnbindThirdParty answers DELETE /api/auth/third-party/unbind/{platform}.
func UnbindThirdParty(r *web.Request) *web.Response {
	platform := handlers.Int64(map[string]any{"p": r.PathValue("platform")}, "p")
	if err := svcauth.UnbindThirdParty(r.Context(), int(platform), memberID(r)); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("解绑成功", nil)
}

// GetThirdPartyList answers GET /api/auth/third-party/list.
func GetThirdPartyList(r *web.Request) *web.Response {
	in := handlers.Input(r)
	result, err := svcauth.GetThirdPartyList(r.Context(), handlers.Str(in, "render_scene"), memberID(r))
	return respondResult("ok", result, err)
}

// GenerateBindQrCode answers POST /api/auth/third-party/qr-code.
func GenerateBindQrCode(r *web.Request) *web.Response {
	in := handlers.Input(r)
	scene := handlers.Str(in, "render_scene")
	if scene == "" {
		scene = "member_bind"
	}
	result, err := svcauth.GenerateBindQrCode(r.Context(), int(handlers.Int64(in, "platform")), scene,
		r.Header.Get("X-Tenant-Id"), memberID(r), r.Request)
	return respondResult("生成成功", result, err)
}

// CheckBindQrStatus answers GET /api/auth/third-party/qr-status.
func CheckBindQrStatus(r *web.Request) *web.Response {
	result, err := svcauth.Status(r.Context(), handlers.Str(handlers.Input(r), "scene_id"), r.Header.Get("X-Tenant-Id"))
	return respondResult("ok", result, err)
}

// platformCallback handles the seven GET /api/auth/<platform>/callback routes.
func platformCallback(r *web.Request, platformKey string) *web.Response {
	in := handlers.Input(r)
	state := handlers.Str(in, "state")
	if state == "" {
		state = handlers.Str(in, "scene")
	}
	code := handlers.Str(in, "code")
	if state == "" || code == "" {
		return envelope.FailMsg("回调参数错误")
	}
	target, err := svcauth.HandleCallback(r.Context(), platformKey, state, code, r.Request)
	if err != nil {
		return handlers.DecodeError(err)
	}
	return web.Redirect(target)
}

// QQCallback answers GET /api/auth/qq/callback.
func QQCallback(r *web.Request) *web.Response { return platformCallback(r, "qq") }

// WechatCallback answers GET /api/auth/wechat/callback.
func WechatCallback(r *web.Request) *web.Response { return platformCallback(r, "wechat") }

// WeiboCallback answers GET /api/auth/weibo/callback.
func WeiboCallback(r *web.Request) *web.Response { return platformCallback(r, "weibo") }

// DouyinCallback answers GET /api/auth/douyin/callback.
func DouyinCallback(r *web.Request) *web.Response { return platformCallback(r, "douyin") }

// WechatOaCallback answers GET /api/auth/wechat-oa/callback.
func WechatOaCallback(r *web.Request) *web.Response { return platformCallback(r, "wechat_oa") }

// GiteeCallback answers GET /api/auth/gitee/callback.
func GiteeCallback(r *web.Request) *web.Response { return platformCallback(r, "gitee") }

// GithubCallback answers GET /api/auth/github/callback.
func GithubCallback(r *web.Request) *web.Response { return platformCallback(r, "github") }

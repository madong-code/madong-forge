// Package system serves the front-end /api/agreement, captcha, sms, config
// and wechat endpoints.
package system

import (
	"errors"
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcauth "madong/apps/api/services/auth"
	svcsystem "madong/apps/api/services/system"
	"madong/core/foundation/envelope"
)

// raw renders PHP json($result) payloads that already carry their own code/msg.
func raw(data map[string]any, err error) *web.Response {
	if err != nil {
		code := 400
		var coded interface{ Code() int }
		if errors.As(err, &coded) && coded.Code() > 0 {
			code = coded.Code()
		}
		return web.JSON(map[string]any{"code": code, "msg": err.Error()})
	}
	return web.JSON(data)
}

func respond(msg string, data any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, data)
}

// Agreement answers GET /api/agreement/{key}.
func Agreement(r *web.Request) *web.Response {
	return raw(svcsystem.Agreement(r.PathValue("key")))
}

// Captcha answers GET /api/captcha.
func Captcha(r *web.Request) *web.Response {
	data, err := svcsystem.Captcha(r.Context())
	return respond("ok", data, err)
}

// SendSms answers POST /api/sms/{type}.
func SendSms(r *web.Request) *web.Response {
	in := handlers.Input(r)
	mobile := handlers.Str(in, "mobile")
	if mobile == "" {
		mobile = handlers.Str(in, "phone")
	}
	return raw(svcsystem.SendSms(r.Context(), r.PathValue("type"), mobile))
}

// ConfigByCode answers GET /api/system/config/code/{code}.
func ConfigByCode(r *web.Request) *web.Response {
	in := handlers.Input(r)
	data, err := svcsystem.ConfigByCode(r.Context(), r.PathValue("code"), handlers.Str(in, "group_code"))
	return respond("操作成功", data, err)
}

// ConfigValue answers GET /api/system/config/{code}/value.
func ConfigValue(r *web.Request) *web.Response {
	in := handlers.Input(r)
	data, err := svcsystem.ConfigValue(r.Context(), r.PathValue("code"), handlers.Str(in, "key"), handlers.Str(in, "group_code"))
	return respond("操作成功", data, err)
}

// ConfigByGroup answers GET /api/system/config/group/{groupCode}.
func ConfigByGroup(r *web.Request) *web.Response {
	data, err := svcsystem.ConfigByGroup(r.Context(), r.PathValue("groupCode"), handlers.Input(r))
	return respond("操作成功", data, err)
}

// ConfigAllGrouped answers GET /api/system/config/all-grouped.
func ConfigAllGrouped(r *web.Request) *web.Response {
	data, err := svcsystem.ConfigAllGrouped(r.Context(), handlers.Input(r))
	return respond("操作成功", data, err)
}

// WeChatAuthCode answers GET /api/wechat/auth-code.
func WeChatAuthCode(r *web.Request) *web.Response {
	in := handlers.Input(r)
	return raw(svcauth.WeChatAuthCode(r.Context(), r.Request, handlers.Str(in, "redirect_url")))
}

// SyncWechatUserInfo answers GET /api/wechat/sync.
func SyncWechatUserInfo(r *web.Request) *web.Response {
	code := handlers.Str(handlers.Input(r), "code")
	if code == "" {
		return web.JSON(map[string]any{"code": 400, "msg": "授权码不能为空"})
	}
	info, err := svcauth.WeChatUserInfo(r.Context(), code)
	if err != nil {
		return raw(nil, err)
	}
	return web.JSON(map[string]any{"code": 200, "msg": "同步成功", "data": info})
}

// WeChatJssdkConfig answers GET /api/wechat/jssdk-config.
func WeChatJssdkConfig(r *web.Request) *web.Response {
	url := handlers.Str(handlers.Input(r), "url")
	cfg, err := svcauth.WeChatJssdkConfig(r.Context(), url)
	if err != nil {
		return raw(nil, err)
	}
	return web.JSON(map[string]any{"code": 200, "msg": "获取成功", "data": cfg})
}

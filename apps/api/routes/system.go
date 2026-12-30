package routes

import handlersystem "madong/apps/api/handlers/system"

// registerSystemRoutes registers the 10 /api/agreement, /api/captcha,
// /api/sms, /api/system/config and /api/wechat endpoints.
func registerSystemRoutes() {
	addRoute("GET", "/api/agreement/{key}", true, handlersystem.Agreement)
	addRoute("GET", "/api/captcha", true, handlersystem.Captcha)
	addRoute("POST", "/api/sms/{type}", true, handlersystem.SendSms)
	addRoute("GET", "/api/system/config/all-grouped", true, handlersystem.ConfigAllGrouped)
	addRoute("GET", "/api/system/config/code/{code}", true, handlersystem.ConfigByCode)
	addRoute("GET", "/api/system/config/group/{groupCode}", true, handlersystem.ConfigByGroup)
	addRoute("GET", "/api/system/config/{code}/value", true, handlersystem.ConfigValue)
	addRoute("GET", "/api/wechat/auth-code", true, handlersystem.WeChatAuthCode)
	addRoute("GET", "/api/wechat/jssdk-config", true, handlersystem.WeChatJssdkConfig)
	addRoute("GET", "/api/wechat/sync", true, handlersystem.SyncWechatUserInfo)
}

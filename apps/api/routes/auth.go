package routes

import (
	handlerauth "madong/apps/api/handlers/auth"
)

// registerAuthRoutes mounts the 36 authentication endpoints from PHP
// app/api/controller/auth.
func registerAuthRoutes() {
	addRoute("POST", "/api/auth/login", true, handlerauth.Login)
	addRoute("POST", "/api/auth/login/mobile", true, handlerauth.LoginWithMobile)
	addRoute("POST", "/api/auth/logout", true, handlerauth.Logout)
	addRoute("POST", "/api/auth/register", true, handlerauth.Register)
	addRoute("POST", "/api/auth/register/mobile", true, handlerauth.RegisterWithMobile)
	addRoute("POST", "/api/auth/bind", true, handlerauth.BindMobile)
	addRoute("POST", "/api/auth/verify-email", true, handlerauth.VerifyEmail)
	addRoute("POST", "/api/auth/send-email-code", true, handlerauth.SendEmailCode)
	addRoute("POST", "/api/auth/forget-password", true, handlerauth.ForgetPassword)
	addRoute("POST", "/api/auth/refresh", true, handlerauth.Refresh)

	addRoute("GET", "/api/auth/third-party/providers", true, handlerauth.Providers)
	addRoute("GET", "/api/auth/third-party/registration-config", true, handlerauth.RegistrationConfig)
	addRoute("POST", "/api/auth/third-party/authorize", true, handlerauth.Authorize)
	addRoute("GET", "/api/auth/third-party/status", true, handlerauth.Status)
	addRoute("POST", "/api/auth/third-party/callback", true, handlerauth.RelayCallback)
	addRoute("POST", "/api/auth/third-party/bind-ticket", false, handlerauth.BindTicket)
	addRoute("POST", "/api/auth/third-party/register-email", true, handlerauth.RegisterWithEmail)
	addRoute("POST", "/api/auth/third-party/send-mobile-code", true, handlerauth.SendMobileCode)
	addRoute("POST", "/api/auth/third-party/register-mobile", true, handlerauth.RegisterWithMobileThirdParty)
	addRoute("POST", "/api/auth/third-party/bind", false, handlerauth.BindThirdParty)
	addRoute("GET", "/api/auth/third-party/list", false, handlerauth.GetThirdPartyList)
	addRoute("DELETE", "/api/auth/third-party/unbind/{platform}", false, handlerauth.UnbindThirdParty)
	addRoute("POST", "/api/auth/third-party/qr-code", false, handlerauth.GenerateBindQrCode)
	addRoute("GET", "/api/auth/third-party/qr-status", false, handlerauth.CheckBindQrStatus)

	addRoute("GET", "/api/auth/qq/callback", true, handlerauth.QQCallback)
	addRoute("GET", "/api/auth/wechat/callback", true, handlerauth.WechatCallback)
	addRoute("GET", "/api/auth/weibo/callback", true, handlerauth.WeiboCallback)
	addRoute("GET", "/api/auth/douyin/callback", true, handlerauth.DouyinCallback)
	addRoute("GET", "/api/auth/wechat-oa/callback", true, handlerauth.WechatOaCallback)
	addRoute("GET", "/api/auth/gitee/callback", true, handlerauth.GiteeCallback)
	addRoute("GET", "/api/auth/github/callback", true, handlerauth.GithubCallback)

	addRoute("POST", "/api/auth/weapp", true, handlerauth.WeappLogin)
	addRoute("POST", "/api/auth/wechat", true, handlerauth.WechatLogin)
	addRoute("GET", "/api/auth/wechat/availability", true, handlerauth.CheckWechatAvailability)
	addRoute("POST", "/api/auth/wechat/scan", true, handlerauth.GenerateWechatQrCode)
	addRoute("GET", "/api/auth/wechat/scan/status", true, handlerauth.CheckWechatScanStatus)
}

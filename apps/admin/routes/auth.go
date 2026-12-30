// Auth routes: the anonymous login surface and the JWT-guarded profile center.
package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"madong/apps/admin/handlers/auth"
	msgmessage "madong/apps/admin/handlers/content/message"
	"madong/apps/admin/handlers/sysauth"
	"madong/apps/shared/middleware"
	"net/http"
)

func registerAuthRoutes(route *routing.Router) {
	// --- /auth/* : the auth-free login surface (PHP tags 无需授权) ---
	route.Get("/auth/get-captcha-open-flag", auth.GetCaptchaOpenFlag)
	route.Get("/auth/captcha", auth.Captcha)
	route.Post("/auth/send-sms", auth.SendSms)
	route.Post("/auth/login", auth.Login)
	route.Post("/auth/logout", auth.Logout)
	route.Get("/auth/auth/public-key", auth.PublicKey)
	route.Post("/auth/third-party/login", auth.ThirdPartyLogin)
	route.Get("/auth/site-info", auth.SiteInfo)
	route.Get("/site/mode", auth.SiteMode)

	// The madong-single login page probes tenant mode anonymously and treats
	// a 404 as "standard mode" (no tenant selector). Returning 401 here would
	// trigger the front-end refresh/logout loop on the login screen.
	route.Get("/auth/tenant-mode", func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})

	// refresh-token sits outside the JWT group like the PHP
	// #[AllowAnonymous] attribute: the caller presents the refresh token
	// itself (header, query, or body), never an access token.
	route.Match([]string{"GET", "POST"}, "/system/auth/refresh-token", sysauth.RefreshToken)

	// Private-channel auth for the in-process Pusher-compatible WebSocket
	// (/app/{app_key}). push-vue.js posts urlencoded channel_name/socket_id
	// without an Authorization header, so it sits outside the JWT group.
	route.Post("/plugin/webman/push/auth", msgmessage.PushAuth)

	// --- /auth/profile/* : personal center, token required ---
	// Router.Middleware derives a scoped router (the framework API returns
	// it rather than mutating), so the guarded router feeds Group directly.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/auth/profile", auth.ProfileShow)
		route.Put("/auth/profile", auth.UpdateProfile)
		route.Put("/auth/profile/password", auth.UpdatePassword)
		route.Put("/auth/profile/avatar", auth.UpdateAvatar)
		route.Get("/auth/profile/sessions", auth.Sessions)
		route.Delete("/auth/profile/sessions/{jti}", auth.KickoutSession)
		route.Put("/auth/profile/{id}/update-preferences", auth.UpdatePreferences)
	})
}

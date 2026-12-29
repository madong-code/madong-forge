package admin

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"madong/apps/admin/handlers/admin"
	"madong/apps/admin/handlers/auth"
	appconfig "madong/apps/admin/handlers/config"
	msgmessage "madong/apps/admin/handlers/content/message"
	"madong/apps/admin/handlers/dept"
	terminal "madong/apps/admin/handlers/devtools/terminal"
	"madong/apps/admin/handlers/dict"
	"madong/apps/admin/handlers/dictitem"
	"madong/apps/admin/handlers/files"
	"madong/apps/admin/handlers/menu"
	"madong/apps/admin/handlers/plugin"
	"madong/apps/admin/handlers/post"
	"madong/apps/admin/handlers/recycle"
	"madong/apps/admin/handlers/role"
	"madong/apps/admin/handlers/rule"
	"madong/apps/admin/handlers/sysauth"
	"madong/apps/shared/middleware"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"net/http"
)

// API registers every /adminapi route: the auth-free login surface, the
// JWT-guarded profile group, the system/auth RBAC endpoints, and the
// Phase 1 fixtures.
func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", func(*web.Request) *web.Response {
		return web.JSON(map[string]string{"app": "madong-admin", "version": "1.0.0"})
	})

	// Echo is a fixture for the auth middleware and envelope feature tests.
	route.Get("/echo", func(r *web.Request) *web.Response {
		return envelope.Success(map[string]string{"user_id": jwt.UserID(r.Context())})
	}).Middleware(middleware.JWTAuth{})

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

	// --- /system/auth/* : RBAC endpoints behind JWT + permission codes ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		// Token-required, permission-free (AllowAnonymous requireToken).
		route.Get("/system/auth/user-info", sysauth.UserInfo)
		route.Get("/system/auth/user-menus", sysauth.UserMenus)
		route.Get("/system/auth/perm-code", sysauth.PermCode)
		route.Get("/system/auth/user-permissions", sysauth.UserPermissions).
			Middleware(middleware.Permission{Codes: []string{"system:auth:user_permissions"}})
		route.Get("/system/auth/role-menu-ids", sysauth.RoleMenuIds).
			Middleware(middleware.Permission{Codes: []string{"system:auth:role_menu_ids"}})
		route.Get("/system/auth/role-scope-ids", sysauth.RoleScopeIds)
		route.Post("/system/auth/save-role-menu", sysauth.SaveRoleMenu).
			Middleware(middleware.Permission{Codes: []string{"system:auth:role_menu"}})
		route.Get("/system/auth/user-list-by-role-id", sysauth.UserListByRoleId).
			Middleware(middleware.Permission{Codes: []string{"system:auth:role_user_list"}})
		route.Post("/system/auth/save-user-role", sysauth.SaveUserRole).
			Middleware(middleware.Permission{Codes: []string{"system:auth:save_user_role"}})
		route.Post("/system/auth/remove-user-role", sysauth.RemoveUserRole).
			Middleware(middleware.Permission{Codes: []string{"system:auth:remove_user_role"}})
		route.Get("/system/auth/user-list-exclude-role-id", sysauth.UserListExcludeRoleId).
			Middleware(middleware.Permission{Codes: []string{"system:auth:user_list_exclude_role"}})
	})

	// --- /system/admin/* : user management (the PHP AdminController) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/admin", admin.Index).
			Middleware(middleware.Permission{Codes: []string{"system:admin:list"}})
		route.Post("/system/admin", admin.Store).
			Middleware(middleware.Permission{Codes: []string{"system:admin:create"}})
		route.Get("/system/admin/options", admin.Options).
			Middleware(middleware.Permission{Codes: []string{"system:admin:list"}})
		route.Get("/system/admin/{id}", admin.Show).
			Middleware(middleware.Permission{Codes: []string{"system:admin:read"}})
		route.Put("/system/admin/{id}", admin.Update).
			Middleware(middleware.Permission{Codes: []string{"system:admin:update"}})
		route.Put("/system/admin/{id}/locked", admin.Locked).
			Middleware(middleware.Permission{Codes: []string{"system:admin:locked"}})
		route.Put("/system/admin/{id}/unlocked", admin.UnLocked).
			Middleware(middleware.Permission{Codes: []string{"system:admin:un_locked"}})
		route.Put("/system/admin/{id}/change-password", admin.ChangePassword).
			Middleware(middleware.Permission{Codes: []string{"system:admin:change_password"}})
		route.Post("/system/admin/grant-role", admin.GrantRole).
			Middleware(middleware.Permission{Codes: []string{"system:admin:grant_role"}})
		route.Delete("/system/admin/{id}", admin.Destroy).
			Middleware(middleware.Permission{Codes: []string{"system:admin:delete"}})
		route.Delete("/system/admin", admin.BatchDelete).
			Middleware(middleware.Permission{Codes: []string{"system:admin:delete"}})
	})

	// --- /system/role/* : role management (the PHP RoleController) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/role", role.Index).
			Middleware(middleware.Permission{Codes: []string{"system:role:list"}})
		route.Post("/system/role", role.Store).
			Middleware(middleware.Permission{Codes: []string{"system:role:create"}})
		// scope/dept has no permission annotation in the PHP controller.
		route.Get("/system/role/scope/dept", role.ScopeDept)
		route.Get("/system/role/{id}", role.Show).
			Middleware(middleware.Permission{Codes: []string{"system:role:read"}})
		route.Put("/system/role/{id}", role.Update).
			Middleware(middleware.Permission{Codes: []string{"system:role:update"}})
		route.Put("/system/role/{id}/data-scope", role.DataScope).
			Middleware(middleware.Permission{Codes: []string{"system:role:data_scope"}})
		route.Put("/system/role/{id}/change-status", role.ChangeStatus).
			Middleware(middleware.Permission{Codes: []string{"system:role:status"}})
		route.Delete("/system/role/{id}", role.Destroy).
			Middleware(middleware.Permission{Codes: []string{"system:role:delete"}})
		route.Delete("/system/role", role.BatchDelete).
			Middleware(middleware.Permission{Codes: []string{"system:role:delete"}})
	})

	// --- /system/menu/* : menu management (the PHP MenuController) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/menu", menu.Index).
			Middleware(middleware.Permission{Codes: []string{"system:menu:list"}})
		route.Post("/system/menu", menu.Store).
			Middleware(middleware.Permission{Codes: []string{"system:menu:create"}})
		route.Post("/system/menu/batch-store", menu.BatchStore).
			Middleware(middleware.Permission{Codes: []string{"system:menu:batch_store"}})
		route.Get("/system/menu/app/list", menu.AppList).
			Middleware(middleware.Permission{Codes: []string{"system:menu:app_list"}})
		route.Get("/system/menu/{id}", menu.Show).
			Middleware(middleware.Permission{Codes: []string{"system:menu:read"}})
		route.Put("/system/menu/{id}", menu.Update).
			Middleware(middleware.Permission{Codes: []string{"system:menu:update"}})
		route.Delete("/system/menu", menu.Destroy).
			Middleware(middleware.Permission{Codes: []string{"system:menu:delete"}})
		// The template delete carries no permission annotation in the PHP
		// controller.
		route.Delete("/system/menu/{id}", menu.Delete)
	})

	// --- /system/dept/* : org department management (the PHP DeptController) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/dept", dept.Index).
			Middleware(middleware.Permission{Codes: []string{"org:dept:list"}})
		route.Post("/system/dept", dept.Store).
			Middleware(middleware.Permission{Codes: []string{"org:dept:create"}})
		route.Get("/system/dept/tree", dept.Tree).
			Middleware(middleware.Permission{Codes: []string{"org:dept:list"}})
		route.Get("/system/dept/{id}", dept.Show).
			Middleware(middleware.Permission{Codes: []string{"org:dept:read"}})
		route.Put("/system/dept/{id}", dept.Update).
			Middleware(middleware.Permission{Codes: []string{"org:dept:update"}})
		route.Delete("/system/dept/{id}", dept.Destroy).
			Middleware(middleware.Permission{Codes: []string{"org:dept:delete"}})
		route.Delete("/system/dept", dept.BatchDelete).
			Middleware(middleware.Permission{Codes: []string{"org:dept:delete"}})
	})

	// --- /system/post/* : org post management (the PHP PostController) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/post", post.Index).
			Middleware(middleware.Permission{Codes: []string{"org:post:list"}})
		route.Post("/system/post", post.Store).
			Middleware(middleware.Permission{Codes: []string{"org:post:create"}})
		route.Get("/system/post/{id}", post.Show).
			Middleware(middleware.Permission{Codes: []string{"org:post:read"}})
		route.Put("/system/post/{id}", post.Update).
			Middleware(middleware.Permission{Codes: []string{"org:post:update"}})
		route.Delete("/system/post/{id}", post.Destroy).
			Middleware(middleware.Permission{Codes: []string{"org:post:delete"}})
		route.Delete("/system/post", post.BatchDelete).
			Middleware(middleware.Permission{Codes: []string{"org:post:delete"}})
	})

	// --- /system/config anonymous readers: the PHP AllowAnonymous
	// (requireToken: false) attributes ride outside the JWT group. ServeMux
	// can't host group/{group_code} beside the guarded {code}/value, so one
	// two-param pattern dispatches on the kind segment; {code}/value matches
	// a strict subset of paths and still wins its own matches ---
	route.Get("/system/config/{kind}/{key}", appconfig.AnonymousReaders)

	// --- /system/dict/* : dictionary management (the PHP DictController);
	// the static option/enum segments register before the {id} wildcard ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/dict", dict.Index).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:list"}})
		route.Post("/system/dict", dict.Store).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:create"}})
		route.Get("/system/dict/options/by-type", dict.GetByDictType).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:options"}})
		route.Get("/system/dict/enum/list", dict.EnumList).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:enum_list"}})
		route.Get("/system/dict/{id}", dict.Show).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:read"}})
		route.Put("/system/dict/{id}", dict.Update).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:update"}})
		route.Delete("/system/dict/{id}", dict.Destroy).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:delete"}})
		route.Delete("/system/dict", dict.Destroy).
			Middleware(middleware.Permission{Codes: []string{"dict:dict:delete"}})
	})

	// --- /system/dict-item/* : the plain item CRUD (the PHP
	// DictItemController — every endpoint inherits the Crud base) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/dict-item", dictitem.Index).
			Middleware(middleware.Permission{Codes: []string{"dict:item:list"}})
		route.Post("/system/dict-item", dictitem.Store).
			Middleware(middleware.Permission{Codes: []string{"dict:item:create"}})
		route.Get("/system/dict-item/{id}", dictitem.Show).
			Middleware(middleware.Permission{Codes: []string{"dict:item:read"}})
		route.Put("/system/dict-item/{id}", dictitem.Update).
			Middleware(middleware.Permission{Codes: []string{"dict:item:update"}})
		route.Delete("/system/dict-item/{id}", dictitem.Destroy).
			Middleware(middleware.Permission{Codes: []string{"dict:item:delete"}})
		route.Delete("/system/dict-item", dictitem.Destroy).
			Middleware(middleware.Permission{Codes: []string{"dict:item:delete"}})
	})

	// --- /system/config/* : key-value configuration (the PHP
	// ConfigController); the static test/item/all-grouped/items segments
	// register before the {code} wildcard ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Post("/system/config/test/email", appconfig.TestEmail).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Post("/system/config/test/sms", appconfig.TestSms).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Get("/system/config/all-grouped", appconfig.GetAllGrouped)
		route.Get("/system/config/items", appconfig.GetItems)
		route.Post("/system/config/item", appconfig.CreateItem).
			Middleware(middleware.Permission{Codes: []string{"system:config:create"}})
		// item/{id} would conflict with the {code}/value wildcard, so the
		// item write rides the {kind}/{id} dispatch (system:config:update).
		route.Put("/system/config/{kind}/{id}", appconfig.ItemDispatch).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Put("/system/config/item/{id}/toggle", appconfig.ToggleItem).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Post("/system/config", appconfig.Store).
			Middleware(middleware.Permission{Codes: []string{"system:config:create"}})
		route.Get("/system/config/{code}/value", appconfig.GetValue)
		route.Put("/system/config/{code}/value", appconfig.SetValue).
			Middleware(middleware.Permission{Codes: []string{"system:config:update_value"}})
		route.Put("/system/config/{code}", appconfig.Update).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Delete("/system/config/{code}", appconfig.Delete).
			Middleware(middleware.Permission{Codes: []string{"system:config:delete"}})
	})

	// --- /system/files/* : attachments (the PHP FilesController backed by
	// UploadService). access-urls rides outside the JWT group like the PHP
	// AllowAnonymous(requireToken: false) attribute; the local driver shares
	// the site origin, so the resolver returns nothing for every key ---
	route.Post("/system/files/access-urls", files.AccessUrls)

	// --- /system/files/* : the guarded attachment surface; the download-by-*
	// and upload-* static segments stay unambiguous beside the {id} wildcard ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/files", files.Index).
			Middleware(middleware.Permission{Codes: []string{"upload:files:list"}})
		route.Post("/system/files/upload-image", files.UploadImage).
			Middleware(middleware.Permission{Codes: []string{"upload:files:upload_image"}})
		route.Post("/system/files/upload-file", files.UploadFile).
			Middleware(middleware.Permission{Codes: []string{"upload:files:upload_file"}})
		route.Post("/system/files/upload-image-base64", files.UploadImageBase64).
			Middleware(middleware.Permission{Codes: []string{"upload:files:upload_image_base64"}})
		route.Post("/system/files/fetch-and-save-image", files.DownloadNetworkImage).
			Middleware(middleware.Permission{Codes: []string{"upload:files:fetch_and_save_image"}})
		route.Post("/system/files/common/wangeditor", files.Wangeditor).
			Middleware(middleware.Permission{Codes: []string{"upload:files:wangeditor"}})
		route.Get("/system/files/download-by-id/{id}", files.DownloadResourceByID).
			Middleware(middleware.Permission{Codes: []string{"upload:files:download_by_id"}})
		route.Get("/system/files/download-by-hash/{hash}", files.DownloadResourceByHash).
			Middleware(middleware.Permission{Codes: []string{"upload:files:download_by_hash"}})
		route.Get("/system/export/download-excel", files.DownloadExcel).
			Middleware(middleware.Permission{Codes: []string{"upload:files:download_excel"}})
		route.Get("/system/files/{id}", files.Show).
			Middleware(middleware.Permission{Codes: []string{"upload:files:read"}})
		route.Delete("/system/files/{id}", files.Destroy).
			Middleware(middleware.Permission{Codes: []string{"upload:files:delete"}})
		route.Delete("/system/files", files.BatchDelete).
			Middleware(middleware.Permission{Codes: []string{"upload:files:delete"}})
	})

	// --- /system/recycle/* : recycle bin (data recovery) ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/recycle", recycle.Index).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:list"}})
		route.Get("/system/recycle/{id}", recycle.Show).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:read"}})
		route.Delete("/system/recycle", recycle.Destroy).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:delete"}})
		route.Delete("/system/recycle/{id}", recycle.Destroy).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:delete"}})
		route.Put("/system/recycle/restore", recycle.BatchRestore).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:recover"}})
		route.Put("/system/recycle/{id}/restore", recycle.Restore).
			Middleware(middleware.Permission{Codes: []string{"system:recycle:recover"}})
	})

	// --- /system/rule* : interface/permission catalog ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/system/rule-cate", rule.Cate).
			Middleware(middleware.Permission{Codes: []string{"system:rule:cate"}})
		route.Get("/system/rule", rule.Index).
			Middleware(middleware.Permission{Codes: []string{"system:rule:list"}})
		route.Post("/system/rule/refresh", rule.Refresh).
			Middleware(middleware.Permission{Codes: []string{"system:rule:refresh"}})
	})

	// --- /plugin/* : market, declarative install/uninstall SSE, develop CRUD ---
	// A single {rest...} wildcard covers the overlapping develop/{id} and
	// {key}/{action} shapes; plugin.Dispatch enforces per-endpoint permissions.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/plugin", plugin.Index).
			Middleware(middleware.Permission{Codes: []string{"plugin:market:list"}})
		route.Get("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Post("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Put("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
		route.Delete("/plugin/{rest...}", plugin.Dispatch).Timeout(0)
	})

	// --- /terminal/* : SSE terminal with Golden-locked fixed argv catalog ---
	// Both the exact /terminal SSE route and the /terminal/{rest...} catch-all
	// are needed: http.ServeMux's wildcard does not match zero extra segments.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Get("/terminal", terminal.Dispatch).Timeout(0)
		route.Match([]string{"GET", "POST", "PUT", "DELETE"}, "/terminal/{rest...}", terminal.Dispatch).Timeout(0)
	})

	// Compile-time plugin routes register before the catch-all.
	registerPluginRoutes(route)

	// --- remaining domain endpoints (content, member, ops, devtools, web) ---
	// Generated table in dispatch.go preserves each PHP path and #[Permission]
	// code while avoiding ServeMux conflicts between overlapping resources.
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).
		Match([]string{"GET", "POST", "PUT", "DELETE"}, "/{rest...}", Dispatch).Timeout(0)
}

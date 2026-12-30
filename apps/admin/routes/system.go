// System routes: RBAC, admin, role, menu, dept and post management.
package routes

import (
	"go.laravel.com/routing"
	"madong/apps/admin/handlers/admin"
	"madong/apps/admin/handlers/dept"
	"madong/apps/admin/handlers/menu"
	"madong/apps/admin/handlers/post"
	"madong/apps/admin/handlers/role"
	"madong/apps/admin/handlers/sysauth"
	"madong/apps/shared/middleware"
)

func registerSystemRoutes(route *routing.Router) {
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
		route.Get("/system/role/scope/dept", role.ScopeDept).
			Middleware(middleware.Permission{Codes: []string{"system:role:list"}})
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
		route.Delete("/system/menu/{id}", menu.Delete).
			Middleware(middleware.Permission{Codes: []string{"system:menu:delete"}})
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
}

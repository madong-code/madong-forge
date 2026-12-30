// Recycle bin and interface/rule catalog routes.
package routes

import (
	"go.laravel.com/routing"
	"madong/apps/admin/handlers/recycle"
	"madong/apps/admin/handlers/rule"
	"madong/apps/shared/middleware"
)

func registerSystemMiscRoutes(route *routing.Router) {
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
}

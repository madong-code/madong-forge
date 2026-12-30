// Configuration routes: anonymous readers and the guarded config surface.
package routes

import (
	"go.laravel.com/routing"
	appconfig "madong/apps/admin/handlers/config"
	"madong/apps/shared/middleware"
)

func registerConfigRoutes(route *routing.Router) {
	// --- /system/config anonymous readers: the PHP AllowAnonymous
	// (requireToken: false) attributes ride outside the JWT group. ServeMux
	// can't host group/{group_code} beside the guarded {code}/value, so one
	// two-param pattern dispatches on the kind segment; {code}/value matches
	// a strict subset of paths and still wins its own matches ---
	route.Get("/system/config/{kind}/{key}", appconfig.AnonymousReaders)

	// --- /system/config/* : key-value configuration (the PHP
	// ConfigController); the static test/item/all-grouped/items segments
	// register before the {code} wildcard ---
	route.Middleware(middleware.JWTAuth{}, middleware.OperateLog{}).Group(func(route *routing.Router) {
		route.Post("/system/config/test/email", appconfig.TestEmail).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Post("/system/config/test/sms", appconfig.TestSms).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Get("/system/config/all-grouped", appconfig.GetAllGrouped).
			Middleware(middleware.Permission{Codes: []string{"setting:config"}})
		route.Get("/system/config/items", appconfig.GetItems).
			Middleware(middleware.Permission{Codes: []string{"setting:config"}})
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
		route.Get("/system/config/{code}/value", appconfig.GetValue).
			Middleware(middleware.Permission{Codes: []string{"setting:config"}})
		route.Put("/system/config/{code}/value", appconfig.SetValue).
			Middleware(middleware.Permission{Codes: []string{"system:config:update_value"}})
		route.Put("/system/config/{code}", appconfig.Update).
			Middleware(middleware.Permission{Codes: []string{"system:config:update"}})
		route.Delete("/system/config/{code}", appconfig.Delete).
			Middleware(middleware.Permission{Codes: []string{"system:config:delete"}})
	})
}

// Dictionary and dictionary-item routes.
package routes

import (
	"go.laravel.com/routing"
	"madong/apps/admin/handlers/dict"
	"madong/apps/admin/handlers/dictitem"
	"madong/apps/shared/middleware"
)

func registerDictRoutes(route *routing.Router) {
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
}

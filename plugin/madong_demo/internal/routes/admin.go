package routes

import (
	coreplugin "madong/core/plugin"
	adminnote "madong/plugin/madong_demo/internal/handlers/admin/note"
)

// Admin returns the /adminapi endpoints guarded by admin permissions.
func Admin() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		{Group: coreplugin.GroupAdmin, Method: "GET", Path: "/demo/notes", Permission: "plugin:madong_demo:list", Handler: adminnote.Index},
		{Group: coreplugin.GroupAdmin, Method: "POST", Path: "/demo/notes", Permission: "plugin:madong_demo:create", Handler: adminnote.Store},
	}
}

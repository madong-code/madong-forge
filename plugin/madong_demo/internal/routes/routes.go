// Package routes declares the demo plugin's compile-time routes for both the
// admin and site-facing api applications. register.go mounts them via
// core/plugin.RegisterAdminRoutes and RegisterAPIRoutes.
package routes

import (
	coreplugin "madong/core/plugin"
	adminnote "madong/plugin/madong_demo/internal/handlers/admin/note"
	apinote "madong/plugin/madong_demo/internal/handlers/api/note"
)

// Admin returns the /adminapi endpoints guarded by admin permissions.
func Admin() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		{Group: coreplugin.GroupAdmin, Method: "GET", Path: "/demo/notes", Permission: "plugin:madong_demo:list", Handler: adminnote.Index},
		{Group: coreplugin.GroupAdmin, Method: "POST", Path: "/demo/notes", Permission: "plugin:madong_demo:create", Handler: adminnote.Store},
	}
}

// API returns the site-facing /adminapi/web endpoints.
func API() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		{Group: coreplugin.GroupAPI, Method: "GET", Path: "/web/demo/notes/public", Handler: apinote.PublicIndex},
	}
}

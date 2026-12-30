package routes

import (
	coreplugin "madong/core/plugin"
	apinote "madong/plugin/madong_demo/internal/handlers/api/note"
)

// API returns the site-facing /adminapi/web endpoints.
func API() []coreplugin.RouteRegistration {
	return []coreplugin.RouteRegistration{
		{Group: coreplugin.GroupAPI, Method: "GET", Path: "/web/demo/notes/public", Handler: apinote.PublicIndex},
	}
}

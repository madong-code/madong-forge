package routes

import handlerupload "madong/apps/api/handlers/upload"

// registerUploadRoutes registers the 6 /api/file* endpoints.
func registerUploadRoutes() {
	addRoute("POST", "/api/file", true, handlerupload.File)
	addRoute("POST", "/api/file/image", true, handlerupload.Image)
	addRoute("POST", "/api/file/video", true, handlerupload.Video)
	addRoute("POST", "/api/file/base64-image", true, handlerupload.Base64Image)
	addRoute("POST", "/api/file/fetch-image", true, handlerupload.FetchImage)
	addRoute("POST", "/api/file/access-urls", true, handlerupload.AccessUrls)
}

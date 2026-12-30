// Attachment and export routes.
package routes

import (
	"go.laravel.com/routing"
	"madong/apps/admin/handlers/files"
	"madong/apps/shared/middleware"
)

func registerFilesRoutes(route *routing.Router) {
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
}

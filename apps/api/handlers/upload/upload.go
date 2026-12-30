// Package upload serves the front-end /api/file/* endpoints.
package upload

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcupload "madong/apps/api/services/upload"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"strconv"
	"strings"
)

func uid(r *web.Request) int64 {
	n, _ := strconv.ParseInt(jwt.UserID(r.Context()), 10, 64)
	return n
}

func respond(msg string, data any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, data)
}

func uploadMultipart(r *web.Request, kind, defaultSub string) *web.Response {
	file, subDir, err := handlers.UploadMultipart(r, "file")
	if err != nil {
		return envelope.FailMsg("请选择上传文件")
	}
	data, err := svcupload.Multipart(r.Context(), file, kind, subDir, r.Host, uid(r))
	return respond("上传成功", data, err)
}

// Image answers POST /api/file/image.
func Image(r *web.Request) *web.Response {
	return uploadMultipart(r, "image", "image")
}

// Video answers POST /api/file/video.
func Video(r *web.Request) *web.Response {
	return uploadMultipart(r, "video", "video")
}

// File answers POST /api/file.
func File(r *web.Request) *web.Response {
	return uploadMultipart(r, "file", "file")
}

// FetchImage answers POST /api/file/fetch-image.
func FetchImage(r *web.Request) *web.Response {
	in := handlers.Input(r)
	data, err := svcupload.FetchImage(r.Context(), handlers.Str(in, "url"), handlers.Str(in, "sub_dir"), uid(r))
	return respond("拉取成功", data, err)
}

// Base64Image answers POST /api/file/base64-image.
func Base64Image(r *web.Request) *web.Response {
	in := handlers.Input(r)
	data, err := svcupload.Base64Image(r.Context(), handlers.Str(in, "base64"), handlers.Str(in, "sub_dir"), r.Host, uid(r))
	return respond("上传成功", data, err)
}

// AccessUrls answers POST /api/file/access-urls.
func AccessUrls(r *web.Request) *web.Response {
	in := handlers.Input(r)
	var keys []string
	switch typed := in["keys"].(type) {
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				keys = append(keys, text)
			}
		}
	case []string:
		keys = typed
	case string:
		for _, part := range strings.Split(typed, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				keys = append(keys, trimmed)
			}
		}
	default:
		if typed != nil {
			return envelope.FailMsg("参数 keys 必须是数组")
		}
	}
	return envelope.SuccessMsg("ok", svcupload.AccessUrls(r.Context(), keys, r.Host))
}

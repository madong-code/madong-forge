// Package upload implements the front-end /api/file/* endpoints by reusing
// the shared admin upload/dedupe/storage service with PHP api-scene limits.
package upload

import (
	"context"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	svcfiles "madong/apps/admin/services/files"
	"madong/apps/api/services"
)

const (
	maxImageSize = 5 << 20
	maxVideoSize = 100 << 20
	maxFileSize  = 50 << 20
)

var allowedExtensions = map[string]map[string]bool{
	"image": {"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true},
	"video": {"mp4": true, "avi": true, "mov": true, "wmv": true, "flv": true, "mkv": true},
	"file":  {"doc": true, "docx": true, "xls": true, "xlsx": true, "pdf": true, "txt": true, "zip": true, "rar": true, "7z": true},
}

var imageMIME = map[string]struct{ ext, mime string }{
	"image/jpeg": {"jpg", "image/jpeg"},
	"image/jpg":  {"jpg", "image/jpeg"},
	"image/png":  {"png", "image/png"},
	"image/gif":  {"gif", "image/gif"},
	"image/webp": {"webp", "image/webp"},
}

// Multipart uploads a multipart file for kind image/video/file.
func Multipart(ctx context.Context, file svcfiles.UploadFile, kind, subDir, host string, uid int64) (*svcfiles.UploadRow, error) {
	allowed, ok := allowedExtensions[kind]
	if !ok {
		return nil, services.NewError(400, "不支持的上传类型")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(file.Name), "."))
	if ext == "" {
		ext = strings.ToLower(file.Extension)
	}
	if !allowed[ext] {
		return nil, services.NewError(400, "文件格式不支持")
	}
	var limit int64 = maxFileSize
	switch kind {
	case "image":
		limit = maxImageSize
	case "video":
		limit = maxVideoSize
	}
	if int64(file.Size) > limit {
		return nil, services.NewError(400, "文件大小超出限制")
	}
	file.Extension = ext
	if file.ContentType == "" {
		file.ContentType = http.DetectContentType(nil)
	}

	dir := strings.Trim(subDir, "/\\")
	if dir == "" {
		dir = kind
	}
	dir += "/" + time.Now().Format("200601")
	return svcfiles.ServiceUpload(ctx, file, dir, kind, host, uid)
}

// Base64Image decodes a base64 image data URI, validates the raster type and
// persists it through the shared storage service.
func Base64Image(ctx context.Context, raw, subDir, host string, uid int64) (*svcfiles.UploadRow, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, services.NewError(400, "Base64数据不能为空")
	}
	if strings.HasPrefix(raw, "data:image/") {
		idx := strings.Index(raw, ",")
		if idx < 0 {
			return nil, services.NewError(400, "Base64解码失败")
		}
		raw = raw[idx+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
		if err != nil {
			return nil, services.NewError(400, "Base64解码失败")
		}
	}
	if len(data) == 0 || len(data) > maxImageSize {
		return nil, services.NewError(400, "图片大小不能超过5MB")
	}
	detected := http.DetectContentType(data)
	info, ok := imageMIME[strings.ToLower(strings.TrimSpace(strings.Split(detected, ";")[0]))]
	if !ok {
		return nil, services.NewError(400, "只支持JPG、PNG、GIF、WEBP格式的图片")
	}

	tmp, err := os.CreateTemp("", "madong-base64-*."+info.ext)
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(path)
		return nil, err
	}
	tmp.Close()

	dir := strings.Trim(subDir, "/\\")
	if dir == "" {
		dir = "image/" + time.Now().Format("200601")
	}
	file := svcfiles.UploadFile{
		Path:        path,
		Name:        "base64_image." + info.ext,
		Size:        int64(len(data)),
		ContentType: info.mime,
		Extension:   info.ext,
		Open:        func() (*os.File, error) { return os.Open(path) },
	}
	return svcfiles.ServiceUpload(ctx, file, dir, "image", host, uid)
}

// FetchImage downloads a remote image with SSRF protection and stores it.
func FetchImage(ctx context.Context, rawURL, subDir string, uid int64) (*svcfiles.UploadRow, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, services.NewError(400, "图片URL不能为空")
	}
	row, err := svcfiles.SaveNetworkImage(ctx, rawURL, subDir, uid)
	if err != nil {
		return nil, services.NewError(400, err.Error())
	}
	return row, nil
}

// AccessUrls resolves storage keys into public or signed temporary URLs.
func AccessUrls(ctx context.Context, keys []string, host string) []svcfiles.AccessURL {
	return svcfiles.ResolveAccessUrls(ctx, keys, host)
}

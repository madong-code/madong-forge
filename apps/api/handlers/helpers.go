// Package handlers contains the front-end /api/* presentation layer.
package handlers

import (
	"encoding/json"
	"errors"
	"go.laravel.com/web"
	svcfiles "madong/apps/admin/services/files"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// UploadMultipart reads a multipart file field and its sub_dir through the
// framework's cached input (OperateLog's ParseInput already consumed r.Body,
// so r.FormFile would see an empty body).
func UploadMultipart(r *web.Request, field string) (svcfiles.UploadFile, string, error) {
	var in struct {
		File   *web.Upload `json:"file"`
		SubDir string      `json:"sub_dir"`
	}
	if err := r.BindInto(&in); err != nil || in.File == nil {
		return svcfiles.UploadFile{}, "", errors.New("请选择上传文件")
	}
	return svcfiles.UploadFile{
		Path:        in.File.Path(),
		Name:        in.File.Name,
		Size:        in.File.Size,
		ContentType: in.File.ContentType(),
		Extension:   in.File.Extension(),
		Open:        in.File.Open,
	}, strings.TrimSpace(in.SubDir), nil
}

// UploadFile reads a multipart file field into the shared upload service's
// UploadFile value.
func UploadFile(r *web.Request, field string) (svcfiles.UploadFile, error) {
	file, _, err := UploadMultipart(r, field)
	return file, err
}

// Input merges the JSON body (if any), form fields and query parameters into
// one map, mirroring PHP $request->all() for the front-end controllers.
func Input(r *web.Request) map[string]any {
	out := map[string]any{}
	if r.Body != nil {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			for k, v := range body {
				out[k] = v
			}
		}
	}
	_ = r.ParseForm()
	for k, v := range r.PostForm {
		if _, ok := out[k]; !ok && len(v) > 0 {
			out[k] = v[0]
		}
	}
	for k, v := range r.URL.Query() {
		if _, ok := out[k]; !ok && len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}

// Str reads a string field.
func Str(in map[string]any, key string) string {
	v, ok := in[key]
	if !ok || v == nil {
		return ""
	}
	switch typed := v.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		if typed {
			return "1"
		}
		return "0"
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(buf)
	}
}

// Int64 reads an integer field.
func Int64(in map[string]any, key string) int64 {
	v, ok := in[key]
	if !ok || v == nil {
		return 0
	}
	switch typed := v.(type) {
	case float64:
		return int64(typed)
	case int:
		return int64(typed)
	case int64:
		return typed
	case json.Number:
		n, _ := typed.Int64()
		return n
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return n
	default:
		return 0
	}
}

// Bool reads a boolean-ish field, defaulting to def when absent.
func Bool(in map[string]any, key string, def bool) bool {
	v, ok := in[key]
	if !ok || v == nil {
		return def
	}
	switch typed := v.(type) {
	case bool:
		return typed
	case string:
		return typed == "1" || typed == "true" || typed == "on" || typed == "yes"
	default:
		return Int64(in, key) != 0
	}
}

// DecodeError renders a service error with PHP-compatible error code.
func DecodeError(err error) *web.Response {
	code := envelope.CodeFail
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		code = coded.Code()
	}
	return envelope.FailCode(code, err.Error())
}

// ClientIP returns the request's real IP as PHP getRealIp does.
func ClientIP(r *web.Request) string {
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return strings.TrimSpace(strings.Split(ip, ",")[0])
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return strings.TrimSpace(ip)
	}
	return r.IP()
}

// Package files serves /system/files/*: the attachment surface the PHP
// FilesController backed by UploadService — the generic list/show, the
// password-guarded delete with physical storage cleanup, the mode-selected
// uploads (local/oss/cos/qiniu/s3), the network-image fetch (SSRF-guarded),
// the streaming downloads, the token-free access-url resolution, and the
// guarded export download.
package files

import (
	"encoding/base64"
	"encoding/json"
	"go.laravel.com/web"
	"io"
	svcfiles "madong/apps/admin/services/files"
	"madong/apps/shared"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"os"
	"strings"
	"time"
)

// Index answers GET /system/files with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcfiles.UploadOptions)
}

// Show answers GET /system/files/{id} (the PHP parent::show).
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcfiles.UploadOptions)
}

// Destroy answers DELETE /system/files/{id} and — through BatchDelete —
// DELETE /system/files: the removal is irreversible (rows plus physical
// storage), so the current admin's password is verified first.
func Destroy(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	password := crud.ToString(body["password"])
	if password == "" {
		return envelope.FailMsg("请输入管理员密码")
	}

	uid, ok := shared.RequestUserID(r)
	if !ok || !svcfiles.VerifyAdminPassword(ctx, uid, password) {
		return envelope.FailMsg("管理员密码错误")
	}

	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted, err := svcfiles.RemoveWithStorage(ctx, ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// BatchDelete answers DELETE /system/files — the PHP batchDelete just
// forwards to destroy.
func BatchDelete(r *web.Request) *web.Response {
	return Destroy(r)
}

// DownloadNetworkImage answers POST /system/files/fetch-and-save-image: the
// SSRF-guarded remote fetch lands under the local driver and records the
// sys_upload row.
func DownloadNetworkImage(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	row, err := svcfiles.SaveNetworkImage(r.Context(), crud.ToString(body["url"]), crud.ToString(body["sub_dir"]), uid)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", row)
}

// DownloadResourceByID answers GET /system/files/download-by-id/{id} with
// the stored file streamed as an attachment (the PHP response()->download
// on the row's path and filename).
func DownloadResourceByID(r *web.Request) *web.Response {
	row, found, err := svcfiles.FindUploadByID(r.Context(), crud.PathID(r))
	if err != nil || !found {
		return envelope.FailMsg("数据未找到")
	}

	return downloadRow(r, row)
}

// DownloadResourceByHash answers GET /system/files/download-by-hash/{hash}.
func DownloadResourceByHash(r *web.Request) *web.Response {
	hash := r.PathValue("hash")
	if hash == "" {
		return envelope.FailMsg("数据未找到")
	}

	row, found, err := svcfiles.FindUploadByHash(r.Context(), hash)
	if err != nil || !found {
		return envelope.FailMsg("数据未找到")
	}

	return downloadRow(r, row)
}

// AccessUrls answers POST /system/files/access-urls without a token (the
// PHP AllowAnonymous attribute). StorageUrl::resolveMany returns each key's
// canonical public address for cloud spaces, a temporary signed URL for
// private cloud spaces, and an empty list for local storage.
func AccessUrls(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	keys, present := body["keys"]
	if !present {
		keys = []any{}
	}

	var requested []string
	switch value := keys.(type) {
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok {
				requested = append(requested, text)
			}
		}
	case string:
		for _, item := range strings.Split(value, ",") {
			if trimmed := strings.TrimSpace(item); trimmed != "" {
				requested = append(requested, trimmed)
			}
		}
	default:
		return envelope.FailMsg("参数 keys 必须是数组")
	}

	return envelope.SuccessMsg("ok", svcfiles.ResolveAccessUrls(r.Context(), requested, r.Host))
}

// UploadImage answers POST /system/files/upload-image: the multipart file
// lands under <dirname>/<sub_dir|image>/<YYYYMM> and the sys_upload row
// rides back (dedupe returns the existing row for identical bytes).
func UploadImage(r *web.Request) *web.Response {
	var in uploadInput
	if err := r.BindInto(&in); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	row, err := svcfiles.ServiceUpload(r.Context(), uploadFileOf(in.File), in.SubDir, "image", r.Host, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", row)
}

// UploadFile answers POST /system/files/upload-file with the same flow,
// defaulting the sub-dir to file/YYYYMM.
func UploadFile(r *web.Request) *web.Response {
	var in uploadInput
	if err := r.BindInto(&in); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	row, err := svcfiles.ServiceUpload(r.Context(), uploadFileOf(in.File), in.SubDir, "file", r.Host, uid)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", row)
}

// UploadImageBase64 answers POST /system/files/upload-image-base64: the
// multipart image returns inline as a data URI — no sys_upload row rides
// with it — capped at 2 MB and restricted to the raster types.
func UploadImageBase64(r *web.Request) *web.Response {
	var in struct {
		File *web.Upload `json:"file"`
	}
	if err := r.BindInto(&in); err != nil || in.File == nil {
		return envelope.FailMsg("请选择图片文件")
	}

	mimeType := in.File.ContentType()
	switch mimeType {
	case "image/png", "image/jpeg", "image/gif":
	default:
		return envelope.FailMsg("只支持PNG、JPEG、JPG、GIF格式的图片")
	}

	const maxSize = 2 << 20
	if in.File.Size > maxSize {
		return envelope.FailMsg("图片大小不能超过2MB")
	}

	reader, err := in.File.Open()
	if err != nil {
		return envelope.FailMsg("图片读取失败")
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return envelope.FailMsg("图片读取失败")
	}

	return envelope.SuccessMsg("上传成功", map[string]any{
		"base64": "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
		"size":   in.File.Size,
		"mime":   mimeType,
	})
}

// DownloadExcel answers GET /system/export/download-excel: the guard chain
// normalizes and resolves the requested export inside storage/exports, the
// file self-destructs five minutes later (the PHP queue job's 300s delay,
// run here with a timer), and the download streams as an attachment.
func DownloadExcel(r *web.Request) *web.Response {
	safe, err := svcfiles.NormalizeExportPath(r.URL.Query().Get("file_path"))
	if err == nil {
		resolved, resolveErr := svcfiles.ResolveExportPath(safe)
		if resolveErr == nil {
			name := r.URL.Query().Get("file")
			if name == "" {
				name = time.Now().Format("2006-01-02 150405")
			}

			time.AfterFunc(300*time.Second, func() { _ = os.Remove(resolved) })

			return web.Download(svcfiles.AbsolutePath(resolved), svcfiles.SanitizeDownloadName(name))
		}
	}

	return envelope.FailMsg("非法的导出文件路径")
}

// Wangeditor answers POST /system/files/common/wangeditor with the editor's
// own envelope: {errno:0, data} on success and {errno:1, message} on
// failure, with the url field pointing at base_path.
func Wangeditor(r *web.Request) *web.Response {
	var in uploadInput
	if err := r.BindInto(&in); err != nil {
		return web.JSON(map[string]any{"errno": 1, "message": err.Error()})
	}

	uid, _ := shared.RequestUserID(r)
	row, err := svcfiles.ServiceUpload(r.Context(), uploadFileOf(in.File), in.SubDir, "image", r.Host, uid)
	if err != nil {
		return web.JSON(map[string]any{"errno": 1, "message": err.Error()})
	}

	raw, err := row.MarshalJSON()
	if err != nil {
		return web.JSON(map[string]any{"errno": 1, "message": err.Error()})
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return web.JSON(map[string]any{"errno": 1, "message": err.Error()})
	}

	data["url"] = svcfiles.TextPtr(row.BasePath)

	return web.JSON(map[string]any{"errno": 0, "data": data})
}

// uploadInput binds the multipart upload endpoints: the file part plus the
// optional sub_dir text field.
type uploadInput struct {
	File   *web.Upload `json:"file"`
	SubDir string      `json:"sub_dir"`
}

func uploadFileOf(file *web.Upload) svcfiles.UploadFile {
	if file == nil {
		return svcfiles.UploadFile{}
	}

	return svcfiles.UploadFile{
		Path:        file.Path(),
		Name:        file.Name,
		Size:        file.Size,
		ContentType: file.ContentType(),
		Extension:   file.Extension(),
		Open:        file.Open,
	}
}

// downloadRow streams local files back, mirroring response()->download(
// $data->path, $data->filename). Cloud objects have no local file: redirect
// to their canonical (or signed, for private spaces) address instead.
func downloadRow(r *web.Request, row *models.Upload) *web.Response {
	resolved := svcfiles.ResolveLocalPath(svcfiles.OrString(row.Path, row.BasePath))
	if resolved == "" {
		platform := strings.TrimSpace(svcfiles.TextPtr(row.Platform))
		if platform != "" && platform != "local" {
			if target, ok := svcfiles.ResolveObjectURL(r.Context(), platform, svcfiles.OrString(row.BasePath, row.Path), r.Host, 15*time.Minute); ok {
				return web.Redirect(target)
			}
		}
		return envelope.FailMsg("数据未找到")
	}

	return web.Download(svcfiles.AbsolutePath(resolved), svcfiles.TextPtr(row.Filename))
}

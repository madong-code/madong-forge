// Package fileh implements the site-facing AI file endpoints, mirroring PHP
// plugin/ai/app/api/controller/FileController.php with web member/guest owner
// scoping (user_type / user_id / visitor_id).
package fileh

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var (
	safeNameRe = regexp.MustCompile(`[\\/` + `\x00-\x1f` + `]`)
	rangeRe    = regexp.MustCompile(`(?i)bytes=(\d*)-(\d*)`)
)

var videoExts = map[string]bool{
	"mp4": true, "webm": true, "mov": true, "m4v": true,
	"avi": true, "mkv": true, "flv": true, "wmv": true, "m3u8": true,
}

var binaryExts = map[string]bool{
	"pdf": true, "docx": true, "xlsx": true, "xls": true,
	"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true, "bmp": true,
	"mp4": true, "webm": true, "mov": true, "mp3": true, "wav": true,
}

func webContext(r *web.Request) (support.AiRequestContext, bool) {
	info := support.NewContext(r, "web")
	if info.UserType == "member" && info.UserID > 0 {
		return info, true
	}
	if aset.Get(r.Context(), "guest_enabled", "0") != "1" || info.VisitorID == "" {
		return info, false
	}
	return info, true
}

func denyLogin(r *web.Request) *web.Response {
	return common.FailCode(r, "请先登录", 401)
}

func notFound(r *web.Request, msg string) *web.Response {
	return common.FailCode(r, msg, 404).WithStatus(404)
}

func runeCut(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	switch v.(type) {
	case map[string]any, []any:
		return ""
	}
	return strings.TrimSpace(support.StrOf(v))
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func detectMime(ext string, data []byte) string {
	if ext != "" {
		if m := mime.TypeByExtension("." + ext); m != "" {
			return m
		}
	}
	if len(data) > 0 {
		return http.DetectContentType(data[:min(len(data), 512)])
	}
	return ""
}

func queueName() string {
	q := aicfg.Static().Queue.Agent
	if q == "" {
		return "ai:agent"
	}
	return q
}

func enqueue(ctx context.Context, payload map[string]any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = support.Store(ctx).RPush(ctx, queueName(), string(raw))
}

type uploadedFile struct {
	Name   string
	Data   []byte
	Values map[string]string
}

// readUploadedFile reads a multipart part from r.MultipartForm or r.FormFile,
// reconstructing the multipart reader from r.PeekBody if web.ParseInput already
// consumed the embedded http.Request body.
func readUploadedFile(r *web.Request, field string) (*uploadedFile, error) {
	if r == nil {
		return nil, nil
	}
	values := map[string]string{}
	parse := func(req *http.Request) (multipart.File, *multipart.FileHeader, error) {
		if err := req.ParseMultipartForm(64 << 20); err != nil {
			return nil, nil, err
		}
		for k, vs := range req.MultipartForm.Value {
			if len(vs) > 0 {
				values[k] = vs[len(vs)-1]
			}
		}
		return req.FormFile(field)
	}
	fh, hdr, err := parse(r.Request)
	if err != nil || fh == nil {
		raw, perr := r.PeekBody(128 << 20)
		if perr != nil || len(raw) == 0 {
			return nil, err
		}
		syn := &http.Request{Header: http.Header{"Content-Type": []string{r.Header.Get("Content-Type")}}}
		syn.Body = io.NopCloser(bytes.NewReader(raw))
		fh, hdr, err = parse(syn)
		if syn.MultipartForm != nil {
			syn.MultipartForm.RemoveAll()
		}
	}
	if err != nil || fh == nil {
		return nil, err
	}
	defer fh.Close()
	if r.Request.MultipartForm != nil {
		defer r.Request.MultipartForm.RemoveAll()
	}
	data, err := io.ReadAll(fh)
	if err != nil {
		return nil, err
	}
	return &uploadedFile{Name: hdr.Filename, Data: data, Values: values}, nil
}

func owned(r *web.Request, info support.AiRequestContext, id int64) (models.File, bool) {
	if id <= 0 {
		return models.File{}, false
	}
	f, err := common.OwnerScope(aistore.Table("ai_file").WhereEq("id", id).WhereNull("deleted_at"), info, false).
		First[models.File](r.Context())
	return f, err == nil && f.ID > 0
}

func touch(r *web.Request, f *models.File) {
	_, _ = aistore.Table("ai_file").WhereEq("id", f.ID).Update(r.Context(), aistore.Values{
		"last_access_at": support.NowUnix(),
	})
}

func publicRow(f models.File) map[string]any {
	raw, _ := json.Marshal(f)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	delete(out, "path")
	delete(out, "text_extracted")
	return out
}

func baseFields(f models.File) map[string]any {
	return map[string]any{
		"id":            strconv.FormatInt(f.ID, 10),
		"name":          f.Name,
		"ext":           strings.ToLower(f.Ext),
		"kind":          f.Kind,
		"artifact_type": f.ArtifactType,
		"mime":          f.Mime,
		"size":          f.Size,
		"parse_status":  f.ParseStatus,
		"version":       f.Version,
	}
}

func safeDispositionName(name string) string {
	name = strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(name)
	if strings.Contains(name, "/") || strings.Contains(name, "\\") {
		name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	}
	return name
}

func rawURLencode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func safeInlineMime(mimeType string) bool {
	return strings.HasPrefix(mimeType, "image/") || strings.HasPrefix(mimeType, "text/") ||
		strings.HasPrefix(mimeType, "video/") || mimeType == "application/json" || mimeType == "application/pdf"
}

// FileUpload answers POST /api/ai/file/upload.
func FileUpload(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	up, err := readUploadedFile(r, "file")
	if err != nil || up == nil || len(up.Data) == 0 {
		return common.FailCode(r, "缺少文件", 0)
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(up.Name), "."))
	allowRaw := strings.ToLower(aset.Get(ctx, "upload_ext_allow", ""))
	allowed := map[string]bool{}
	for _, item := range strings.Split(allowRaw, ",") {
		if e := strings.TrimSpace(item); e != "" {
			allowed[e] = true
		}
	}
	maxMB := aset.GetInt(ctx, "upload_max_mb", 20)
	if videoExts[ext] {
		maxMB = aset.GetInt(ctx, "upload_video_max_mb", 100)
	}
	size := int64(len(up.Data))
	if size <= 0 || size > int64(maxMB)*1024*1024 {
		return common.FailCode(r, "文件大小超限（最大 "+strconv.Itoa(maxMB)+"MB）", 0)
	}
	if ext == "" || !allowed[ext] {
		return common.FailCode(r, "不支持的文件类型", 0)
	}
	safeName := safeNameRe.ReplaceAllString(up.Name, "_")
	if safeName == "" {
		safeName = "file." + ext
	}
	ownerDir := "u" + strconv.FormatInt(info.UserID, 10)
	if info.UserType == "guest" {
		sum := sha1.Sum([]byte(info.VisitorID))
		ownerDir = "g" + hex.EncodeToString(sum[:])[:16]
	}
	now := support.NowUnix()
	id := snowflake.Next()
	rel := "runtime/ai/files/0/" + ownerDir + "/" + time.Unix(now, 0).Format("200601") +
		"/" + strconv.FormatInt(id, 10) + "." + ext
	storage := support.ArtifactStorage{}
	if err := storage.Put(rel, up.Data); err != nil {
		return common.FailCode(r, "文件保存失败", 0)
	}
	mimeType := detectMime(ext, up.Data)
	in := support.InputAll(r)
	spaceID, projectID := int64(0), int64(0)
	for _, pair := range [][2]string{{"project_id", "project"}, {"space_id", "space"}} {
		raw := strconv.FormatInt(support.Int64Of(in[pair[0]]), 10)
		if raw == "" || raw == "0" {
			continue
		}
		if pair[1] == "project" {
			project, err := common.OwnerScope(aistore.Table("ai_project").WhereEq("id", support.Int64Of(raw)).
				WhereNull("deleted_at"), info, false).First[models.Project](ctx)
			if err == nil && project.ID > 0 {
				projectID = project.ID
				if spaceID == 0 {
					spaceID = project.SpaceID
				}
			}
		} else {
			space, err := common.OwnerScope(aistore.Table("ai_space").WhereEq("id", support.Int64Of(raw)).
				WhereNull("deleted_at"), info, false).First[models.Space](ctx)
			if err == nil && space.ID > 0 {
				spaceID = space.ID
			}
		}
	}
	name := runeCut(safeName, 255)
	err = aistore.Table("ai_file").Insert(ctx, aistore.Values{
		"id": id, "tenant_id": 0,
		"user_type": info.UserType, "user_id": info.UserID, "visitor_id": info.VisitorID,
		"name": name, "kind": "upload", "mime": mimeType, "ext": ext,
		"size": size, "path": rel, "sha256": sha256Hex(up.Data),
		"space_id": spaceID, "project_id": projectID,
		"version": 1, "last_access_at": now, "parse_status": "pending", "status": 1,
		"created_at": now, "updated_at": now, "created_by": info.UserID,
	})
	if err != nil {
		storage.Delete(rel)
		return common.Fail(r, err)
	}
	enqueue(ctx, map[string]any{"type": "file_parse", "file_id": strconv.FormatInt(id, 10)})
	return envelope.SuccessMsg("ok", map[string]any{
		"id": strconv.FormatInt(id, 10), "name": name, "ext": ext,
		"size": size, "mime": mimeType, "parse_status": "pending",
	})
}

// FileList answers GET /api/ai/file/list.
func FileList(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	q := common.OwnerScope(aistore.Table("ai_file").WhereEq("status", 1).WhereNull("deleted_at"), info, false)
	if v := r.URL.Query().Get("kind"); v != "" {
		q = q.WhereEq("kind", v)
	}
	if v := r.URL.Query().Get("artifact_type"); v != "" {
		q = q.WhereEq("artifact_type", v)
	}
	if v := r.URL.Query().Get("keyword"); v != "" {
		q = q.WhereLike("name", "%"+v+"%", false)
	}
	if v := r.URL.Query().Get("conversation_id"); v != "" {
		q = q.WhereEq("conversation_id", support.Int64Of(v))
	}
	if v := r.URL.Query().Get("task_id"); v != "" {
		q = q.WhereEq("task_id", support.Int64Of(v))
	}
	projectID := r.URL.Query().Get("project_id")
	if projectID != "" && projectID != "0" {
		q = q.WhereEq("project_id", support.Int64Of(projectID))
	} else {
		q = q.WhereEq("project_id", 0).WhereNe("source_domain", "project")
	}
	if v := r.URL.Query().Get("space_id"); v != "" {
		q = q.WhereEq("space_id", support.Int64Of(v))
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).
		Get[models.File](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, f := range rows {
		items = append(items, publicRow(f))
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"items": items, "total": total, "page_no": page, "page_size": limit,
	})
}

// FileDetail answers GET /api/ai/file/detail.
func FileDetail(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, ok := owned(r, info, support.Int64Of(r.URL.Query().Get("id")))
	if !ok {
		return notFound(r, "文件不存在")
	}
	return envelope.SuccessMsg("ok", publicRow(f))
}

// FilePreview answers GET /api/ai/file/preview.
func FilePreview(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, ok := owned(r, info, support.Int64Of(r.URL.Query().Get("id")))
	if !ok {
		return notFound(r, "文件不存在")
	}
	ext := strings.ToLower(f.Ext)
	idStr := strconv.FormatInt(f.ID, 10)
	base := baseFields(f)
	if videoExts[ext] || strings.HasPrefix(f.Mime, "video/") {
		touch(r, &f)
		res := map[string]any{
			"preview_type": "video", "content": "", "truncated": false,
			"table": nil, "url": "/api/ai/file/stream/" + idStr,
		}
		for k, v := range base {
			res[k] = v
		}
		return envelope.SuccessMsg("ok", res)
	}
	if ext == "pdf" {
		touch(r, &f)
		res := map[string]any{
			"preview_type": "pdf", "content": support.StrOf(f.TextExtracted),
			"truncated": false, "table": nil,
			"url": "/api/ai/file/download/" + idStr + "?inline=1",
		}
		for k, v := range base {
			res[k] = v
		}
		return envelope.SuccessMsg("ok", res)
	}
	storage := support.ArtifactStorage{}
	abs := storage.Abs(f.Path)
	content := support.StrOf(f.TextExtracted)
	exists := f.Path != "" && storage.Exists(f.Path)
	if content == "" && exists && f.Size <= 2*1024*1024 {
		if (support.FileText{}).Supports(ext) {
			content = (support.FileText{}).Extract(abs, ext)
		} else if raw, err := os.ReadFile(abs); err == nil {
			content = string(raw)
		}
	}
	previewType := "text"
	switch {
	case ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "webp" || ext == "gif" || ext == "bmp":
		previewType = "image"
	case ext == "md" || f.ArtifactType == "markdown":
		previewType = "markdown"
	case ext == "html" || ext == "htm" || f.ArtifactType == "html":
		previewType = "html"
	case ext == "csv" || ext == "tsv" || ext == "xlsx" || f.ArtifactType == "table":
		previewType = "table"
	case ext == "json" || f.ArtifactType == "json":
		previewType = "json"
	case ext == "docx" && f.Kind == "artifact":
		previewType = "markdown"
	}
	var table any
	if previewType == "table" && exists {
		table = (support.FileText{}).TableRows(abs, ext, 300)
	}
	truncated := utf8.RuneCountInString(content) > 60000
	content = runeCut(content, 60000)
	touch(r, &f)
	res := map[string]any{
		"preview_type": previewType, "content": content,
		"truncated": truncated, "table": table,
		"url": "/api/ai/file/download/" + idStr + "?inline=1",
	}
	for k, v := range base {
		res[k] = v
	}
	return envelope.SuccessMsg("ok", res)
}

// FileUpdate answers POST /api/ai/file/update.
func FileUpdate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	f, ok := owned(r, info, support.Int64Of(in["id"]))
	if !ok {
		return notFound(r, "文件不存在")
	}
	if f.Kind != "artifact" {
		return common.FailCode(r, "仅产物文件支持在线编辑", 0)
	}
	ext := strings.ToLower(f.Ext)
	if binaryExts[ext] {
		return common.FailCode(r, "该类型文件不支持在线编辑", 0)
	}
	content := support.StrOf(in["content"])
	if utf8.RuneCountInString(content) > 2*1024*1024 {
		return common.FailCode(r, "文件内容过大，最多支持 200 万字符", 0)
	}
	storage := support.ArtifactStorage{}
	now := support.NowUnix()
	oldRel := f.Path
	oldVersion := f.Version
	rel := "runtime/ai/files/" + support.StrOf(f.TenantID) + "/artifacts/" +
		time.Unix(now, 0).Format("200601") + "/" + support.RandomHex(6) + "_" + filepath.Base(oldRel)
	if err := storage.Put(rel, []byte(content)); err != nil {
		return common.FailCode(r, "文件保存失败", 0)
	}
	if oldVersion > 0 && storage.Exists(oldRel) {
		snapshotRel := storage.VersionRel(oldRel, int(oldVersion))
		if err := storage.Copy(oldRel, snapshotRel); err == nil {
			_ = aistore.Table("ai_artifact_version").Insert(ctx, aistore.Values{
				"id": snowflake.Next(), "tenant_id": f.TenantID, "file_id": f.ID,
				"version": oldVersion, "path": snapshotRel,
				"size": f.Size, "sha256": f.Sha256,
				"change_note": "在线编辑前版本", "source": "editor",
				"created_at": now, "created_by": info.UserID,
			})
		}
	}
	metaJSON, _ := json.Marshal(map[string]any{"source": "editor", "artifact_type": f.ArtifactType})
	if _, err := aistore.Table("ai_file").WhereEq("id", f.ID).Update(ctx, aistore.Values{
		"path": rel, "size": int64(len(content)), "sha256": sha256Hex([]byte(content)),
		"version": oldVersion + 1, "text_extracted": runeCut(content, 2*1024*1024),
		"meta_json": string(metaJSON), "updated_at": now, "last_access_at": now,
	}); err != nil {
		return common.Fail(r, err)
	}
	if f.ProjectID > 0 {
		_, _ = aistore.Table("ai_project").WhereEq("id", f.ProjectID).Update(ctx, aistore.Values{
			"last_active_at": now,
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"id": strconv.FormatInt(f.ID, 10), "name": f.Name,
		"version": oldVersion + 1, "size": int64(len(content)), "content": content,
	})
}

// FileAnalyze answers POST /api/ai/file/analyze.
func FileAnalyze(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	if id == 0 {
		id = support.Int64Of(in["file_id"])
	}
	f, ok := owned(r, info, id)
	if !ok {
		return notFound(r, "文件不存在")
	}
	storage := support.ArtifactStorage{}
	abs := storage.Abs(f.Path)
	if f.Path == "" || !storage.Exists(f.Path) {
		return notFound(r, "文件已清理")
	}
	ext := strings.ToLower(f.Ext)
	table := (support.FileText{}).TableRows(abs, ext, 5000)
	var summary string
	if len(table.Headers) > 0 {
		summary = (support.FileAnalysis{}).AnalyzeTable(f.Name, table)
	} else {
		text := support.StrOf(f.TextExtracted)
		if text == "" && (support.FileText{}).Supports(ext) {
			text = (support.FileText{}).Extract(abs, ext)
		}
		summary = (support.FileAnalysis{}).AnalyzeText(f.Name, text)
	}
	rows := table.Rows[:min(100, len(table.Rows))]
	return envelope.SuccessMsg("ok", map[string]any{
		"id": strconv.FormatInt(f.ID, 10), "name": f.Name, "ext": ext,
		"summary": summary,
		"table": map[string]any{
			"headers": table.Headers, "rows": rows, "total_rows": table.TotalRows,
		},
	})
}

func routeID(r *web.Request) int64 {
	if id := support.Int64Of(r.PathValue("id")); id > 0 {
		return id
	}
	if id := support.Int64Of(r.RouteField("id")); id > 0 {
		return id
	}
	return support.Int64Of(r.URL.Query().Get("id"))
}

// FileDownload answers GET /api/ai/file/download/{id}.
func FileDownload(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, ok := owned(r, info, routeID(r))
	if !ok {
		return notFound(r, "文件不存在")
	}
	storage := support.ArtifactStorage{}
	raw, err := storage.Read(f.Path)
	if err != nil {
		return notFound(r, "文件已清理")
	}
	name := safeDispositionName(f.Name)
	inline := r.URL.Query().Get("inline") == "1"
	mimeType := f.Mime
	if mimeType == "" {
		mimeType = detectMime(f.Ext, raw)
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	kind := "attachment"
	if inline && safeInlineMime(mimeType) {
		kind = "inline"
		touch(r, &f)
	}
	header := http.Header{}
	header.Set("Content-Type", mimeType)
	header.Set("Content-Disposition", kind+`; filename="`+name+`"; filename*=UTF-8''`+rawURLencode(name))
	return &web.Response{Status: http.StatusOK, Header: header, Body: raw}
}

// FileStream answers GET /api/ai/file/stream/{id} with HTTP Range support.
func FileStream(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, ok := owned(r, info, routeID(r))
	if !ok {
		return notFound(r, "文件不存在")
	}
	abs := (support.ArtifactStorage{}).Abs(f.Path)
	fileInfo, err := os.Stat(abs)
	if err != nil || !fileInfo.Mode().IsRegular() {
		return notFound(r, "文件已清理")
	}
	touch(r, &f)
	size := fileInfo.Size()
	mimeType := f.Mime
	if mimeType == "" {
		mimeType = detectMime(f.Ext, nil)
	}
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	header := http.Header{}
	header.Set("Content-Type", mimeType)
	header.Set("Accept-Ranges", "bytes")
	header.Set("Cache-Control", "no-cache")
	if rng := r.Header.Get("range"); rng != "" {
		if m := rangeRe.FindStringSubmatch(rng); len(m) == 3 {
			var start, end int64
			hasStart, hasEnd := m[1] != "", m[2] != ""
			if hasStart {
				start, _ = strconv.ParseInt(m[1], 10, 64)
			}
			if hasEnd {
				end, _ = strconv.ParseInt(m[2], 10, 64)
			}
			if !hasStart && hasEnd {
				length := min(end, size)
				start = size - length
				end = size - 1
			} else {
				if !hasStart {
					start = 0
				}
				if !hasEnd || end >= size {
					end = size - 1
				}
			}
			if start > end || start >= size || start < 0 {
				h := http.Header{}
				h.Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
				return &web.Response{Status: http.StatusRequestedRangeNotSatisfiable, Header: h}
			}
			length := end - start + 1
			header.Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+
				strconv.FormatInt(end, 10)+"/"+strconv.FormatInt(size, 10))
			header.Set("Content-Length", strconv.FormatInt(length, 10))
			body, err := readRange(abs, start, length)
			if err != nil {
				return notFound(r, "文件已清理")
			}
			return &web.Response{Status: http.StatusPartialContent, Header: header, Body: body}
		}
	}
	header.Set("Content-Length", strconv.FormatInt(size, 10))
	raw, err := os.ReadFile(abs)
	if err != nil {
		return notFound(r, "文件已清理")
	}
	return &web.Response{Status: http.StatusOK, Header: header, Body: raw}
}

func readRange(abs string, start, length int64) ([]byte, error) {
	fp, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer fp.Close()
	out := make([]byte, 0, min(length, 1024*1024))
	buf := make([]byte, 512*1024)
	remaining := length
	for remaining > 0 {
		n := int64(len(buf))
		if remaining < n {
			n = remaining
		}
		read, err := fp.ReadAt(buf[:n], start)
		if read > 0 {
			out = append(out, buf[:read]...)
			start += int64(read)
			remaining -= int64(read)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
	}
	return out, nil
}

// FileDelete answers DELETE /api/ai/file/delete.
func FileDelete(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	if id == 0 {
		id = support.Int64Of(r.URL.Query().Get("id"))
	}
	f, ok := owned(r, info, id)
	if !ok {
		return notFound(r, "文件不存在")
	}
	storage := support.ArtifactStorage{}
	versions, err := aistore.Table("ai_artifact_version").WhereEq("file_id", f.ID).
		Get[models.ArtifactVersion](ctx)
	if err == nil {
		for _, v := range versions {
			storage.Delete(v.Path)
			_, _ = aistore.Table("ai_artifact_version").WhereEq("id", v.ID).Delete(ctx)
		}
	}
	storage.Delete(f.Path)
	_, _ = aistore.Table("ai_file").WhereEq("id", f.ID).Update(ctx, aistore.Values{
		"status": 0, "deleted_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	return envelope.SuccessMsg("ok", map[string]any{})
}

// FileReparse answers POST /api/ai/file/reparse.
func FileReparse(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	in := support.InputAll(r)
	f, ok := owned(r, info, support.Int64Of(in["id"]))
	if !ok {
		return notFound(r, "文件不存在")
	}
	if _, err := aistore.Table("ai_file").WhereEq("id", f.ID).Update(r.Context(), aistore.Values{
		"parse_status": "pending", "updated_at": support.NowUnix(),
	}); err != nil {
		return common.Fail(r, err)
	}
	enqueue(r.Context(), map[string]any{"type": "file_parse", "file_id": strconv.FormatInt(f.ID, 10)})
	return envelope.SuccessMsg("ok", map[string]any{"parse_status": "pending"})
}

// FileVersions answers GET /api/ai/file/versions.
func FileVersions(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, ok := owned(r, info, support.Int64Of(r.URL.Query().Get("id")))
	if !ok {
		return notFound(r, "文件不存在")
	}
	rows, err := aistore.Table("ai_artifact_version").WhereEq("file_id", f.ID).
		OrderByDesc("version").Get[models.ArtifactVersion](r.Context())
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, v := range rows {
		items = append(items, map[string]any{
			"id": strconv.FormatInt(v.ID, 10), "file_id": strconv.FormatInt(v.FileID, 10),
			"version": v.Version, "size": v.Size, "sha256": v.Sha256,
			"change_note": v.ChangeNote, "source": v.Source, "created_at": v.CreatedAt,
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"items": items, "current_version": f.Version,
	})
}

func ownedVersion(r *web.Request, info support.AiRequestContext) (models.File, models.ArtifactVersion, bool) {
	in := support.InputAll(r)
	fileID := support.Int64Of(r.URL.Query().Get("id"))
	if fileID == 0 {
		fileID = support.Int64Of(in["id"])
	}
	if fileID == 0 {
		fileID = support.Int64Of(in["file_id"])
	}
	f, ok := owned(r, info, fileID)
	if !ok {
		return models.File{}, models.ArtifactVersion{}, false
	}
	versionID := support.Int64Of(r.URL.Query().Get("version_id"))
	if versionID == 0 {
		versionID = support.Int64Of(in["version_id"])
	}
	if versionID == 0 {
		return f, models.ArtifactVersion{}, true
	}
	v, err := aistore.Table("ai_artifact_version").WhereEq("id", versionID).
		WhereEq("file_id", f.ID).First[models.ArtifactVersion](r.Context())
	if err != nil || v.ID == 0 {
		return f, models.ArtifactVersion{}, false
	}
	return f, v, true
}

// FileVersionPreview answers GET /api/ai/file/version/preview.
func FileVersionPreview(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	f, v, ok := ownedVersion(r, info)
	if !ok || v.ID == 0 {
		return notFound(r, "版本不存在")
	}
	storage := support.ArtifactStorage{}
	ext := strings.ToLower(f.Ext)
	content := ""
	if v.Size <= 2*1024*1024 && v.Path != "" {
		if raw, err := storage.Read(v.Path); err == nil {
			if (support.FileText{}).Supports(ext) {
				content = (support.FileText{}).Extract(storage.Abs(v.Path), ext)
			}
			if content == "" {
				content = string(raw)
			}
		}
	}
	previewType := "text"
	switch {
	case ext == "png" || ext == "jpg" || ext == "jpeg" || ext == "webp" || ext == "gif" || ext == "bmp":
		previewType = "image"
	case ext == "md":
		previewType = "markdown"
	case ext == "html" || ext == "htm":
		previewType = "html"
	case ext == "csv" || ext == "tsv" || ext == "xlsx":
		previewType = "table"
	case ext == "json":
		previewType = "json"
	case ext == "pdf":
		previewType = "pdf"
	}
	truncated := utf8.RuneCountInString(content) > 60000
	content = runeCut(content, 60000)
	return envelope.SuccessMsg("ok", map[string]any{
		"version_id": strconv.FormatInt(v.ID, 10),
		"file_id":    strconv.FormatInt(f.ID, 10),
		"name":       f.Name, "ext": ext, "version": v.Version, "size": v.Size,
		"source": v.Source, "created_at": v.CreatedAt,
		"preview_type": previewType, "content": content, "truncated": truncated,
	})
}

// FileVersionRollback answers POST /api/ai/file/version/rollback.
func FileVersionRollback(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	f, ok := owned(r, info, support.Int64Of(in["id"]))
	if !ok {
		f, ok = owned(r, info, support.Int64Of(in["file_id"]))
	}
	if !ok {
		return notFound(r, "文件不存在")
	}
	v, err := aistore.Table("ai_artifact_version").WhereEq("id", support.Int64Of(in["version_id"])).
		WhereEq("file_id", f.ID).First[models.ArtifactVersion](ctx)
	if err != nil || v.ID == 0 {
		return notFound(r, "版本不存在")
	}
	storage := support.ArtifactStorage{}
	raw, err := storage.Read(v.Path)
	if err != nil {
		return notFound(r, "版本快照文件已清理")
	}
	if len(raw) == 0 {
		return common.FailCode(r, "版本快照内容为空", 0)
	}
	now := support.NowUnix()
	curVersion := f.Version
	curSnapshotRel := storage.VersionRel(f.Path, int(curVersion))
	if err := storage.Copy(f.Path, curSnapshotRel); err == nil {
		_ = aistore.Table("ai_artifact_version").Insert(ctx, aistore.Values{
			"id": snowflake.Next(), "tenant_id": f.TenantID, "file_id": f.ID,
			"version": curVersion, "path": curSnapshotRel, "size": f.Size,
			"sha256": f.Sha256, "change_note": "回滚前自动快照", "source": "rollback",
			"created_at": now, "created_by": info.UserID,
		})
	}
	ext := strings.ToLower(f.Ext)
	newRel := "runtime/ai/files/" + support.StrOf(f.TenantID) + "/artifacts/" +
		time.Unix(now, 0).Format("200601") + "/" + support.RandomHex(6) + "_" + filepath.Base(f.Name)
	if ext != "" && !strings.HasSuffix(strings.ToLower(newRel), "."+ext) {
		newRel += "." + ext
	}
	if err := storage.Put(newRel, raw); err != nil {
		return common.FailCode(r, "回滚写入失败", 0)
	}
	if _, err := aistore.Table("ai_file").WhereEq("id", f.ID).Update(ctx, aistore.Values{
		"path": newRel, "size": int64(len(raw)), "sha256": sha256Hex(raw),
		"version": curVersion + 1, "last_access_at": now, "updated_at": now,
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"file_id": strconv.FormatInt(f.ID, 10), "version": curVersion + 1,
	})
}

// Package knowledgeh implements the admin knowledge base/document endpoints,
// mirroring PHP plugin/ai/app/adminapi/controller/KnowledgeController.php.
package knowledgeh

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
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
	"madong/plugin/ai/internal/service/knowledge"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var safeNameRe = regexp.MustCompile(`[\\/` + `\x00-\x1f` + `]`)

func notFound(r *web.Request, msg string) *web.Response {
	return common.FailCode(r, msg, 404).WithStatus(404)
}

func runeCut(s string, max int) string {
	r := []rune(s)
	if max <= 0 || len(r) <= max {
		return s
	}
	return string(r[:max])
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

func queueName() string {
	q := aicfg.Static().Queue.Agent
	if q == "" {
		return "ai:agent"
	}
	return q
}

// uploadedFile holds a parsed multipart upload plus form values.
type uploadedFile struct {
	Name   string
	Data   []byte
	Values map[string]string
}

// readUploadedFile reads the "file" part from r.MultipartForm / r.FormFile,
// falling back to rebuilding the multipart reader from r.PeekBody when
// web.ParseInput has already consumed the embedded http.Request body.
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
		ct := r.Header.Get("Content-Type")
		syn := &http.Request{Header: http.Header{"Content-Type": []string{ct}}}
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

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// BaseList answers GET /ai/knowledge/base/list (permission ai:knowledge:list).
func BaseList(r *web.Request) *web.Response {
	kw := strings.TrimSpace(r.URL.Query().Get("keyword"))
	scope := r.URL.Query().Get("scope")
	page, limit := common.Page(r, 20, 100)
	rows, total, err := knowledge.ListBases(r.Context(), kw, scope, page, limit)
	if err != nil {
		return common.Fail(r, err)
	}
	return common.List(rows, int64(total), page, limit)
}

// BaseSave answers POST /ai/knowledge/base/save (permission ai:knowledge:create).
func BaseSave(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	name := strOf(in["name"])
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return common.FailCode(r, "名称必填且不超过 64 字", 0)
	}
	scope := "personal"
	if strOf(in["scope"]) == "public" {
		scope = "public"
	}
	chunkSize := 600
	if _, ok := in["chunk_size"]; ok {
		chunkSize = int(support.Int64Of(in["chunk_size"]))
	}
	if chunkSize < 200 {
		chunkSize = 200
	}
	if chunkSize > 2000 {
		chunkSize = 2000
	}
	chunkOverlap := 80
	if _, ok := in["chunk_overlap"]; ok {
		chunkOverlap = int(support.Int64Of(in["chunk_overlap"]))
	}
	if chunkOverlap < 0 {
		chunkOverlap = 0
	}
	if chunkOverlap > 300 {
		chunkOverlap = 300
	}
	description := strOf(in["description"])
	statusVal := int64(1)
	if _, ok := in["status"]; ok {
		statusVal = support.Int64Of(in["status"])
	}
	adminID := support.NewContext(r, "admin").UserID
	if idVal := support.Int64Of(in["id"]); idVal > 0 {
		_, err := aistore.Table("ai_knowledge_base").WhereEq("id", idVal).WhereNull("deleted_at").
			First[models.KnowledgeBase](ctx)
		if err != nil {
			return notFound(r, "知识库不存在")
		}
		if err := knowledge.UpdateBase(ctx, idVal, name, description, scope, chunkSize, chunkOverlap, statusVal); err != nil {
			return common.Fail(r, err)
		}
		return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(idVal, 10)})
	}
	ownerID := adminID
	if scope == "public" {
		ownerID = 0
	}
	kb, err := knowledge.CreateBase(ctx, name, description, scope, chunkSize, chunkOverlap, statusVal, ownerID)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(kb.ID, 10)})
}

// BaseDelete answers DELETE /ai/knowledge/base/delete (permission ai:knowledge:delete).
func BaseDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	_, err := aistore.Table("ai_knowledge_base").WhereEq("id", id).WhereNull("deleted_at").
		First[models.KnowledgeBase](ctx)
	if err != nil {
		return notFound(r, "知识库不存在")
	}
	if err := knowledge.DeleteBase(ctx, id); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// DocList answers GET /ai/knowledge/doc/list (permission ai:knowledge:list).
func DocList(r *web.Request) *web.Response {
	kbID := support.Int64Of(r.URL.Query().Get("kb_id"))
	if kbID == 0 {
		return common.FailCode(r, "缺少 kb_id", 0)
	}
	page, limit := common.Page(r, 20, 100)
	rows, total, err := knowledge.ListDocs(r.Context(), kbID, page, limit)
	if err != nil {
		return common.Fail(r, err)
	}
	return common.List(rows, int64(total), page, limit)
}

// DocCreate answers POST /ai/knowledge/doc/create (permission ai:knowledge:create).
func DocCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	kbID := support.Int64Of(in["kb_id"])
	kb, err := aistore.Table("ai_knowledge_base").WhereEq("id", kbID).WhereNull("deleted_at").
		First[models.KnowledgeBase](ctx)
	if err != nil || kb.ID == 0 {
		return notFound(r, "知识库不存在")
	}
	title := strOf(in["title"])
	if title == "" {
		return common.FailCode(r, "文档标题必填", 0)
	}
	sourceType := "text"
	if v := strOf(in["source_type"]); v == "upload" || v == "text" || v == "url" {
		sourceType = v
	}
	doc, err := knowledge.CreateDoc(ctx, kbID, runeCut(title, 128), sourceType,
		support.Int64Of(in["file_id"]), strOf(in["source_url"]), "", "", 0)
	if err != nil {
		return common.Fail(r, err)
	}
	if content := strOf(in["content"]); content != "" {
		if err := (knowledge.Searcher{}).IndexText(ctx, &doc, &kb, content); err != nil {
			return common.Fail(r, err)
		}
	} else {
		_ = knowledge.Enqueue(ctx, queueName(), map[string]any{
			"type": "kb_process", "doc_id": strconv.FormatInt(doc.ID, 10), "mode": "parse",
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"doc_id": strconv.FormatInt(doc.ID, 10), "parse_status": "pending",
	})
}

// DocUpload answers POST /ai/knowledge/doc/upload (permission ai:knowledge:create).
func DocUpload(r *web.Request) *web.Response {
	ctx := r.Context()
	up, err := readUploadedFile(r, "file")
	if err != nil || up == nil || len(up.Data) == 0 {
		return common.FailCode(r, "缺少文件", 0)
	}
	kbID := support.Int64Of(up.Values["kb_id"])
	if kbID == 0 {
		kbID = support.Int64Of(r.URL.Query().Get("kb_id"))
	}
	_, err = aistore.Table("ai_knowledge_base").WhereEq("id", kbID).WhereNull("deleted_at").
		First[models.KnowledgeBase](ctx)
	if err != nil {
		return notFound(r, "知识库不存在")
	}
	maxMB := aset.GetInt(ctx, "upload_max_mb", 20)
	size := int64(len(up.Data))
	if size <= 0 || size > int64(maxMB)*1024*1024 {
		return common.FailCode(r, "文件大小超限（最大 "+strconv.Itoa(maxMB)+"MB）", 0)
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(up.Name), "."))
	allowRaw := strings.ToLower(aset.Get(ctx, "upload_ext_allow", ""))
	allowed := map[string]bool{}
	for _, item := range strings.Split(allowRaw, ",") {
		if e := strings.TrimSpace(item); e != "" {
			allowed[e] = true
		}
	}
	if ext == "" || !allowed[ext] {
		return common.FailCode(r, "不支持的文件类型", 0)
	}
	safeName := safeNameRe.ReplaceAllString(up.Name, "_")
	if safeName == "" {
		safeName = "file." + ext
	}
	adminID := support.NewContext(r, "admin").UserID
	now := support.NowUnix()
	fid := snowflake.Next()
	rel := "runtime/ai/files/0/a" + strconv.FormatInt(adminID, 10) + "/" +
		timeFormat(now) + "/" + strconv.FormatInt(fid, 10) + "." + ext
	storage := support.ArtifactStorage{}
	if err := storage.Put(rel, up.Data); err != nil {
		return common.FailCode(r, "文件保存失败", 0)
	}
	mimeType := detectMime(ext, up.Data)
	fileVals := aistore.Values{
		"id": fid, "tenant_id": 0, "user_type": "admin", "user_id": adminID,
		"name": runeCut(safeName, 255), "kind": "upload", "mime": mimeType,
		"ext": ext, "size": size, "path": rel, "sha256": sha256Hex(up.Data),
		"version": 1, "last_access_at": now, "parse_status": "pending", "status": 1,
		"created_at": now, "updated_at": now, "created_by": adminID,
	}
	if err := aistore.Table("ai_file").Insert(ctx, fileVals); err != nil {
		storage.Delete(rel)
		return common.Fail(r, err)
	}
	title := strings.TrimSpace(up.Values["title"])
	if title == "" {
		title = strings.TrimSpace(r.URL.Query().Get("title"))
	}
	if title == "" {
		title = strings.TrimSuffix(safeName, filepath.Ext(safeName))
	}
	doc, err := knowledge.CreateDoc(ctx, kbID, runeCut(title, 128), "upload",
		fid, "", runeCut(safeName, 255), ext, size)
	if err != nil {
		return common.Fail(r, err)
	}
	_ = knowledge.Enqueue(ctx, queueName(), map[string]any{
		"type": "kb_process", "doc_id": strconv.FormatInt(doc.ID, 10), "mode": "parse",
	})
	return envelope.SuccessMsg("ok", map[string]any{
		"doc_id": strconv.FormatInt(doc.ID, 10), "parse_status": "pending",
	})
}

// DocChunks answers GET /ai/knowledge/doc/chunks (permission ai:knowledge:list).
func DocChunks(r *web.Request) *web.Response {
	docID := support.Int64Of(r.URL.Query().Get("doc_id"))
	page, limit := common.Page(r, 20, 100)
	rows, total, err := knowledge.ListChunks(r.Context(), docID, page, limit)
	if err != nil {
		return common.Fail(r, err)
	}
	return common.List(rows, int64(total), page, limit)
}

// Search answers POST /ai/knowledge/search (permission ai:knowledge:list).
func Search(r *web.Request) *web.Response {
	in := support.InputAll(r)
	kbIDs := support.ToInt64Slice(in["kb_ids"])
	topK := 5
	if _, ok := in["top_k"]; ok {
		topK = int(support.Int64Of(in["top_k"]))
	}
	res, err := (knowledge.Searcher{}).Search(r.Context(), kbIDs, strOf(in["query"]), topK)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", res)
}

// DocDelete answers DELETE /ai/knowledge/doc/delete (permission ai:knowledge:delete).
func DocDelete(r *web.Request) *web.Response {
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	if id == 0 {
		id = support.Int64Of(in["doc_id"])
	}
	if id == 0 {
		id = support.Int64Of(r.URL.Query().Get("id"))
	}
	if id > 0 {
		if err := knowledge.DeleteDoc(r.Context(), id); err != nil {
			return common.Fail(r, err)
		}
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// DocReparse answers POST /ai/knowledge/doc/reparse (permission ai:knowledge:update).
func DocReparse(r *web.Request) *web.Response {
	in := support.InputAll(r)
	id := support.Int64Of(in["doc_id"])
	if id == 0 {
		id = support.Int64Of(in["id"])
	}
	_, err := aistore.Table("ai_knowledge_doc").WhereEq("id", id).WhereNull("deleted_at").
		First[models.KnowledgeDoc](r.Context())
	if err != nil {
		return notFound(r, "文档不存在")
	}
	if err := knowledge.ReparseDoc(r.Context(), id, queueName()); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

func timeFormat(ts int64) string {
	return time.Unix(ts, 0).Format("200601")
}

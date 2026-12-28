package content_test

import (
	"bytes"
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content/message"
	"madong/apps/admin/handlers/content/notepad"
	"madong/apps/admin/handlers/content/review"
	"madong/core/foundation/jwt"
	"madong/core/foundation/snowflake"
	"madong/tests"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func call(t *testing.T, ctx context.Context, uid int64, method, path, id string, body any, handler func(*web.Request) *web.Response) map[string]any {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}

	httpReq := httptest.NewRequest(method, path, reader)
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	if id != "" {
		httpReq.SetPathValue("id", id)
	}
	ctx = jwt.WithClaims(ctx, &jwt.Claims{ID: strconv.FormatInt(uid, 10), Client: "admin", Type: "access"})
	req := web.NewRequest(httpReq).WithContext(ctx)

	resp := handler(req)
	if resp.Status != http.StatusOK {
		t.Fatalf("%s %s: status %d body %s", method, path, resp.Status, resp.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("%s %s: decode %v: %s", method, path, err, resp.Body)
	}
	if out["code"] != float64(0) {
		t.Fatalf("%s %s: business error %s", method, path, resp.Body)
	}
	return out
}

func dataMap(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	data, ok := out["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected object data, got %v", out["data"])
	}
	return data
}

func dataSlice(t *testing.T, out map[string]any) []any {
	t.Helper()
	data, ok := out["data"].([]any)
	if !ok {
		t.Fatalf("expected array data, got %v", out["data"])
	}
	return data
}

func testUserID(t *testing.T, ctx context.Context) int64 {
	t.Helper()
	row, err := db.Table("sys_admin").Select("id").First[struct {
		ID int64 `db:"id"`
	}](ctx)
	if err != nil {
		t.Fatal(err)
	}
	return row.ID
}

func TestContentMessageDomain(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	uid := testUserID(t, ctx)

	// Category CRUD + compatibility endpoints.
	out := call(t, ctx, uid, "POST", "/content/message/category", "", map[string]any{
		"key": "test_cat_" + strconv.FormatInt(snowflake.Next(), 10), "name": "测试分类",
	}, message.CategoryStore)
	catID := mustID(t, dataMap(t, out)["id"])
	call(t, ctx, uid, "GET", "/content/message/category", "", nil, message.CategoryIndex)
	call(t, ctx, uid, "GET", "/content/message/category/"+strconv.FormatInt(catID, 10), strconv.FormatInt(catID, 10), nil, message.CategoryShow)
	call(t, ctx, uid, "PUT", "/content/message/category/"+strconv.FormatInt(catID, 10), strconv.FormatInt(catID, 10), map[string]any{"name": "测试分类2"}, message.CategoryUpdate)
	call(t, ctx, uid, "GET", "/content/message/category/all", "", nil, message.CategoryAll)
	call(t, ctx, uid, "GET", "/content/message/category/"+strconv.FormatInt(catID, 10)+"/definitions", strconv.FormatInt(catID, 10), nil, message.CategoryDefinitions)
	call(t, ctx, uid, "GET", "/content/message/category/"+strconv.FormatInt(catID, 10)+"/modules", strconv.FormatInt(catID, 10), nil, message.CategoryModules)

	// Definition (manage) + template relation sync.
	defKey := "test_def_" + strconv.FormatInt(snowflake.Next(), 10)
	out = call(t, ctx, uid, "POST", "/content/message/manage", "", map[string]any{
		"category_id": catID, "key": defKey, "name": "测试定义",
	}, message.ManageStore)
	defID := mustID(t, dataMap(t, out)["id"])
	call(t, ctx, uid, "GET", "/content/message/manage", "", nil, message.ManageIndex)
	call(t, ctx, uid, "GET", "/content/message/manage/"+strconv.FormatInt(defID, 10), strconv.FormatInt(defID, 10), nil, message.ManageShow)

	// Template store, preview, registered, enabled, delete.
	tplKey := "test_tpl_" + strconv.FormatInt(snowflake.Next(), 10)
	out = call(t, ctx, uid, "POST", "/content/message/template", "", map[string]any{
		"type": "system", "key": tplKey, "title": "测试模板",
		"content_template": "你好 {nickname}", "definition_id": defID,
	}, message.TemplateStore)
	tplID := mustID(t, dataMap(t, out)["id"])
	call(t, ctx, uid, "GET", "/content/message/template", "", nil, message.TemplateIndex)
	call(t, ctx, uid, "GET", "/content/message/template?EQ_definition_id="+strconv.FormatInt(defID, 10), "", nil, message.TemplateIndex)
	call(t, ctx, uid, "GET", "/content/message/template/"+strconv.FormatInt(tplID, 10), strconv.FormatInt(tplID, 10), nil, message.TemplateShow)
	call(t, ctx, uid, "GET", "/content/message/template/registered", "", nil, message.TemplateRegistered)
	preview := dataMap(t, call(t, ctx, uid, "POST", "/content/message/template/preview", "", map[string]any{
		"mode": "inline", "type": "system", "inline_template": "你好 {nickname}",
	}, message.TemplatePreview))
	if rendered, ok := preview["rendered"].(map[string]any); !ok || rendered["content"] != "你好 演示用户" {
		t.Fatalf("unexpected preview: %v", preview)
	}
	call(t, ctx, uid, "PUT", "/content/message/template/"+strconv.FormatInt(tplID, 10)+"/enabled", strconv.FormatInt(tplID, 10),
		map[string]any{"enabled": 0}, message.TemplateChangeStatus)

	call(t, ctx, uid, "GET", "/content/message/manage/"+strconv.FormatInt(defID, 10)+"/templates", strconv.FormatInt(defID, 10), nil, message.ManageTemplateList)
	call(t, ctx, uid, "POST", "/content/message/manage/"+strconv.FormatInt(defID, 10)+"/templates", strconv.FormatInt(defID, 10),
		map[string]any{"template_ids": []string{strconv.FormatInt(tplID, 10)}}, message.ManageTemplateSync)
	call(t, ctx, uid, "POST", "/content/message/manage/"+strconv.FormatInt(defID, 10)+"/templates", strconv.FormatInt(defID, 10),
		map[string]any{"template_ids": []any{}}, message.ManageTemplateSync)
	call(t, ctx, uid, "DELETE", "/content/message/template/"+strconv.FormatInt(tplID, 10), strconv.FormatInt(tplID, 10), nil, message.TemplateDestroy)

	// Subscribe: opt-out semantics.
	call(t, ctx, uid, "GET", "/content/message/subscribe", "", nil, message.SubscribeMine)
	call(t, ctx, uid, "POST", "/content/message/subscribe/batch-set", "", map[string]any{
		"settings": []map[string]any{{"definition_id": defID, "is_subscribed": false}},
	}, message.SubscribeBatchSet)
	mine := dataMap(t, call(t, ctx, uid, "GET", "/content/message/subscribe", "", nil, message.SubscribeMine))
	if mine["total"].(float64) == 0 {
		t.Fatalf("expected subscribe definitions")
	}
	call(t, ctx, uid, "POST", "/content/message/subscribe/init", "", nil, message.SubscribeInit)

	// Notify: seed one unread message for the current user.
	msgID := snowflake.Next()
	now := time.Now().Unix()
	if err := db.Table("sys_message").Insert(ctx, db.Values{
		"id": msgID, "definition_id": defID, "category_id": catID,
		"title": "测试通知", "content": "内容", "sender_id": uid,
		"receiver_id": uid, "status": "unread", "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	unread := dataMap(t, call(t, ctx, uid, "GET", "/content/message/notify/unread-count", "", nil, message.NotifyUnreadCount))
	if unread["total"].(float64) < 1 {
		t.Fatalf("expected unread >= 1, got %v", unread)
	}
	list := dataMap(t, call(t, ctx, uid, "GET", "/content/message/notify", "", nil, message.NotifyIndex))
	if list["total"].(float64) < 1 {
		t.Fatalf("expected notify list >= 1")
	}
	call(t, ctx, uid, "GET", "/content/message/notify/"+strconv.FormatInt(msgID, 10), strconv.FormatInt(msgID, 10), nil, message.NotifyShow)
	call(t, ctx, uid, "PUT", "/content/message/notify/"+strconv.FormatInt(msgID, 10)+"/read", strconv.FormatInt(msgID, 10), nil, message.NotifyMarkRead)
	call(t, ctx, uid, "PUT", "/content/message/notify/batch-read", "", map[string]any{"ids": []string{strconv.FormatInt(msgID, 10)}}, message.NotifyBatchRead)
	call(t, ctx, uid, "PUT", "/content/message/notify/read-all", "", nil, message.NotifyReadAll)
	call(t, ctx, uid, "DELETE", "/content/message/notify/batch-delete", "", map[string]any{"ids": []string{strconv.FormatInt(msgID, 10)}}, message.NotifyBatchDelete)
	call(t, ctx, uid, "DELETE", "/content/message/notify/"+strconv.FormatInt(msgID, 10), strconv.FormatInt(msgID, 10), nil, message.NotifyDestroy)

	// Cleanup definitions/categories.
	call(t, ctx, uid, "DELETE", "/content/message/manage/"+strconv.FormatInt(defID, 10), strconv.FormatInt(defID, 10), nil, message.ManageDestroy)
	call(t, ctx, uid, "DELETE", "/content/message/category/"+strconv.FormatInt(catID, 10), strconv.FormatInt(catID, 10), nil, message.CategoryDestroy)
}

func TestContentNotepadDomain(t *testing.T) {
	ctx := tests.New(t).Context()
	uid := testUserID(t, ctx)

	folderID := mustID(t, dataMap(t, call(t, ctx, uid, "POST", "/content/notepad/folder", "", map[string]any{
		"name": "测试文件夹",
	}, notepad.FolderStore))["id"])
	call(t, ctx, uid, "GET", "/content/notepad/folder", "", nil, notepad.FolderIndex)
	call(t, ctx, uid, "GET", "/content/notepad/folder/tree", "", nil, notepad.FolderTree)
	call(t, ctx, uid, "PUT", "/content/notepad/folder/"+strconv.FormatInt(folderID, 10), strconv.FormatInt(folderID, 10),
		map[string]any{"name": "测试文件夹2"}, notepad.FolderUpdate)

	docID := mustID(t, dataMap(t, call(t, ctx, uid, "POST", "/content/notepad/document", "", map[string]any{
		"folder_id": folderID, "title": "测试文档", "content": "# hello",
	}, notepad.DocumentStore))["id"])
	call(t, ctx, uid, "GET", "/content/notepad/document", "", nil, notepad.DocumentIndex)
	call(t, ctx, uid, "GET", "/content/notepad/document/"+strconv.FormatInt(docID, 10), strconv.FormatInt(docID, 10), nil, notepad.DocumentShow)
	call(t, ctx, uid, "PUT", "/content/notepad/document/"+strconv.FormatInt(docID, 10), strconv.FormatInt(docID, 10),
		map[string]any{"content": "# updated"}, notepad.DocumentUpdate)
	folder2 := mustID(t, dataMap(t, call(t, ctx, uid, "POST", "/content/notepad/folder", "", map[string]any{
		"name": "目标文件夹",
	}, notepad.FolderStore))["id"])
	call(t, ctx, uid, "PUT", "/content/notepad/document/"+strconv.FormatInt(docID, 10)+"/move", strconv.FormatInt(docID, 10),
		map[string]any{"folder_id": folder2}, notepad.DocumentMove)
	call(t, ctx, uid, "DELETE", "/content/notepad/document/"+strconv.FormatInt(docID, 10), strconv.FormatInt(docID, 10), nil, notepad.DocumentDelete)
	call(t, ctx, uid, "DELETE", "/content/notepad/folder/"+strconv.FormatInt(folder2, 10), strconv.FormatInt(folder2, 10), nil, notepad.FolderDelete)
	call(t, ctx, uid, "DELETE", "/content/notepad/folder/"+strconv.FormatInt(folderID, 10), strconv.FormatInt(folderID, 10), nil, notepad.FolderDelete)
}

func TestContentReviewDomain(t *testing.T) {
	ctx := tests.New(t).Context()
	uid := testUserID(t, ctx)

	reviewID := snowflake.Next()
	now := time.Now().Unix()
	extra := `{"title":"测试审核","content":"正文","applicant":"张三"}`
	if err := db.Table("sys_review").Insert(ctx, db.Values{
		"id": reviewID, "reviewable_type": "comment", "reviewable_id": snowflake.Next(),
		"status": 0, "extra_data": extra, "flow_type": "simple",
		"created_by": uid, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("sys_review_archive").Insert(ctx, db.Values{
		"id": reviewID, "reviewable_type": "comment",
		"status": 0, "extra_data": extra, "flow_type": "simple",
		"created_by": uid, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}

	call(t, ctx, uid, "GET", "/content/review/manage", "", nil, review.ManageIndex)
	call(t, ctx, uid, "GET", "/content/review/manage/types", "", nil, review.ManageTypes)
	call(t, ctx, uid, "GET", "/content/review/manage/statistics", "", nil, review.ManageStatistics)
	call(t, ctx, uid, "GET", "/content/review/manage/"+strconv.FormatInt(reviewID, 10), strconv.FormatInt(reviewID, 10), nil, review.ManageDetail)
	call(t, ctx, uid, "GET", "/content/review/manage/"+strconv.FormatInt(reviewID, 10)+"/flow-progress", strconv.FormatInt(reviewID, 10), nil, review.ManageFlowProgress)
	call(t, ctx, uid, "GET", "/content/review/record", "", nil, review.RecordIndex)
	call(t, ctx, uid, "GET", "/content/review/record/types", "", nil, review.RecordTypes)

	call(t, ctx, uid, "POST", "/content/review/manage/"+strconv.FormatInt(reviewID, 10)+"/approve", strconv.FormatInt(reviewID, 10),
		map[string]any{"reason": "ok"}, review.ManageApprove)

	call(t, ctx, uid, "GET", "/content/review/manage/archive", "", nil, review.ManageArchive)
	call(t, ctx, uid, "GET", "/content/review/manage/archive/"+strconv.FormatInt(reviewID, 10), strconv.FormatInt(reviewID, 10), nil, review.ManageArchiveDetail)
	call(t, ctx, uid, "GET", "/content/review/manage/"+strconv.FormatInt(reviewID, 10), strconv.FormatInt(reviewID, 10), nil, review.ManageDetail)
	call(t, ctx, uid, "GET", "/content/review/record/archive", "", nil, review.RecordArchive)
	call(t, ctx, uid, "GET", "/content/review/record/"+strconv.FormatInt(reviewID, 10), strconv.FormatInt(reviewID, 10), nil, review.RecordDetail)
	call(t, ctx, uid, "GET", "/content/review/record/archive/"+strconv.FormatInt(reviewID, 10), strconv.FormatInt(reviewID, 10), nil, review.RecordArchiveDetail)
	logItems := dataMap(t, call(t, ctx, uid, "GET", "/content/review/log", "", nil, review.LogIndex))["items"].([]any)
	if len(logItems) == 0 {
		t.Fatal("expected review log from approve")
	}
	logID := mustID(t, logItems[0].(map[string]any)["id"])
	call(t, ctx, uid, "DELETE", "/content/review/log", "", map[string]any{"ids": []any{logID}}, review.LogDestroy)
	call(t, ctx, uid, "POST", "/content/review/log/clean", "", map[string]any{"days": 1}, review.LogClean)

	seedReview := func() int64 {
		id := snowflake.Next()
		stamp := time.Now().Unix()
		if err := db.Table("sys_review").Insert(ctx, db.Values{
			"id": id, "reviewable_type": "comment", "reviewable_id": snowflake.Next(),
			"status": 0, "extra_data": extra, "flow_type": "simple",
			"created_by": uid, "created_at": stamp, "updated_at": stamp,
		}); err != nil {
			t.Fatal(err)
		}
		if err := db.Table("sys_review_archive").Insert(ctx, db.Values{
			"id": id, "reviewable_type": "comment", "status": 0,
			"extra_data": extra, "flow_type": "simple",
			"created_by": uid, "created_at": stamp, "updated_at": stamp,
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}

	rejectID := seedReview()
	call(t, ctx, uid, "POST", "/content/review/manage/"+strconv.FormatInt(rejectID, 10)+"/reject",
		strconv.FormatInt(rejectID, 10), map[string]any{"reason": "不符合规范"}, review.ManageReject)
	cancelID := seedReview()
	call(t, ctx, uid, "POST", "/content/review/manage/"+strconv.FormatInt(cancelID, 10)+"/cancel",
		strconv.FormatInt(cancelID, 10), map[string]any{"reason": "撤回"}, review.ManageCancel)
	batchApproveID := seedReview()
	call(t, ctx, uid, "POST", "/content/review/manage/batch-approve", "",
		map[string]any{"ids": []any{batchApproveID}}, review.ManageBatchApprove)
	batchRejectID := seedReview()
	call(t, ctx, uid, "POST", "/content/review/manage/batch-reject", "",
		map[string]any{"ids": []any{batchRejectID}, "reason": "批量拒绝"}, review.ManageBatchReject)
	call(t, ctx, uid, "GET", "/content/review/record?IN_status=1,2,3", "", nil, review.RecordIndex)
}

func mustID(t *testing.T, raw any) int64 {
	t.Helper()
	switch typed := raw.(type) {
	case string:
		id, err := strconv.ParseInt(typed, 10, 64)
		if err != nil {
			t.Fatalf("bad id %q: %v", typed, err)
		}
		return id
	case float64:
		return int64(typed)
	default:
		t.Fatalf("unexpected id %v", raw)
	}
	return 0
}

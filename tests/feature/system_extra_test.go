package feature_test

import (
	"encoding/json"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/tests"
	"strconv"
	"testing"
)

// TestRecycleBinAndRule covers the recycle restore pipeline and the
// permission/rule catalog endpoints.
func TestRecycleBinAndRule(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	if _, ok := okData(t, auth.Get("/adminapi/system/rule-cate").AssertOK()).([]any); !ok {
		t.Fatal("rule-cate should be a list")
	}

	if _, ok := okData(t, auth.Get("/adminapi/system/rule").AssertOK()).([]any); !ok {
		t.Fatal("rule list should be an array")
	}

	okData(t, auth.PostJSON("/adminapi/system/rule/refresh", map[string]any{}))

	// Seed a recycle-bin entry whose snapshot restores a sys_notice row.
	noticeID := snowflake.Next()
	now := systemNow()
	snapshot, _ := json.Marshal(map[string]any{
		"id": noticeID, "title": "restored notice", "content": "hello",
		"type": "notice", "enabled": 1, "created_at": now, "updated_at": now,
	})
	recycleID := snowflake.Next()
	if err := db.Table("sys_recycle_bin").Insert(client.Context(), db.Values{
		"id": recycleID, "original_id": noticeID, "data": string(snapshot),
		"table_name": "sys_notice", "enabled": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert recycle row: %v", err)
	}

	list := object(t, okData(t, auth.Get("/adminapi/system/recycle?limit=50").AssertOK()))
	if _, ok := list["items"]; !ok {
		t.Fatalf("recycle list missing items: %v", list)
	}

	show := object(t, okData(t, auth.Get("/adminapi/system/recycle/"+strconv.FormatInt(recycleID, 10)).AssertOK()))
	if show["table_name"] != "sys_notice" {
		t.Fatalf("recycle show mismatch: %v", show)
	}

	okData(t, auth.PutJSON("/adminapi/system/recycle/"+strconv.FormatInt(recycleID, 10)+"/restore", map[string]any{}))

	exists, err := db.Table("sys_notice").WhereEq("id", noticeID).Exists(client.Context())
	if err != nil || !exists {
		t.Fatalf("restored notice missing: exists=%v err=%v", exists, err)
	}

	// Batch restore of an empty list must fail cleanly.
	failEnvelope(t, auth.PutJSON("/adminapi/system/recycle/restore", map[string]any{"ids": []any{}}), "请选择要恢复的回收站记录")
}

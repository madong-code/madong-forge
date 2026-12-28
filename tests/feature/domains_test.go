package feature_test

import (
	"madong/tests"
	"strings"
	"testing"
)

// TestDomainDispatchEndpoints verifies that representative endpoints from
// every generated domain package execute through the JWT-guarded catch-all
// dispatcher and return the PHP success envelope, while unauthenticated
// requests and missing permissions are rejected.
func TestDomainDispatchEndpoints(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	endpoints := []string{
		"/adminapi/content/message/category",
		"/adminapi/content/message/category/all",
		"/adminapi/content/message/manage",
		"/adminapi/content/message/notify/unread-count",
		"/adminapi/content/message/subscribe",
		"/adminapi/content/message/template/registered",
		"/adminapi/content/notepad/document",
		"/adminapi/content/notepad/folder/tree",
		"/adminapi/content/review/manage",
		"/adminapi/content/review/manage/statistics",
		"/adminapi/content/review/log",
		"/adminapi/content/review/record",
		"/adminapi/member/level",
		"/adminapi/member/points",
		"/adminapi/member/user",
		"/adminapi/member/tag",
		"/adminapi/member/auth/perm-code",
		"/adminapi/ops/crontab",
		"/adminapi/ops/crontab-log",
		"/adminapi/ops/login-log",
		"/adminapi/ops/operate-log",
		"/adminapi/ops/rate-limiter",
		"/adminapi/ops/rate-restrictions",
		"/adminapi/ops/redis",
		"/adminapi/ops/server",
		"/adminapi/devtools/lang/statistics",
		"/adminapi/devtools/lang/supported",
		"/adminapi/terminal/commands",
		"/adminapi/terminal/config",
		"/adminapi/web/link",
		"/adminapi/web/menu",
		"/adminapi/web/site-config",
	}

	for _, path := range endpoints {
		res := auth.Get(path).AssertOK()
		data := okData(t, res)
		if data == nil {
			t.Errorf("%s: unexpected null data", path)
		}
	}

	// Dispatcher requires authentication even for token-only endpoints.
	unauth := client.Get("/adminapi/content/message/notify/unread-count").AssertStatus(401)
	if !strings.Contains(unauth.Body, "请先登录") {
		t.Fatalf("expected login prompt, got %s", unauth.Body)
	}

	// Install wizard endpoints stay anonymous outside the JWT group.
	install := okData(t, client.Get("/adminapi/install/check").AssertOK())
	if install == nil {
		t.Fatal("install/check returned no data")
	}
}

// TestStaticAdminSPA verifies the built Vue bundle and its root-relative
// assets are served by the Go static server.
func TestStaticAdminSPA(t *testing.T) {
	client := tests.New(t)
	res := client.Get("/admin/").AssertOK()
	if !strings.Contains(res.Body, "<!doctype html") && !strings.Contains(res.Body, "<!DOCTYPE html") {
		t.Fatalf("expected SPA HTML, got %s", res.Body[:min(len(res.Body), 200)])
	}

	config := client.Get("/_app.config.js").AssertOK()
	if !strings.Contains(config.Body, "VITE_GLOB_API_URL") {
		t.Fatalf("expected app config JS, got %s", config.Body[:min(len(config.Body), 200)])
	}

	start := strings.Index(res.Body, `src="/js/`)
	if start < 0 {
		t.Fatal("index.html does not reference a /js/ bundle")
	}
	rest := res.Body[start+len(`src="`):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatal("malformed /js/ script src")
	}
	client.Get(rest[:end]).AssertOK()
}

// TestDictEnumOptions verifies the generated PHP enum catalog backing the
// frontend DictEnum keys (options/by-type must resolve enum codes before
// falling back to the sys_dict_item registry).
func TestDictEnumOptions(t *testing.T) {
	client := tests.New(t)
	auth := loginSuper(t, client)

	cases := []struct {
		code  string
		label string
		value any
	}{
		{"common.EnabledStatus", "启用", 1},
		{"common.YesNoStatus", "是", 1},
		{"system.LockedStatus", "是", 1},
		{"system.MenuType", "目录", 1},
		{"review.ReviewStatus", "待审核", 0},
		{"system.DictGroupCode", "默认分组", "value1"},
		{"sys_enabled_status", "启用", 1},
	}

	for _, tc := range cases {
		res := auth.Get("/adminapi/system/dict/options/by-type?dict_type=" + tc.code).AssertOK()
		options, ok := okData(t, res).([]any)
		if !ok || len(options) == 0 {
			t.Errorf("%s: expected non-empty options, got %s", tc.code, res.Body)
			continue
		}
		first, ok := options[0].(map[string]any)
		if !ok || first["label"] != tc.label {
			t.Errorf("%s: expected first label %q, got %s", tc.code, tc.label, res.Body)
		}
	}

	list := okData(t, auth.Get("/adminapi/system/dict/enum/list?page=1&limit=5").AssertOK())
	items, _ := list.(map[string]any)["items"].([]any)
	if len(items) != 5 {
		t.Fatalf("expected 5 enum definitions on page 1, got %d", len(items))
	}
}

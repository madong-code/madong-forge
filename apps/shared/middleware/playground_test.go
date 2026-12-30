package middleware

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/web"
	appconfig "madong/config"
	"madong/core/foundation/jwt"
)

func playgroundRequest(method, target string, uid string, accept string) *web.Request {
	parsed, _ := url.Parse(target)
	req := &http.Request{Method: method, URL: parsed, Header: http.Header{}}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	r := &web.Request{Request: req}
	if uid != "" {
		r = r.WithContext(jwt.WithClaims(r.Context(), &jwt.Claims{ID: uid}))
	}
	return r
}

func loadPlaygroundConfig(t *testing.T, enabled bool) *appconfig.PlaygroundConfig {
	t.Helper()
	t.Setenv("PLAYGROUND_ENABLE", "")
	t.Setenv("MADONG_PLAYGROUND_ENABLE", "")
	if enabled {
		t.Setenv("PLAYGROUND_ENABLE", "true")
	}
	cfg := appconfig.LoadFrom(t.TempDir())
	return &cfg.Playground
}

func TestPlaygroundDisabledPassesThrough(t *testing.T) {
	cfg := loadPlaygroundConfig(t, false)
	if cfg.Enabled() {
		t.Fatal("playground must be off by default")
	}
	next := func(r *web.Request) *web.Response {
		return web.Text("ok")
	}
	for _, tc := range []struct {
		method, path, uid string
	}{
		{"POST", "/adminapi/system/config", "2"},
		{"DELETE", "/adminapi/system/admin/1", "2"},
		{"GET", "/adminapi/terminal", "2"},
	} {
		res := (Playground{}).Handle(playgroundRequest(tc.method, tc.path, tc.uid, ""), next)
		if string(res.Body) != "ok" {
			t.Errorf("disabled playground blocked %s %s", tc.method, tc.path)
		}
	}
}

func TestPlaygroundBlocksMutationsAndSensitiveGets(t *testing.T) {
	cfg := loadPlaygroundConfig(t, true)
	blocked := []struct{ method, path string }{
		{"POST", "/adminapi/system/config"},
		{"PUT", "/adminapi/system/config/basic/value"},
		{"DELETE", "/adminapi/system/dict/1"},
		{"POST", "/adminapi/system/menu"},
		{"DELETE", "/adminapi/system/admin/5"},
		{"DELETE", "/adminapi/system/admin"},
		{"DELETE", "/adminapi/system/role/2"},
		{"DELETE", "/adminapi/system/dept/2"},
		{"DELETE", "/adminapi/system/post/2"},
		{"POST", "/adminapi/ops/crontab"},
		{"PUT", "/adminapi/ops/rate-limiter/1"},
		{"POST", "/adminapi/plugin/batch-install"},
		{"GET", "/adminapi/plugin/ai/install"},
		{"GET", "/adminapi/plugin/ai/uninstall"},
		{"GET", "/adminapi/plugin/ai/dependencies/install"},
		{"GET", "/adminapi/terminal"},
		{"POST", "/adminapi/terminal/execute"},
		{"POST", "/adminapi/ai/provider/create"},
		{"DELETE", "/adminapi/ai/knowledge/base/delete"},
		{"POST", "/adminapi/ai/flow/delete"},
	}
	for _, tc := range blocked {
		path := tc.path
		if tc.method == "GET" && strings.HasPrefix(path, "/adminapi/terminal") {
			path += "?command=check.go&uuid=u1"
		}
		res := (Playground{}).Handle(playgroundRequest(tc.method, path, "2", ""), func(*web.Request) *web.Response {
			t.Fatalf("blocked request reached handler: %s %s", tc.method, tc.path)
			return nil
		})
		if res == nil || !strings.Contains(string(res.Body), "演示环境,不支持当前操作") {
			t.Errorf("expected playground rejection for %s %s, got %v", tc.method, tc.path, res)
		}
	}

	allowed := []struct{ method, path string }{
		{"GET", "/adminapi/system/config/items"},
		{"GET", "/adminapi/system/menu"},
		{"POST", "/adminapi/system/admin"},
		{"PUT", "/adminapi/system/admin/5"},
		{"POST", "/adminapi/content/notepad/document"},
		{"GET", "/adminapi/plugin/ai/detail"},
		{"POST", "/adminapi/system/role"},
		{"PUT", "/adminapi/system/role/2"},
		{"PUT", "/adminapi/system/dept/2"},
		{"PUT", "/adminapi/system/post/2"},
	}
	for _, tc := range allowed {
		reached := false
		(Playground{}).Handle(playgroundRequest(tc.method, tc.path, "2", ""), func(*web.Request) *web.Response {
			reached = true
			return web.Text("ok")
		})
		if !reached {
			t.Errorf("allowed request was blocked: %s %s", tc.method, tc.path)
		}
	}
	_ = cfg
}

func TestPlaygroundBypassUsersAndAnonymousPassThrough(t *testing.T) {
	loadPlaygroundConfig(t, true)

	reached := false
	(Playground{}).Handle(playgroundRequest("POST", "/adminapi/system/config", "1", ""), func(*web.Request) *web.Response {
		reached = true
		return web.Text("ok")
	})
	if !reached {
		t.Fatal("bypass uid 1 must not be blocked")
	}

	// Anonymous requests fall through so JWTAuth keeps returning 401.
	reached = false
	(Playground{}).Handle(playgroundRequest("POST", "/adminapi/system/config", "", ""), func(*web.Request) *web.Response {
		reached = true
		return web.Text("ok")
	})
	if !reached {
		t.Fatal("anonymous request must fall through to JWTAuth")
	}
}

func TestPlaygroundSSEBlockReturnsErrorFrame(t *testing.T) {
	loadPlaygroundConfig(t, true)

	res := (Playground{}).Handle(playgroundRequest("GET", "/adminapi/terminal?command=check.go&uuid=task_9", "2", ""), func(*web.Request) *web.Response {
		t.Fatal("blocked SSE request reached handler")
		return nil
	})
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	body := string(res.Body)
	for _, want := range []string{"event: error", `"status":"error"`, "演示环境,不支持当前操作", `"uuid":"task_9"`} {
		if !strings.Contains(body, want) {
			t.Errorf("SSE frame missing %q:\n%s", want, body)
		}
	}

	// Accept: text/event-stream also selects the SSE error frame.
	res = (Playground{}).Handle(playgroundRequest("POST", "/adminapi/plugin/batch-install", "2", "text/event-stream"), func(*web.Request) *web.Response {
		t.Fatal("blocked SSE request reached handler")
		return nil
	})
	if !strings.Contains(string(res.Body), "event: error") {
		t.Fatalf("expected SSE frame from Accept header, got %s", res.Body)
	}
}

func TestPlaygroundRestrictedMatching(t *testing.T) {
	cfg := loadPlaygroundConfig(t, true)
	cases := []struct {
		method, path string
		want         bool
	}{
		{"POST", "/adminapi/system/config", true},
		{"PUT", "/adminapi/system/config/basic/value", true},
		{"GET", "/adminapi/system/config/items", false},
		{"DELETE", "/adminapi/system/admin/9", true},
		{"POST", "/adminapi/system/admin", false},
		{"GET", "/adminapi/plugin/ai/install", true},
		{"GET", "/adminapi/plugin/ai/detail", false},
		{"GET", "/adminapi/terminal", true},
		{"GET", "/adminapi/ops/crontab", false},
		{"POST", "/adminapi/ops/crontab/1/execute", true},
	}
	for _, tc := range cases {
		if got := playgroundRestricted(cfg, tc.path, tc.method); got != tc.want {
			t.Errorf("playgroundRestricted(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

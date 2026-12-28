package middleware

import (
	"encoding/json"
	"go.laravel.com/web"
	corelang "madong/core/lang"
	"net/http"
	"testing"
)

func TestLangLocalizesEnvelopeMessages(t *testing.T) {
	wantLocale := "en"
	next := func(r *web.Request) *web.Response {
		if got := corelang.LocaleFromContext(r.Context()); got != wantLocale {
			t.Errorf("context locale = %q, want %q", got, wantLocale)
		}
		return web.JSON(map[string]any{"code": 0, "msg": "操作成功", "data": map[string]any{"ok": true}})
	}

	req := &web.Request{Request: &http.Request{Header: http.Header{"Accept-Language": []string{"en-US,en;q=0.9"}}}}
	res := (Lang{}).Handle(req, next)
	var got map[string]any
	if err := json.Unmarshal(res.Body, &got); err != nil {
		t.Fatalf("decode localized response: %v", err)
	}
	if got["msg"] != "Success" {
		t.Fatalf("localized msg = %v, want Success", got["msg"])
	}
	if got["code"] != float64(0) {
		t.Fatalf("code changed = %v", got["code"])
	}

	wantLocale = "zh_CN"
	zhReq := &web.Request{Request: &http.Request{Header: http.Header{"Accept-Language": []string{"zh-CN"}}}}
	zhRes := (Lang{}).Handle(zhReq, next)
	var zhGot map[string]any
	if err := json.Unmarshal(zhRes.Body, &zhGot); err != nil {
		t.Fatalf("decode default locale response: %v", err)
	}
	if zhGot["msg"] != "操作成功" || zhGot["code"] != float64(0) {
		t.Fatalf("default locale response changed: %s", zhRes.Body)
	}
}

func TestLangLocalizesHandlerLiterals(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{"账号或密码错误，请重新输入!", "Incorrect account or password, please try again!"},
		{"创建成功", "Created successfully"},
		{"请先登录", "Please log in first"},
		{"调整积分失败: db busy", "Failed to adjust points: db busy"},
		{"插件不存在：demo", "Plugin does not exist: demo"},
		{"参数错误", "Bad Request"},
		{"环境检查失败: redis down", "Environment check failed: redis down"},
	}
	enReq := &web.Request{Request: &http.Request{Header: http.Header{"Accept-Language": []string{"en"}}}}
	for _, tc := range cases {
		res := (Lang{}).Handle(enReq, func(*web.Request) *web.Response {
			return web.JSON(map[string]any{"code": -1, "msg": tc.msg})
		})
		var got map[string]any
		if err := json.Unmarshal(res.Body, &got); err != nil {
			t.Fatalf("decode %q: %v", tc.msg, err)
		}
		if got["msg"] != tc.want {
			t.Errorf("LocalizeMessage(%q) = %v, want %q", tc.msg, got["msg"], tc.want)
		}
	}
}

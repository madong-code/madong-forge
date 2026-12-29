package communication

import (
	"context"
	"strings"
	"testing"
)

func TestSourceMatcherMatches(t *testing.T) {
	cases := []struct {
		wanted string
		actual string
		expect bool
	}{
		{"", "system", true},
		{"*", "anything", true},
		{"plugin:*", "plugin:workbench", true},
		{"plugin:*", "system", false},
		{"plugin:foo.*", "plugin:foo.bar", true},
		{"plugin:foo.*", "plugin:foo", false},
		{"user", "user", true},
		{"user", "system", false},
	}
	for _, tc := range cases {
		if got := SourceMatcherMatches(tc.wanted, tc.actual); got != tc.expect {
			t.Errorf("SourceMatcherMatches(%q, %q) = %v, want %v", tc.wanted, tc.actual, got, tc.expect)
		}
	}
}

func TestRenderEmailEscapesAndAllowsRawVars(t *testing.T) {
	rendered, err := Render(context.Background(), ChannelEmail, nil, map[string]any{
		"name":     `<b>x</b>`,
		"raw_html": `<b>ok</b>`,
	}, map[string]any{
		"source":   "inline",
		"template": `Hello {name} / {raw_html} / {missing}`,
		"subject":  "Hi {name}",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rendered["content"] != `Hello &lt;b&gt;x&lt;/b&gt; / <b>ok</b> / {missing}` {
		t.Errorf("unexpected content: %q", rendered["content"])
	}
	// Subject goes through the same HTML escaper, while raw_ vars stay verbatim.
	if rendered["subject"] != "Hi &lt;b&gt;x&lt;/b&gt;" {
		t.Errorf("unexpected subject: %q", rendered["subject"])
	}
}

func TestRenderRawPrefixedVariableIsInsertedVerbatim(t *testing.T) {
	rendered, err := Render(context.Background(), ChannelEmail, nil, map[string]any{
		"raw_tips": "<p>tips</p>",
	}, map[string]any{
		"source":   "inline",
		"template": "body {raw_tips}",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rendered["content"] != "body <p>tips</p>" {
		t.Errorf("unexpected content: %q", rendered["content"])
	}
}

func TestRenderSystemSanitizesContent(t *testing.T) {
	rendered, err := Render(context.Background(), ChannelSystem, nil, map[string]any{"code": "123"},
		map[string]any{
			"source":   "inline",
			"title":    "验证码 {code}",
			"template": `<p onclick="x()">hi {code}<script>alert(1)</script><a href="javascript:alert(1)">bad</a><a href="https://ok.example">ok</a><span style="color:red">s</span></p>`,
			"url":      "/detail/{code}",
		})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rendered["title"] != "验证码 123" {
		t.Errorf("title = %q", rendered["title"])
	}
	content := rendered["content"].(string)
	for _, forbidden := range []string{"script", "onclick", "javascript:", "style="} {
		if strings.Contains(strings.ToLower(content), forbidden) {
			t.Errorf("sanitized content still contains %q: %s", forbidden, content)
		}
	}
	if !strings.Contains(content, `<a href="https://ok.example">ok</a>`) {
		t.Errorf("safe link lost: %s", content)
	}
	// The inline provider only fills content/title for system templates (the
	// PHP InlineTemplateProvider behaves the same), so optional URL fields
	// stay nil rather than being taken from the preview options.
	if rendered["url"] != nil || rendered["button_template"] != nil || rendered["uni_url"] != nil {
		t.Errorf("optional fields should stay nil: %v", rendered)
	}
}

func TestRenderSMSCarriesBareGatewayVars(t *testing.T) {
	rendered, err := Render(context.Background(), ChannelSMS, nil, map[string]any{
		"code":  "654321",
		"{min}": 5,
	}, map[string]any{
		"source":   "inline",
		"template": "100001",
		"gateway":  "dypns",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rendered["template_id"] != "100001" {
		t.Errorf("template_id = %v", rendered["template_id"])
	}
	data, _ := rendered["data"].(map[string]any)
	if data["code"] != "654321" || data["min"] != "5" {
		t.Errorf("unexpected data: %v", data)
	}
	if rendered["gateway"] != "dypns" {
		t.Errorf("gateway = %v", rendered["gateway"])
	}
}

func TestRenderWebhookPayloadPathsAndLiteralDots(t *testing.T) {
	payload := `{"event":"{event}","nested":{"code":"{code}"},"a\\.b":"literal","list":["{code}"]}`
	rendered, err := Render(context.Background(), ChannelWebhook, nil, map[string]any{
		"event": "order.paid", "code": "42",
	}, map[string]any{
		"source":           "inline",
		"payload_template": payload,
		"url":              "https://hook.example/cb",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rendered["url"] != "https://hook.example/cb" {
		t.Errorf("url = %v", rendered["url"])
	}
	body, ok := rendered["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload is %T", rendered["payload"])
	}
	if body["event"] != "order.paid" {
		t.Errorf("event = %v", body["event"])
	}
	nested, _ := body["nested"].(map[string]any)
	if nested["code"] != "42" {
		t.Errorf("nested.code = %v", nested["code"])
	}
	if _, exists := body["a.b"]; !exists {
		t.Errorf("literal dot key missing: %v", body)
	}
	list, _ := body["list"].([]any)
	if len(list) != 1 || list[0] != "42" {
		t.Errorf("list = %v", list)
	}
}

func TestRenderExplicitMissingTemplateErrors(t *testing.T) {
	code := "definitely-missing-template"
	if _, err := Render(context.Background(), ChannelSystem, &code, nil, map[string]any{}); err == nil {
		t.Fatal("expected an error for a missing explicit template")
	}
	if out, err := Render(context.Background(), ChannelSystem, nil, nil, map[string]any{}); err != nil || out != nil {
		t.Fatalf("non-explicit render should yield (nil, nil), got (%v, %v)", out, err)
	}
}

func TestRenderFrameworkEventTemplate(t *testing.T) {
	code := "register"
	rendered, err := Render(context.Background(), ChannelEmail, &code, map[string]any{
		"nickname": "小明", "site_name": "Demo", "code": "778899", "year": "2026",
	}, map[string]any{"source": "system"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(rendered["content"].(string), "778899") {
		t.Errorf("content missing code: %s", rendered["content"])
	}
}

func TestRenderDypnsEventTemplateRequiresGateway(t *testing.T) {
	code := "dypns.sms.login"
	// dypns templates only match when the gateway context is dypns.
	if _, found := Resolve(context.Background(), ChannelSMS, &code, map[string]any{"source": "system"}); found {
		t.Fatal("dypns template must not resolve without gateway=dypns")
	}
	resolved, found := Resolve(context.Background(), ChannelSMS, &code, map[string]any{"source": "system", "gateway": "dypns"})
	if !found || resolved == nil || stringValue(resolved.TemplateID) != "100001" {
		t.Fatalf("expected dypns template 100001, got %+v", resolved)
	}
}

func TestOperatorTemplateLookup(t *testing.T) {
	if GatewayFirstTemplateID("aliyun") != "10001" {
		t.Errorf("aliyun first template = %q", GatewayFirstTemplateID("aliyun"))
	}
	if GatewayFirstTemplateID("tencent") != "" {
		t.Errorf("tencent first template = %q", GatewayFirstTemplateID("tencent"))
	}
	if len(OperatorTemplateCodes()) != 5 {
		t.Errorf("operator codes = %v", OperatorTemplateCodes())
	}
	if !HasOperatorTemplate("dypns", "100003") || HasOperatorTemplate("aliyun", "100003") {
		t.Error("HasOperatorTemplate mismatch")
	}
}

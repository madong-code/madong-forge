package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"madong/config"
)

type echoIn struct {
	Text string `json:"text" jsonschema:"text to echo"`
}

type echoOut struct {
	Text string `json:"text"`
}

type whoamiOut struct {
	OK bool `json:"ok"`
}

func boolPtr(v bool) *bool { return &v }

func parseRPC(raw []byte) map[string]any {
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "data: ") {
			raw = []byte(strings.TrimPrefix(line, "data: "))
			break
		}
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	return body
}

func testConfig() config.MCPConfig {
	cfg := config.Get().MCP
	cfg.Auth.AllowAnonymous = boolPtr(false)
	return cfg
}

func TestRegisterCatalogAndAuthorization(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	Register[echoIn, echoOut](ToolSpec{
		Name: "echo", Title: "Echo", Description: "echo text", Permission: "mcp:echo", Source: "app:test", ReadOnly: true,
	}, func(_ context.Context, _ *CallToolRequest, in echoIn) (*CallToolResult, echoOut, error) {
		return nil, echoOut{Text: in.Text}, nil
	})

	catalog := Catalog()
	if len(catalog) != 1 || catalog[0].Name != "echo" || catalog[0].Source != "app:test" {
		t.Fatalf("catalog = %+v", catalog)
	}

	anon := context.Background()
	if err := DefaultAuthorizer()(anon, ""); err != nil {
		t.Fatalf("anonymous should access public tool: %v", err)
	}
	if err := DefaultAuthorizer()(anon, "mcp:echo"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("anonymous must be denied mcp:echo, got %v", err)
	}
	if err := DefaultAuthorizer()(WithUser(anon, User{Name: "dev", Permissions: []string{"*"}}), "mcp:echo"); err != nil {
		t.Fatalf("wildcard identity denied: %v", err)
	}
	if err := DefaultAuthorizer()(WithUser(anon, User{Name: "u", Permissions: []string{"mcp:echo"}}), "mcp:echo"); err != nil {
		t.Fatalf("matching permission denied: %v", err)
	}
	if err := DefaultAuthorizer()(WithUser(anon, User{Name: "u"}), "login"); err != nil {
		t.Fatalf("authenticated user denied login tool: %v", err)
	}
}

func TestHTTPStreamableProtocolAndVisibility(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	Register[echoIn, echoOut](ToolSpec{
		Name: "echo", Title: "Echo", Description: "echo text", Permission: "mcp:echo", Source: "app:test", ReadOnly: true,
	}, func(_ context.Context, _ *CallToolRequest, in echoIn) (*CallToolResult, echoOut, error) {
		return nil, echoOut{Text: in.Text}, nil
	})
	Register[struct{}, whoamiOut](ToolSpec{
		Name: "whoami", Title: "Who Am I", Permission: "", Source: "app:test", ReadOnly: true,
	}, func(ctx context.Context, _ *CallToolRequest, _ struct{}) (*CallToolResult, whoamiOut, error) {
		_, ok := UserFrom(ctx)
		return nil, whoamiOut{OK: ok}, nil
	})

	cfg := testConfig()
	cfg.Auth.APIKeys = map[string]config.MCPAPIKeyIdentity{
		"dev-key": {Name: "dev", Permissions: []string{"*"}},
		"ro-key":  {Name: "ro"},
	}
	h := Handler(cfg, DefaultAuthorizer(), ConfiguredAPIKeyVerifier(cfg), nil)
	srv := httptest.NewServer(h)
	defer srv.Close()

	post := func(apiKey, payload string) (*http.Response, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if apiKey != "" {
			req.Header.Set("X-Mcp-Api-Key", apiKey)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp, parseRPC(raw)
	}

	if resp, body := post("", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous with allow_anonymous=false: status=%d body=%v", resp.StatusCode, body)
	}
	if resp, body := post("bad-key", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid key: status=%d body=%v", resp.StatusCode, body)
	}

	postSession := func(apiKey, session, payload string) (*http.Response, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("X-Mcp-Api-Key", apiKey)
		req.Header.Set("Mcp-Session-Id", session)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp, parseRPC(raw)
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	resp, body := post("ro-key", initBody)
	if resp.StatusCode != http.StatusOK || body["error"] != nil {
		t.Fatalf("initialize failed: status=%d body=%v", resp.StatusCode, body)
	}
	sessionID := resp.Header.Get("Mcp-Session-Id")

	listTools := func(apiKey, session string) []string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL, bytes.NewBufferString(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("X-Mcp-Api-Key", apiKey)
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		body := parseRPC(raw)
		result, _ := body["result"].(map[string]any)
		tools, _ := result["tools"].([]any)
		var names []string
		for _, item := range tools {
			if tool, ok := item.(map[string]any); ok {
				if name, ok := tool["name"].(string); ok {
					names = append(names, name)
				}
			}
		}
		return names
	}

	if names := listTools("ro-key", sessionID); len(names) != 1 || names[0] != "whoami" {
		t.Fatalf("ro-key visible tools = %v, want [whoami]", names)
	}
	devInit, _ := post("dev-key", initBody)
	devSession := devInit.Header.Get("Mcp-Session-Id")
	if names := listTools("dev-key", devSession); len(names) != 2 {
		t.Fatalf("dev-key visible tools = %v, want both", names)
	}

	_, _ = postSession("dev-key", devSession, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	resp, body = postSession("dev-key", devSession, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hello"}}}`)
	if resp.StatusCode != http.StatusOK || body["error"] != nil {
		t.Fatalf("tools/call failed: status=%d body=%v", resp.StatusCode, body)
	}
	result, _ := body["result"].(map[string]any)
	if result["isError"] == true {
		t.Fatalf("echo tool reported error: %v", result)
	}
	structured, _ := result["structuredContent"].(map[string]any)
	if structured["text"] != "hello" {
		t.Fatalf("echo structuredContent = %v", structured)
	}

	// Tools disabled by config are not advertised.
	cfg.Tools = map[string]bool{"echo": false}
	h2 := Handler(cfg, DefaultAuthorizer(), ConfiguredAPIKeyVerifier(cfg), nil)
	srv2 := httptest.NewServer(h2)
	defer srv2.Close()
	post2 := func(payload, session string) (string, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv2.URL, bytes.NewBufferString(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("X-Mcp-Api-Key", "dev-key")
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		return r.Header.Get("Mcp-Session-Id"), string(raw)
	}
	session2, _ := post2(initBody, "")
	_, raw := post2(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, session2)
	if strings.Contains(raw, `"echo"`) || !strings.Contains(raw, `"whoami"`) {
		t.Fatalf("disabled tool leak: %s", raw)
	}
}

func TestInvokeUsesInferredSchemaAndAuthorizer(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	Register[echoIn, echoOut](ToolSpec{
		Name: "echo", Title: "Echo", Description: "echo text", Permission: "mcp:echo", Source: "plugin:demo", ReadOnly: true,
	}, func(_ context.Context, _ *CallToolRequest, in echoIn) (*CallToolResult, echoOut, error) {
		return nil, echoOut{Text: in.Text}, nil
	})
	catalog := Catalog()
	if len(catalog) != 1 || catalog[0].InputSchema == nil {
		t.Fatalf("inferred input schema missing: %+v", catalog)
	}
	if raw, ok := catalog[0].InputSchema.(json.RawMessage); !ok || !strings.Contains(string(raw), `"text"`) {
		t.Fatalf("unexpected input schema: %v", catalog[0].InputSchema)
	}
	deny := func(_ context.Context, permission string) error {
		if permission == "mcp:echo" {
			return ErrForbidden
		}
		return nil
	}
	if _, err := Invoke(context.Background(), "echo", map[string]any{"text": "hi"}, deny); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	out, err := Invoke(context.Background(), "echo", map[string]any{"text": "hi"}, func(context.Context, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := out.(echoOut); !ok || got.Text != "hi" {
		t.Fatalf("Invoke output = %#v", out)
	}
}

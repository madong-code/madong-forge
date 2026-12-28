package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"madong/tests"
)

const mcpDevKey = "dev-editor-key-local"

func mcpRPC(t *testing.T, client *laraveltest.Client, apiKey, bearer, session, payload string) (int, string, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if apiKey != "" {
		req.Header.Set("X-Mcp-Api-Key", apiKey)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	res := client.Do(req)
	return res.Status, res.Header.Get("Mcp-Session-Id"), parseMCPBody(t, res.Body)
}

func parseMCPBody(t *testing.T, raw string) map[string]any {
	t.Helper()
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "data: ") {
			raw = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	return body
}

func mcpInitSession(t *testing.T, client *laraveltest.Client, apiKey, bearer string) string {
	t.Helper()
	status, session, body := mcpRPC(t, client, apiKey, bearer, "",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if status != http.StatusOK || body["error"] != nil {
		t.Fatalf("initialize failed: status=%d body=%v", status, body)
	}
	return session
}

func mcpToolNames(t *testing.T, client *laraveltest.Client, apiKey, bearer, session string) map[string]string {
	t.Helper()
	status, _, body := mcpRPC(t, client, apiKey, bearer, session, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if status != http.StatusOK || body["error"] != nil {
		t.Fatalf("tools/list failed: status=%d body=%v", status, body)
	}
	result, _ := body["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	out := map[string]string{}
	for _, item := range tools {
		tool, _ := item.(map[string]any)
		name, _ := tool["name"].(string)
		out[name] = "registered"
	}
	return out
}

func mcpCall(t *testing.T, client *laraveltest.Client, apiKey, bearer, session, name, args string) map[string]any {
	t.Helper()
	payload := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	status, _, body := mcpRPC(t, client, apiKey, bearer, session, payload)
	if status != http.StatusOK || body["error"] != nil {
		t.Fatalf("tools/call %s failed: status=%d body=%v", name, status, body)
	}
	result, _ := body["result"].(map[string]any)
	return result
}

func mcpStructured(t *testing.T, result map[string]any) map[string]any {
	t.Helper()
	if isErr, _ := result["isError"].(bool); isErr {
		t.Fatalf("tool returned error: %v", result)
	}
	structured, _ := result["structuredContent"].(map[string]any)
	return structured
}

func TestMCPDisabledReturns404(t *testing.T) {
	t.Setenv("MADONG_MCP_ENABLE", "false")
	client := tests.New(t)
	status, _, _ := mcpRPC(t, client, mcpDevKey, "", "",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	if status != http.StatusNotFound {
		t.Fatalf("disabled MCP status = %d, want 404", status)
	}
}

func TestMCPHTTPAuthToolsAndPluginRegistration(t *testing.T) {
	client := tests.New(t, tests.IsolatedDB("mcp"))
	// The demo plugin's table is created by its own installer; provide it in
	// the isolated test database so the plugin tool can be exercised here.
	if _, err := db.Exec(client.Context(), `CREATE TABLE IF NOT EXISTS demo_notes (
		id BIGINT UNSIGNED NOT NULL PRIMARY KEY, title VARCHAR(128) NOT NULL,
		content TEXT NULL, status TINYINT NOT NULL DEFAULT 1,
		created_at BIGINT NULL, updated_at BIGINT NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		t.Fatal(err)
	}

	// Bad API key is rejected with 401.
	status, _, _ := mcpRPC(t, client, "invalid-key", "", "", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	if status != http.StatusUnauthorized {
		t.Fatalf("invalid key status = %d, want 401", status)
	}

	// Anonymous callers only see anonymous tools (built-in catalog + plugin demo).
	anonSession := mcpInitSession(t, client, "", "")
	anonTools := mcpToolNames(t, client, "", "", anonSession)
	for _, name := range []string{"tool_catalog", "demo_notes_count"} {
		if anonTools[name] == "" {
			t.Fatalf("anonymous tools missing %s: %v", name, anonTools)
		}
	}
	if anonTools["cache_clear"] != "" || anonTools["db_query"] != "" {
		t.Fatalf("anonymous must not see privileged tools: %v", anonTools)
	}

	// Dev API key unlocks all 6 built-in tools plus the plugin tool.
	devSession := mcpInitSession(t, client, mcpDevKey, "")
	devTools := mcpToolNames(t, client, mcpDevKey, "", devSession)
	for _, name := range []string{
		"cache_clear", "config_read", "admin_account_query", "db_query",
		"job_trigger", "tool_catalog", "demo_notes_count",
	} {
		if devTools[name] == "" {
			t.Fatalf("dev tools missing %s: %v", name, devTools)
		}
	}

	// Bearer JWT resolves super-admin permissions via JWTVerifier.
	login := loginAs(t, client, "admin", "123456")
	jwtSession := mcpInitSession(t, client, "", login["access_token"].(string))
	jwtTools := mcpToolNames(t, client, "", login["access_token"].(string), jwtSession)
	if jwtTools["cache_clear"] == "" || jwtTools["demo_notes_count"] == "" {
		t.Fatalf("JWT tools missing privileged/plugin tools: %v", jwtTools)
	}

	// tool_catalog reflects plugin-registered source and permission filtering.
	catalog := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "tool_catalog", `{"keyword":"demo"}`))
	items, _ := catalog["tools"].([]any)
	if len(items) != 1 {
		t.Fatalf("tool_catalog keyword=demo returned %v", catalog)
	}
	item, _ := items[0].(map[string]any)
	if item["name"] != "demo_notes_count" || item["source"] != "plugin:madong_demo" {
		t.Fatalf("plugin catalog entry = %v", item)
	}

	// Plugin tool executes and returns structured output.
	demo := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "demo_notes_count", `{}`))
	if _, ok := demo["count"]; !ok {
		t.Fatalf("demo_notes_count output = %v", demo)
	}

	// config_read + admin_account_query reuse existing admin services.
	configOut := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "config_read", `{"group":"site_setting"}`))
	if configOut["value"] == nil {
		t.Fatalf("config_read output = %v", configOut)
	}
	adminOut := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "admin_account_query", `{"page":1,"limit":5}`))
	if _, ok := adminOut["total"]; !ok {
		t.Fatalf("admin_account_query output = %v", adminOut)
	}
	for _, item := range asSlice(t, adminOut["items"]) {
		row := asMap(t, item)
		if _, leaked := row["mobile_phone"]; leaked {
			t.Fatalf("admin_account_query leaked mobile_phone: %v", row)
		}
	}

	// db_query allows whitelisted SELECT and rejects writes/other prefixes.
	dbOut := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "db_query", `{"sql":"SELECT id, user_name FROM sys_admin LIMIT 5"}`))
	if _, ok := dbOut["rows"]; !ok {
		t.Fatalf("db_query output = %v", dbOut)
	}
	for _, bad := range []string{
		`{"sql":"DELETE FROM sys_admin"}`,
		`{"sql":"SELECT * FROM sys_admin; DROP TABLE sys_admin"}`,
		`{"sql":"SELECT * FROM web_menu"}`,
	} {
		result := mcpCall(t, client, mcpDevKey, "", devSession, "db_query", bad)
		if isErr, _ := result["isError"].(bool); !isErr {
			t.Fatalf("db_query accepted unsafe sql %s: %v", bad, result)
		}
	}

	// cache_clear delegates to the command-center whitelist target.
	cleared := mcpStructured(t, mcpCall(t, client, mcpDevKey, "", devSession, "cache_clear", `{}`))
	if cleared["cleared"] != float64(1) {
		t.Fatalf("cache_clear output = %v", cleared)
	}

	// job_trigger with a missing id must fail cleanly without side effects.
	triggered := mcpCall(t, client, mcpDevKey, "", devSession, "job_trigger", `{"id":99999999}`)
	if isErr, _ := triggered["isError"].(bool); !isErr {
		t.Fatalf("job_trigger should reject missing task: %v", triggered)
	}
}

func TestMCPCLICommands(t *testing.T) {
	t.Setenv("MADONG_MCP_API_KEY", mcpDevKey)
	client := tests.New(t)

	list := client.Command("madong-mcp:list").AssertSuccessful()
	if !strings.Contains(list.Stdout, `"demo_notes_count"`) || !strings.Contains(list.Stdout, `"tool_catalog"`) {
		t.Fatalf("madong-mcp:list output missing tools: %s", list.Stdout)
	}

	called := client.CommandArgs([]string{"madong-mcp:call", "tool_catalog", `{"keyword":"cache"}`}).AssertSuccessful()
	if !strings.Contains(called.Stdout, `"cache_clear"`) || !strings.Contains(called.Stdout, `"structuredContent"`) {
		t.Fatalf("madong-mcp:call output unexpected: %s", called.Stdout)
	}
}

func TestMCPStdioTransport(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "madong-mcp")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build binary: %s: %v", out, err)
	}

	cmd := exec.Command(binary, "madong-mcp:serve")
	cmd.Env = append(os.Environ(), "MADONG_MCP_API_KEY="+mcpDevKey)
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "madong-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdkmcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect STDIO: %v", err)
	}
	defer session.Close()

	res, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name:      "tool_catalog",
		Arguments: map[string]any{"keyword": "demo"},
	})
	if err != nil {
		t.Fatalf("call tool over STDIO: %v", err)
	}
	tools, _ := res.StructuredContent.(map[string]any)["tools"].([]any)
	if res.IsError || len(tools) != 1 {
		t.Fatalf("STDIO tool_catalog result = %+v", res)
	}
}

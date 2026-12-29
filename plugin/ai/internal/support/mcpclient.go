package support

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// McpClient is an external MCP Server client (Streamable HTTP / SSE, JSON-RPC
// 2.0), mirroring PHP app/support/McpClient.php.
type McpClient struct {
	URL       string
	Headers   map[string]string
	Timeout   time.Duration
	sessionID string
	seq       atomic.Int64
}

var mcpHeaderNameRe = regexp.MustCompile(`^[A-Za-z0-9!#$%&'*+.^_` + "`" + `|~-]+$`)

var mcpBlockedHeaders = map[string]bool{
	"host": true, "content-length": true, "connection": true, "accept": true,
	"content-type": true, "mcp-session-id": true, "transfer-encoding": true,
}

const mcpProtocolVersion = "2025-03-26"

func SanitizeMCPHeaders(headers map[string]string) map[string]string {
	out := map[string]string{}
	for name, value := range headers {
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if name == "" || value == "" || mcpBlockedHeaders[strings.ToLower(name)] {
			continue
		}
		if !mcpHeaderNameRe.MatchString(name) {
			continue
		}
		out[name] = value
	}
	return out
}

func NewMCPClient(url string, headers map[string]string, timeout time.Duration) *McpClient {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &McpClient{URL: url, Headers: SanitizeMCPHeaders(headers), Timeout: timeout}
}

type MCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type MCPCallResult struct {
	Status  string `json:"status"`
	Summary string `json:"summary"`
	Error   string `json:"error,omitempty"`
}

func (c *McpClient) Initialize(ctx context.Context) (map[string]any, error) {
	payload, err := c.rpc(ctx, "initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "madong-ai", "version": "1.0.0"},
	}, 6*time.Second)
	if err != nil {
		return nil, err
	}
	if c.sessionID != "" {
		_, _ = c.post(ctx, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, 6*time.Second)
	}
	res := MapOf(payload["result"])
	return map[string]any{
		"sessionId":       c.sessionID,
		"serverInfo":      res["serverInfo"],
		"protocolVersion": valueOrStr(res["protocolVersion"], mcpProtocolVersion),
	}, nil
}

func valueOrStr(v any, fallback string) string {
	if s := StrOf(v); s != "" {
		return s
	}
	return fallback
}

func (c *McpClient) Tools(ctx context.Context) ([]MCPTool, error) {
	payload, err := c.rpc(ctx, "tools/list", map[string]any{}, 6*time.Second)
	if err != nil {
		return nil, err
	}
	list := SliceOf(MapOf(payload["result"])["tools"])
	out := make([]MCPTool, 0, len(list))
	for _, item := range list {
		m := MapOf(item)
		name := StrOf(m["name"])
		if name == "" {
			continue
		}
		schema := m["inputSchema"]
		if schema == nil {
			schema = m["input_schema"]
		}
		out = append(out, MCPTool{
			Name:        name,
			Description: strings.TrimSpace(StrOf(m["description"])),
			InputSchema: MapOf(schema),
		})
	}
	return out, nil
}

func (c *McpClient) Call(ctx context.Context, name string, arguments map[string]any) MCPCallResult {
	if arguments == nil {
		arguments = map[string]any{}
	}
	payload, err := c.rpc(ctx, "tools/call", map[string]any{"name": name, "arguments": arguments}, 60*time.Second)
	if err != nil {
		return MCPCallResult{Status: "failed", Summary: "MCP 工具调用失败：" + Truncate(err.Error(), 200), Error: "mcp_call_failed"}
	}
	res := MapOf(payload["result"])
	if len(res) == 0 {
		msg := StrOf(MapOf(payload["error"])["message"])
		if msg == "" {
			msg = "invalid_response"
		}
		return MCPCallResult{Status: "failed", Summary: "MCP 工具返回异常", Error: msg}
	}
	text := flattenMCPContent(res["content"])
	if BoolOf(res["isError"]) {
		if text == "" {
			text = "MCP 工具执行失败"
		}
		return MCPCallResult{Status: "failed", Summary: truncateRunes(text, 2000), Error: "mcp_tool_error"}
	}
	return MCPCallResult{Status: "success", Summary: truncateRunes(text, 8000)}
}

func flattenMCPContent(content any) string {
	if s, ok := content.(string); ok {
		return s
	}
	lines := []string{}
	for _, item := range SliceOf(content) {
		m := MapOf(item)
		switch StrOf(m["type"]) {
		case "text":
			lines = append(lines, StrOf(m["text"]))
		case "image":
			lines = append(lines, "[图片] "+valueOrStr(m["mimeType"], "image"))
		case "resource":
			lines = append(lines, "[资源] "+StrOf(MapOf(m["resource"])["uri"]))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func (c *McpClient) rpc(ctx context.Context, method string, params any, timeout time.Duration) (map[string]any, error) {
	id := c.seq.Add(1)
	body := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	raw, err := c.post(ctx, body, timeout)
	if err != nil {
		return nil, fmt.Errorf("无法连接 MCP 服务：%s", Truncate(err.Error(), 120))
	}
	payload, err := parseMCPBody(raw, id)
	if err != nil {
		return nil, err
	}
	if errObj, ok := payload["error"]; ok && errObj != nil {
		m := MapOf(errObj)
		msg := StrOf(m["message"])
		if msg == "" {
			msg = JSONString(m)
		}
		return nil, fmt.Errorf("MCP 错误：%s", msg)
	}
	if _, ok := payload["result"]; !ok {
		return nil, fmt.Errorf("MCP 响应格式不正确")
	}
	return payload, nil
}

func (c *McpClient) post(ctx context.Context, body any, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = c.Timeout
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.URL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		c.sessionID = sid
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(data))
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", fmt.Errorf("MCP 服务返回 HTTP %d：%s", resp.StatusCode, Truncate(msg, 200))
	}
	return string(data), nil
}

func parseMCPBody(raw string, id int64) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("MCP 服务返回空内容")
	}
	if raw[0] == '{' || raw[0] == '[' {
		var payload map[string]any
		if json.Unmarshal([]byte(raw), &payload) == nil {
			return payload, nil
		}
	}
	var last map[string]any
	var data []string
	consume := func() (map[string]any, bool) {
		if len(data) == 0 {
			return nil, false
		}
		var decoded map[string]any
		if json.Unmarshal([]byte(strings.Join(data, "\n")), &decoded) != nil {
			data = nil
			return nil, false
		}
		data = nil
		last = decoded
		if Int64Of(decoded["id"]) == id {
			return decoded, true
		}
		return nil, false
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			if found, ok := consume(); ok {
				return found, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(line, "data:"))
		}
	}
	if found, ok := consume(); ok {
		return found, nil
	}
	if last != nil {
		return last, nil
	}
	return nil, fmt.Errorf("MCP 响应格式不正确")
}

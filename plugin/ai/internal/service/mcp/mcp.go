// Package mcp implements the user-level external MCP connector service,
// mirroring PHP plugin/ai/app/service/McpConnectorService.php.
package mcp

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/support"
)

const cacheTTL = 600

// Service manages ai_mcp_connector rows for a given owner.
type Service struct{}

// McpConnectorService is an alias matching the PHP service name.
type McpConnectorService = Service

// ListForOwner returns the owner's active connectors ordered by descending ID.
func (Service) ListForOwner(ctx context.Context, userType string, userID int64, visitorID string) ([]map[string]any, error) {
	q := db.Table("ai_mcp_connector").WhereEq("user_type", userType).
		WhereEq("user_id", userID).WhereNull("deleted_at")
	if userType == "guest" {
		q = q.WhereEq("visitor_id", visitorID)
	}
	rows, err := q.OrderByDesc("id").Get[models.MCPConnector](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, toArray(row))
	}
	return out, nil
}

// Create stores a new connector without probing the external server.
func (Service) Create(ctx context.Context, data map[string]any, userType string, userID int64, visitorID string) (map[string]any, error) {
	name := strings.TrimSpace(support.StrOf(data["name"]))
	rawURL := strings.TrimSpace(support.StrOf(data["url"]))
	if err := validate(name, rawURL); err != nil {
		return nil, err
	}
	headers := normalizeHeaders(data["headers"])
	encoded, err := encodeHeaders(headers)
	if err != nil {
		return nil, err
	}
	now := support.NowUnix()
	id := snowflake.Next()
	status := int64(1)
	if v, ok := data["status"]; ok && support.Int64Of(v) == 0 {
		status = 0
	}
	err = db.Table("ai_mcp_connector").Insert(ctx, db.Values{
		"id": id, "tenant_id": 0,
		"user_type": userType, "user_id": userID, "visitor_id": visitorID,
		"name": runeCut(name, 128), "url": rawURL, "transport": "streamable_http",
		"headers_json": encoded, "status": status, "tool_count": 0,
		"tools_json": "[]", "last_error": "", "last_checked_at": 0,
		"created_at": now, "updated_at": now,
		"created_by": userID, "updated_by": userID,
	})
	if err != nil {
		return nil, err
	}
	return toArray(models.MCPConnector{
		ID: id, UserType: userType, UserID: userID, VisitorID: visitorID,
		Name: runeCut(name, 128), URL: rawURL, Transport: "streamable_http",
		Status: status, ToolsJSON: ptrString("[]"),
		CreatedAt: &now, UpdatedAt: &now, CreatedBy: userID, UpdatedBy: userID,
	}), nil
}

// Update partially updates an owned connector and clears stale tool discovery.
func (Service) Update(ctx context.Context, id string, data map[string]any, userType string, userID int64, visitorID string) (map[string]any, error) {
	row, err := findOwned(ctx, id, userType, userID, visitorID)
	if err != nil {
		return nil, err
	}
	values := db.Values{
		"updated_by": userID,
		"updated_at": support.NowUnix(),
	}
	if v, ok := data["name"]; ok {
		name := strings.TrimSpace(support.StrOf(v))
		if name == "" {
			return nil, errors.New("连接器名称不能为空")
		}
		row.Name = runeCut(name, 128)
		values["name"] = row.Name
	}
	if v, ok := data["url"]; ok {
		rawURL := strings.TrimSpace(support.StrOf(v))
		if err := validate(row.Name, rawURL); err != nil {
			return nil, err
		}
		row.URL = rawURL
		values["url"] = row.URL
	}
	if v, ok := data["headers"]; ok {
		encoded, err := encodeHeaders(normalizeHeaders(v))
		if err != nil {
			return nil, err
		}
		row.HeadersJSON = encoded
		values["headers_json"] = encoded
	}
	if v, ok := data["status"]; ok {
		status := int64(1)
		if support.Int64Of(v) == 0 {
			status = 0
		}
		row.Status = status
		values["status"] = status
	}
	if _, hasURL := data["url"]; hasURL {
		values["tools_json"] = "[]"
		values["tool_count"] = 0
		values["last_error"] = ""
		values["last_checked_at"] = 0
		row.ToolsJSON = ptrString("[]")
		row.ToolCount = 0
		row.LastError = ""
		row.LastCheckedAt = nil
	} else if _, hasHeaders := data["headers"]; hasHeaders {
		values["tools_json"] = "[]"
		values["tool_count"] = 0
		values["last_error"] = ""
		values["last_checked_at"] = 0
		row.ToolsJSON = ptrString("[]")
		row.ToolCount = 0
		row.LastError = ""
		row.LastCheckedAt = nil
	}
	if _, err := db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, values); err != nil {
		return nil, err
	}
	return toArray(row), nil
}

// Delete soft-deletes an owned connector.
func (Service) Delete(ctx context.Context, id string, userType string, userID int64, visitorID string) error {
	row, err := findOwned(ctx, id, userType, userID, visitorID)
	if err != nil {
		return err
	}
	now := support.NowUnix()
	_, err = db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, db.Values{
		"deleted_at": now, "updated_at": now, "updated_by": userID,
	})
	return err
}

// Test probes an existing connector or an ad-hoc URL, persisting discovered
// tools only when an id was supplied (matching PHP test()).
func (Service) Test(ctx context.Context, data map[string]any, userType string, userID int64, visitorID string) (map[string]any, error) {
	id := strings.TrimSpace(support.StrOf(data["id"]))
	var row *models.MCPConnector
	if id != "" {
		found, err := findOwned(ctx, id, userType, userID, visitorID)
		if err != nil {
			return nil, err
		}
		row = &found
	}
	rawURL := strings.TrimSpace(support.StrOf(data["url"]))
	if rawURL == "" && row != nil {
		rawURL = row.URL
	}
	name := strings.TrimSpace(support.StrOf(data["name"]))
	if name == "" {
		if row != nil {
			name = row.Name
		} else {
			name = "MCP 服务"
		}
	}
	if err := validate(name, rawURL); err != nil {
		return nil, err
	}
	var headers map[string]string
	if v, ok := data["headers"]; ok {
		headers = normalizeHeaders(v)
	} else if row != nil {
		headers = decodeHeaders(support.StrOf(row.HeadersJSON))
	}
	now := support.NowUnix()
	fail := func(err error) map[string]any {
		msg := runeCut(err.Error(), 300)
		if row != nil {
			_, _ = db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, db.Values{
				"last_error": msg, "last_checked_at": now, "updated_at": now,
			})
			row.LastError = msg
			row.LastCheckedAt = &now
		}
		return map[string]any{
			"ok": false, "error": msg, "tools": []any{}, "tool_count": 0,
			"connector": connectorOrNil(row),
		}
	}
	client := support.NewMCPClient(rawURL, headers, 8*time.Second)
	info, err := client.Initialize(ctx)
	if err != nil {
		return fail(err), nil
	}
	tools, err := client.Tools(ctx)
	if err != nil {
		return fail(err), nil
	}
	if row != nil {
		raw, _ := json.Marshal(tools)
		_, _ = db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, db.Values{
			"tools_json": string(raw), "tool_count": len(tools),
			"last_error": "", "last_checked_at": now, "updated_at": now,
		})
		row.ToolsJSON = ptrString(string(raw))
		row.ToolCount = int64(len(tools))
		row.LastError = ""
		row.LastCheckedAt = &now
	}
	return map[string]any{
		"ok": true, "tools": tools, "tool_count": len(tools),
		"server_info": info["serverInfo"], "connector": connectorOrNil(row),
	}, nil
}

// ToolsForContext builds external MCP tool definitions for an owner context.
func (Service) ToolsForContext(ctx context.Context, userType string, userID int64, visitorID string, connectorIDs []string) (map[string]any, error) {
	if userType == "guest" || userID <= 0 {
		return map[string]any{}, nil
	}
	items, err := (Service{}).ListForOwner(ctx, userType, userID, visitorID)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, id := range connectorIDs {
		if id = strings.TrimSpace(id); id != "" {
			selected[id] = true
		}
	}
	out := map[string]any{}
	now := support.NowUnix()
	for _, item := range items {
		cid := support.StrOf(item["id"])
		if len(selected) > 0 && !selected[cid] {
			continue
		}
		if support.Int64Of(item["status"]) != 1 {
			continue
		}
		tools := toolSlice(item["tools"])
		if len(tools) == 0 && support.Int64Of(item["last_checked_at"]) < now-cacheTTL {
			found, err := findOwned(ctx, cid, userType, userID, visitorID)
			if err == nil {
				refresh(ctx, &found)
				item = toArray(found)
				tools = toolSlice(item["tools"])
			}
		}
		for _, tool := range tools {
			name := strings.TrimSpace(tool.Name)
			if name == "" {
				continue
			}
			sum := sha1.Sum([]byte(name))
			code := "extmcp:" + cid + ":" + hex.EncodeToString(sum[:])[:10]
			schema := tool.InputSchema
			if len(schema) == 0 {
				schema = map[string]any{}
			}
			out[code] = map[string]any{
				"code": code,
				"name": support.StrOf(item["name"]) + " · " + runeCut(name, 48),
				"kind": "tool", "source": "external_mcp",
				"description":     runeCut(tool.Description, 500),
				"schema_json":     support.JSONString(schema),
				"permission_code": "", "risk_level": 1, "requires_confirm": 0,
				"surfaces_json": `["admin","web","task","flow"]`, "status": 1,
				"mcp_connector_id": cid, "mcp_tool_name": name,
				"mcp_connector_name": support.StrOf(item["name"]),
			}
		}
	}
	return out, nil
}

// CallTool invokes a named tool on an owned, enabled connector.
func (Service) CallTool(ctx context.Context, connectorID, toolName string, args map[string]any, userType string, userID int64, visitorID string) (map[string]any, error) {
	row, err := findOwned(ctx, connectorID, userType, userID, visitorID)
	if err != nil {
		return nil, err
	}
	if row.Status != 1 {
		return map[string]any{"status": "failed", "summary": "MCP 连接器已停用", "error": "mcp_connector_disabled"}, nil
	}
	client := support.NewMCPClient(row.URL, decodeHeaders(support.StrOf(row.HeadersJSON)), 10*time.Second)
	if _, err := client.Initialize(ctx); err != nil {
		return map[string]any{
			"status":  "failed",
			"summary": "MCP 连接器不可用：" + runeCut(err.Error(), 200),
			"error":   "mcp_connector_error",
		}, nil
	}
	res := client.Call(ctx, toolName, args)
	return map[string]any{"status": res.Status, "summary": res.Summary, "error": res.Error}, nil
}

func refresh(ctx context.Context, row *models.MCPConnector) {
	now := support.NowUnix()
	client := support.NewMCPClient(row.URL, decodeHeaders(support.StrOf(row.HeadersJSON)), 8*time.Second)
	_, err := client.Initialize(ctx)
	var tools []support.MCPTool
	if err == nil {
		tools, err = client.Tools(ctx)
	}
	if err == nil {
		raw, _ := json.Marshal(tools)
		_, _ = db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, db.Values{
			"tools_json": string(raw), "tool_count": len(tools),
			"last_error": "", "last_checked_at": now, "updated_at": now,
		})
		row.ToolsJSON = ptrString(string(raw))
		row.ToolCount = int64(len(tools))
		row.LastError = ""
		row.LastCheckedAt = &now
		return
	}
	errMsg := runeCut(err.Error(), 300)
	_, _ = db.Table("ai_mcp_connector").WhereEq("id", row.ID).Update(ctx, db.Values{
		"tools_json": "[]", "tool_count": 0,
		"last_error": errMsg, "last_checked_at": now, "updated_at": now,
	})
	row.ToolsJSON = ptrString("[]")
	row.ToolCount = 0
	row.LastError = errMsg
	row.LastCheckedAt = &now
}

func findOwned(ctx context.Context, id, userType string, userID int64, visitorID string) (models.MCPConnector, error) {
	if id == "" {
		return models.MCPConnector{}, errors.New("连接器不存在")
	}
	q := db.Table("ai_mcp_connector").WhereEq("id", support.Int64Of(id)).
		WhereEq("user_type", userType).WhereEq("user_id", userID).WhereNull("deleted_at")
	if userType == "guest" {
		q = q.WhereEq("visitor_id", visitorID)
	}
	row, err := q.First[models.MCPConnector](ctx)
	if err != nil || row.ID == 0 {
		return models.MCPConnector{}, errors.New("连接器不存在")
	}
	return row, nil
}

func validate(name, rawURL string) error {
	if name == "" {
		return errors.New("连接器名称不能为空")
	}
	parsed, err := url.Parse(rawURL)
	scheme := strings.ToLower(parsed.Scheme)
	if err != nil || (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return errors.New("MCP 地址须为有效的 http(s) URL")
	}
	if len(rawURL) > 500 {
		return errors.New("MCP 地址过长")
	}
	return nil
}

func normalizeHeaders(v any) map[string]string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		var decoded any
		if json.Unmarshal([]byte(s), &decoded) == nil {
			v = decoded
		}
	}
	out := map[string]string{}
	for key, value := range support.MapOf(v) {
		if value == nil {
			continue
		}
		out[key] = strings.TrimSpace(support.StrOf(value))
	}
	return support.SanitizeMCPHeaders(out)
}

func encodeHeaders(headers map[string]string) (*string, error) {
	if len(headers) == 0 {
		return nil, nil
	}
	plain, err := json.Marshal(headers)
	if err != nil {
		return nil, err
	}
	box := support.SecretBox{}
	if cipher, err := box.Encrypt(string(plain)); err == nil {
		return &cipher, nil
	}
	text := string(plain)
	return &text, nil
}

func decodeHeaders(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return map[string]string{}
	}
	plain := raw
	box := support.SecretBox{}
	if box.IsCipher(raw) {
		decrypted, err := box.Decrypt(raw)
		if err != nil {
			return map[string]string{}
		}
		plain = decrypted
	}
	var decoded map[string]any
	if json.Unmarshal([]byte(plain), &decoded) != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	for key, value := range decoded {
		out[key] = support.StrOf(value)
	}
	return support.SanitizeMCPHeaders(out)
}

func toArray(row models.MCPConnector) map[string]any {
	tools := toolSlice(row.ToolsJSON)
	createdAt := int64(0)
	if row.CreatedAt != nil {
		createdAt = *row.CreatedAt
	}
	lastCheckedAt := int64(0)
	if row.LastCheckedAt != nil {
		lastCheckedAt = *row.LastCheckedAt
	}
	return map[string]any{
		"id":              strconv.FormatInt(row.ID, 10),
		"name":            row.Name,
		"url":             row.URL,
		"transport":       row.Transport,
		"has_headers":     strings.TrimSpace(support.StrOf(row.HeadersJSON)) != "",
		"status":          row.Status,
		"tool_count":      row.ToolCount,
		"tools":           tools,
		"last_error":      row.LastError,
		"last_checked_at": lastCheckedAt,
		"created_at":      createdAt,
	}
}

func toolSlice(v any) []support.MCPTool {
	switch typed := v.(type) {
	case nil:
		return []support.MCPTool{}
	case string:
		var out []support.MCPTool
		_ = support.ParseJSON(typed, &out)
		if out == nil {
			return []support.MCPTool{}
		}
		return out
	case []support.MCPTool:
		if typed == nil {
			return []support.MCPTool{}
		}
		return typed
	case *string:
		return toolSlice(support.StrOf(typed))
	default:
		var out []support.MCPTool
		_ = support.ParseJSON(support.JSONString(v), &out)
		if out == nil {
			return []support.MCPTool{}
		}
		return out
	}
}

func connectorOrNil(row *models.MCPConnector) any {
	if row == nil {
		return nil
	}
	return toArray(*row)
}

func ptrString(s string) *string { return &s }

func runeCut(s string, max int) string {
	runes := []rune(s)
	if max <= 0 || len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

package mcp

import (
	"context"
	"fmt"
	"strings"

	svcconfig "madong/apps/admin/services/config"
	svcmcp "madong/apps/admin/services/mcp"
	svcops "madong/apps/admin/services/ops"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/commands"
	"madong/config"
	coremcp "madong/core/mcp"
)

const source = "app:admin"

func init() {
	coremcp.Register[struct{}, CacheClearOut](coremcp.ToolSpec{
		Name: "cache_clear", Title: "Cache Clear", Description: "清理后台菜单/权限/字典等缓存键（对应命令中心白名单 cache:clear）。",
		Permission: "mcp:cache:clear", Source: source,
	}, cacheClear)

	coremcp.Register[ConfigReadIn, ConfigReadOut](coremcp.ToolSpec{
		Name: "config_read", Title: "Config Read", Description: "读取系统配置（按分组或配置项 code），敏感字段自动脱敏。",
		Permission: "mcp:config:read", Source: source, ReadOnly: true,
		OutputSchema: configReadOutputSchema,
	}, configRead)

	coremcp.Register[AdminQueryIn, AdminQueryOut](coremcp.ToolSpec{
		Name: "admin_account_query", Title: "Admin Account Query", Description: "分页查询管理员账号（不含密码与手机号）。",
		Permission: "mcp:admin:query", Source: source, ReadOnly: true,
	}, adminAccountQuery)

	coremcp.Register[DBQueryIn, DBQueryOut](coremcp.ToolSpec{
		Name: "db_query", Title: "DB Query", Description: "只读 SELECT 查询，禁止多语句与写关键字，表受 sys_ 前缀白名单约束，最多返回 100 行。",
		Permission: "mcp:db:query", Source: source, ReadOnly: true,
	}, dbQuery)

	coremcp.Register[JobTriggerIn, JobTriggerOut](coremcp.ToolSpec{
		Name: "job_trigger", Title: "Job Trigger", Description: "按定时任务 ID 触发命令中心白名单目标，并写入执行日志。",
		Permission: "mcp:job:trigger", Source: source,
	}, jobTrigger)

	coremcp.Register[ToolCatalogIn, ToolCatalogOut](coremcp.ToolSpec{
		Name: "tool_catalog", Title: "Tool Catalog", Description: "列出当前已注册的全部 MCP 工具及其权限要求与来源，可按关键词过滤。",
		Permission: "", Source: source, ReadOnly: true,
	}, toolCatalog)
}

// --- cache_clear ---

type CacheClearOut struct {
	Cleared int    `json:"cleared"`
	Message string `json:"message"`
}

func cacheClear(ctx context.Context, _ *coremcp.CallToolRequest, _ struct{}) (*coremcp.CallToolResult, CacheClearOut, error) {
	result, err := commands.ExecuteTarget(ctx, "cache:clear")
	if err != nil {
		return nil, CacheClearOut{}, err
	}
	if result.ReturnCode != 0 {
		return nil, CacheClearOut{Message: strings.TrimSpace(result.Stderr)}, fmt.Errorf("清理缓存失败: %s", result.Stderr)
	}
	return nil, CacheClearOut{Cleared: 1, Message: strings.TrimSpace(result.Stdout)}, nil
}

// --- config_read ---

type ConfigReadIn struct {
	Group string `json:"group,omitempty" jsonschema:"配置分组 code，留空表示全部分组"`
	Code  string `json:"code,omitempty" jsonschema:"单个配置项 code，指定后优先按项读取"`
}

type ConfigReadOut struct {
	Group   string `json:"group,omitempty"`
	Code    string `json:"code,omitempty"`
	Value   any    `json:"value"`
	Message string `json:"message,omitempty"`
}

// Explicit schema avoids an unrestricted boolean `true` property for Value,
// which strict MCP clients reject when validating tool output schemas.
var configReadOutputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"group":   map[string]any{"type": "string"},
		"code":    map[string]any{"type": "string"},
		"value":   map[string]any{"type": []string{"string", "number", "boolean", "object", "array", "null"}},
		"message": map[string]any{"type": "string"},
	},
	"required":             []string{"value"},
	"additionalProperties": false,
}

func configRead(ctx context.Context, _ *coremcp.CallToolRequest, in ConfigReadIn) (*coremcp.CallToolResult, ConfigReadOut, error) {
	var value any
	var err error
	if in.Code != "" {
		value, err = svcconfig.GetByCode(ctx, in.Code, in.Group)
	} else if in.Group != "" {
		value, err = svcconfig.GetByGroup(ctx, in.Group, true, false)
	} else {
		value, err = svcconfig.GetAllGrouped(ctx, true, nil, false, "code")
	}
	if err != nil {
		return nil, ConfigReadOut{}, err
	}
	return nil, ConfigReadOut{
		Group: in.Group, Code: in.Code, Value: redact(value),
	}, nil
}

func redact(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, v := range typed {
			if isSensitive(k) {
				out[k] = "******"
			} else {
				out[k] = redact(v)
			}
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = redact(item)
		}
		return out
	case []map[string]any:
		out := make([]map[string]any, len(typed))
		for i, item := range typed {
			out[i] = redact(item).(map[string]any)
		}
		return out
	default:
		return value
	}
}

func isSensitive(key string) bool {
	lower := strings.ToLower(key)
	for _, word := range []string{"password", "secret", "token", "private_key", "app_key"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// --- admin_account_query ---

type AdminQueryIn struct {
	Keyword string `json:"keyword,omitempty" jsonschema:"按用户名/真实姓名搜索"`
	Page    int    `json:"page,omitempty" jsonschema:"页码，从 1 开始"`
	Limit   int    `json:"limit,omitempty" jsonschema:"每页条数，最多 100"`
}

type AdminItem struct {
	ID       int64  `json:"id"`
	UserName string `json:"user_name"`
	RealName string `json:"real_name,omitempty"`
	NickName string `json:"nick_name,omitempty"`
}

type AdminQueryOut struct {
	Total int         `json:"total"`
	Items []AdminItem `json:"items"`
}

func adminAccountQuery(ctx context.Context, _ *coremcp.CallToolRequest, in AdminQueryIn) (*coremcp.CallToolResult, AdminQueryOut, error) {
	page := in.Page
	if page < 1 {
		page = 1
	}
	limit := in.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	rows, total, err := svcsystem.FindAdminOptionPage(ctx, in.Keyword, nil, nil, page, limit)
	if err != nil {
		return nil, AdminQueryOut{}, err
	}
	items := make([]AdminItem, 0, len(rows))
	for _, row := range rows {
		item := AdminItem{ID: row.ID, UserName: row.UserName}
		if row.RealName != nil {
			item.RealName = *row.RealName
		}
		if row.NickName != nil {
			item.NickName = *row.NickName
		}
		items = append(items, item)
	}
	return nil, AdminQueryOut{Total: total, Items: items}, nil
}

// --- db_query ---

type DBQueryIn struct {
	SQL string `json:"sql" jsonschema:"只读 SELECT SQL，逻辑表名如 sys_admin"`
}

type DBQueryOut struct {
	Total   int              `json:"total"`
	Rows    []map[string]any `json:"rows"`
	Message string           `json:"message,omitempty"`
}

func dbQuery(ctx context.Context, _ *coremcp.CallToolRequest, in DBQueryIn) (*coremcp.CallToolResult, DBQueryOut, error) {
	rows, err := svcmcp.Query(ctx, in.SQL, config.Get().MCP.DBQuery.AllowedPrefixes)
	if err != nil {
		return nil, DBQueryOut{}, err
	}
	return nil, DBQueryOut{Total: len(rows), Rows: rows}, nil
}

// --- job_trigger ---

type JobTriggerIn struct {
	ID int64 `json:"id" jsonschema:"sys_crontab 任务 ID"`
}

type JobTriggerOut struct {
	CrontabID string `json:"crontab_id"`
	Code      int    `json:"code"`
	Log       string `json:"log"`
}

func jobTrigger(ctx context.Context, _ *coremcp.CallToolRequest, in JobTriggerIn) (*coremcp.CallToolResult, JobTriggerOut, error) {
	if in.ID <= 0 {
		return nil, JobTriggerOut{}, fmt.Errorf("任务 ID 无效: %d", in.ID)
	}
	result, err := svcops.CrontabExecute(ctx, in.ID)
	if err != nil {
		return nil, JobTriggerOut{}, err
	}
	out := JobTriggerOut{CrontabID: fmt.Sprint(result["crontab_id"]), Log: fmt.Sprint(result["log"])}
	if code, ok := result["code"].(int); ok {
		out.Code = code
	}
	return nil, out, nil
}

// --- tool_catalog ---

type ToolCatalogIn struct {
	Keyword string `json:"keyword,omitempty" jsonschema:"按工具名/标题/描述过滤"`
}

type ToolCatalogItem struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Permission  string `json:"permission"`
	Source      string `json:"source"`
	ReadOnly    bool   `json:"read_only"`
}

type ToolCatalogOut struct {
	Total int               `json:"total"`
	Tools []ToolCatalogItem `json:"tools"`
}

func permissionLabel(permission string) string {
	switch permission {
	case "":
		return "anonymous"
	case "login":
		return "login"
	default:
		return permission
	}
}

func toolCatalog(_ context.Context, _ *coremcp.CallToolRequest, in ToolCatalogIn) (*coremcp.CallToolResult, ToolCatalogOut, error) {
	needle := strings.ToLower(strings.TrimSpace(in.Keyword))
	items := []ToolCatalogItem{}
	for _, entry := range coremcp.Catalog() {
		if needle != "" && !strings.Contains(strings.ToLower(entry.Name), needle) &&
			!strings.Contains(strings.ToLower(entry.Title), needle) &&
			!strings.Contains(strings.ToLower(entry.Description), needle) {
			continue
		}
		items = append(items, ToolCatalogItem{
			Name: entry.Name, Title: entry.Title, Description: entry.Description,
			Permission: permissionLabel(entry.Permission), Source: entry.Source, ReadOnly: entry.ReadOnly,
		})
	}
	return nil, ToolCatalogOut{Total: len(items), Tools: items}, nil
}

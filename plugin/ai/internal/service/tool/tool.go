// Package tool implements the AI tool/command registry and executor,
// mirroring PHP app/service/tool/*.php and app/service/McpConnectorService.php.
// Built-in definitions come from ai_tool (operational overrides), external MCP
// tools come from ai_mcp_connector, and whitelisted MCP tools are gated by
// aicfg.MCPToolAllowed.
package tool

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	coremcp "madong/core/mcp"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/llm"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

// ToolContext carries the caller identity and permissions into tool execution.
type ToolContext struct {
	Channel        string   `json:"channel"`
	UserType       string   `json:"user_type"`
	UserID         int64    `json:"user_id"`
	VisitorID      string   `json:"visitor_id"`
	ConversationID int64    `json:"conversation_id"`
	TaskID         int64    `json:"task_id"`
	StepID         int64    `json:"step_id"`
	FlowRunID      int64    `json:"flow_run_id"`
	FlowNodeID     string   `json:"flow_node_id"`
	ActionToken    string   `json:"action_token"`
	Surface        string   `json:"surface"`
	RequestID      string   `json:"request_id"`
	TenantID       int64    `json:"tenant_id"`
	ActorName      string   `json:"actor_name"`
	Permissions    []string `json:"permissions"`
	AllowedMenuIDs []string `json:"allowed_menu_ids,omitempty"`
	IP             string   `json:"ip"`
	UserAgent      string   `json:"user_agent"`
	ConnectorIDs   []string `json:"connector_ids"`
}

// Definition is one tool definition (same keys as PHP AiToolRegistry::all()).
type Definition map[string]any

func (d Definition) Str(key, fallback string) string {
	if d == nil {
		return fallback
	}
	if v, ok := d[key]; ok && v != nil {
		s := support.StrOf(v)
		if s != "" {
			return s
		}
	}
	return fallback
}

func (d Definition) Int(key string, fallback int) int {
	if d == nil {
		return fallback
	}
	if v, ok := d[key]; ok && v != nil {
		if n := support.Int64Of(v); n != 0 {
			return int(n)
		}
	}
	return fallback
}

func (d Definition) Surfaces() []string {
	var out []string
	_ = support.ParseJSON(d.Str("surfaces_json", "[]"), &out)
	return out
}

func (d Definition) Schema() map[string]any {
	out := map[string]any{}
	_ = support.ParseJSON(d.Str("schema_json", "{}"), &out)
	return out
}

func (d Definition) ContainsSurface(surface string) bool {
	for _, s := range d.Surfaces() {
		if s == surface {
			return true
		}
	}
	return false
}

// Result mirrors PHP AiToolExecutor::execute() return shape.
type Result struct {
	Status  string         `json:"status"`
	Summary string         `json:"summary"`
	Data    map[string]any `json:"data,omitempty"`
	Error   string         `json:"error,omitempty"`
}

// ConfirmationRequired is raised when a high-risk tool needs explicit approval.
type ConfirmationRequired struct {
	ToolCode string
	Args     map[string]any
	CallID   string
}

func (e *ConfirmationRequired) Error() string { return "tool confirmation required" }

// Options filters tools exposed to the LLM.
type Options struct {
	ToolCodes    []string
	ExcludeCodes []string
}

// Registry merges built-in definitions, ai_tool overrides, MCP connector tools
// and whitelisted plugin MCP tools.
type Registry struct{}

var neuronNameRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// NeuronNameOf converts a tool code to a valid LLM function name
// ([a-zA-Z0-9_-], starting with a letter, <=64 chars), matching PHP
// NeuronToolAdapter::neuronNameOf.
func NeuronNameOf(code string) string {
	name := neuronNameRe.ReplaceAllString(code, "_")
	if name == "" || !((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z')) {
		name = "tool_" + name
	}
	if len(name) > 64 {
		name = name[:64]
	}
	return name
}

func builtin(code, name, kind, description, schema, surfaces string, risk, confirm int) Definition {
	return Definition{
		"code": code, "name": name, "kind": kind, "source": "builtin",
		"description": description, "schema_json": schema,
		"risk_level": risk, "permission_code": "", "requires_confirm": confirm,
		"surfaces_json": surfaces, "status": 1, "sort": 0,
	}
}

// BuiltinDefinitions returns the built-in tool and command catalog from PHP
// AiToolRegistry::builtinDefinitions.
func (Registry) BuiltinDefinitions() map[string]Definition {
	emptySchema := `{"type":"object","properties":{}}`
	adminWeb := `["admin","web"]`
	allSurfaces := `["admin","web","task","flow"]`
	adminWebTask := `["admin","web","task"]`
	defs := map[string]Definition{
		"cmd.help":  builtin("cmd.help", "帮助", "command", "返回可用命令与用法", emptySchema, adminWeb, 0, 0),
		"cmd.page":  builtin("cmd.page", "打开页面", "command", "/page <菜单路径或标题>：打开后台页面", `{"type":"object","properties":{"path":{"type":"string"}}}`, `["admin"]`, 0, 0),
		"cmd.me":    builtin("cmd.me", "当前账号", "command", "返回当前账号信息", emptySchema, adminWeb, 0, 0),
		"cmd.menus": builtin("cmd.menus", "我的菜单", "command", "返回当前用户可访问菜单", emptySchema, `["admin"]`, 0, 0),
		"cmd.task":  builtin("cmd.task", "发起任务", "command", "切换到任务模式提交", emptySchema, `["web"]`, 0, 0),
		"cmd.agent": builtin("cmd.agent", "选择专家", "command", "打开专家选择", emptySchema, `["web"]`, 0, 0),
		"get_current_time": builtin("get_current_time", "当前时间", "tool", "获取服务器当前时间",
			`{"type":"object","properties":{"timezone":{"type":"string","description":"可选时区"}}}`, allSurfaces, 0, 0),
		"get_current_user": builtin("get_current_user", "当前用户信息", "tool", "获取当前登录用户的基础信息（脱敏）",
			emptySchema, adminWeb, 0, 0),
		"list_my_menus": builtin("list_my_menus", "我的可用菜单", "tool", "从当前用户有权限的菜单检索标题/路径",
			`{"type":"object","properties":{"keyword":{"type":"string","description":"关键词"}}}`, `["admin"]`, 0, 0),
		"navigate_page": builtin("navigate_page", "打开后台页面", "tool", "跳转到指定后台页面（需在用户菜单内）",
			`{"type":"object","properties":{"path":{"type":"string","description":"后台路由路径"}},"required":["path"]}`, `["admin"]`, 0, 0),
		"search_web": builtin("search_web", "联网搜索", "tool", "联网搜索并返回摘要与链接",
			`{"type":"object","properties":{"query":{"type":"string","description":"搜索关键词（≤100字）"}},"required":["query"]}`, allSurfaces, 1, 0),
		"knowledge_search": builtin("knowledge_search", "知识库检索", "tool", "在授权知识库中检索片段并返回引用",
			`{"type":"object","properties":{"query":{"type":"string","description":"检索问题"},"kb_ids":{"type":"array","description":"知识库ID列表","items":{"type":"string"}}},"required":["query"]}`, allSurfaces, 1, 0),
		"file_read": builtin("file_read", "读取文件内容", "tool", "读取本人上传文件（txt/md/csv/json/docx/xlsx 等）的文本内容",
			`{"type":"object","properties":{"file_id":{"type":"string","description":"文件ID"}},"required":["file_id"]}`, adminWebTask, 0, 0),
		"file_analyze": builtin("file_analyze", "报表与数据分析", "tool", "解析本人上传的 CSV/Excel/JSON 等数据文件，返回行列结构、字段统计（合计/均值/最大最小/缺失/高频值）与样例数据，用于报表分析",
			`{"type":"object","properties":{"file_id":{"type":"string","description":"文件ID"},"question":{"type":"string","description":"可选：分析关注点"}},"required":["file_id"]}`, adminWebTask, 0, 0),
		"save_memory": builtin("save_memory", "记住一条信息", "tool", "保存一条用户记忆",
			`{"type":"object","properties":{"content":{"type":"string","description":"记忆内容"},"category":{"type":"string","description":"分类"}},"required":["content"]}`, adminWeb, 2, 1),
		"write_artifact": builtin("write_artifact", "生成文档/报表产物", "tool", "生成可预览与下载的文档或报表产物文件（markdown/html/docx/csv/json/text/pdf 及 css/js/py 等代码文本），title 支持相对目录（如 css/reset.css、js/utils.js），多文件项目请按目录结构逐个生成，无需再用 .txt 代替其他扩展名",
			`{"type":"object","properties":{"title":{"type":"string","description":"产物文件名，可含相对目录路径（如 index.html、css/style.css、js/main.js），禁止绝对路径与 .."},"artifact_type":{"type":"string","enum":["markdown","html","docx","table","json","text","pdf"],"description":"产物类型；title 已带扩展名时可省略"},"content":{"type":"string","description":"完整文件内容（文档/报表文本）"}},"required":["title","content"]}`, adminWebTask, 1, 0),
		"project_file_list": builtin("project_file_list", "项目文件树", "tool", "列出当前项目工作区的文件树（路径/类型/大小/版本），可选按子目录过滤；项目内多轮开发前先调用它了解现状",
			`{"type":"object","properties":{"path":{"type":"string","description":"可选：只列出该子目录下的文件（如 css）"}}}`, adminWebTask, 0, 0),
		"project_file_read": builtin("project_file_read", "读取项目文件", "tool", "按路径读取当前项目工作区内的文件内容（如 css/style.css），用于修改前查看现状",
			`{"type":"object","properties":{"path":{"type":"string","description":"项目内相对路径（如 index.html、css/style.css）"}},"required":["path"]}`, adminWebTask, 0, 0),
		"project_file_delete": builtin("project_file_delete", "删除项目文件", "tool", "按路径删除当前项目工作区内的文件；重构/清理项目结构时使用，删除前应与用户确认",
			`{"type":"object","properties":{"path":{"type":"string","description":"项目内相对路径"}},"required":["path"]}`, adminWebTask, 2, 1),
		"write_pdf": builtin("write_pdf", "生成 PDF 文档", "tool", "把 markdown/HTML 内容渲染为 PDF 产物文件（支持中文），用于正式文档导出",
			`{"type":"object","properties":{"title":{"type":"string","description":"PDF 文件名（可含 .pdf 扩展名）"},"content":{"type":"string","description":"完整文档内容（markdown 或 HTML）"}},"required":["title","content"]}`, adminWebTask, 1, 0),
		"run_code": builtin("run_code", "执行代码", "tool", "在 Docker 沙盒中执行 Python 代码",
			`{"type":"object","required":["language","code"],"properties":{"language":{"type":"string","enum":["python"]},"code":{"type":"string"},"files":{"type":"array","items":{"type":"string"}}}}`, `["task","flow"]`, 2, 0),
	}
	return defs
}

// DiscoveryDefinitions returns built-in plus MCP connector and whitelisted MCP
// definitions (before ai_tool operational overrides).
func (Registry) DiscoveryDefinitions(ctx context.Context) map[string]Definition {
	defs := (Registry{}).BuiltinDefinitions()
	for _, def := range (Registry{}).externalMCPDefinitions(ctx, ToolContext{}) {
		if _, exists := defs[def.Str("code", "")]; !exists {
			defs[def.Str("code", "")] = def
		}
	}
	for _, def := range (Registry{}).whitelistedMCPDefinitions() {
		if _, exists := defs[def.Str("code", "")]; !exists {
			defs[def.Str("code", "")] = def
		}
	}
	return defs
}

// whitelistedMCPDefinitions exposes plugin-whitelisted MCP tools (mcp:<name>)
// declared in business plugins' config/ai.json (or config/ai.php) and
// registered in core/mcp, gated by aicfg.MCPToolAllowed and the static policy.
func (Registry) whitelistedMCPDefinitions() map[string]Definition {
	out := map[string]Definition{}
	cfg := aicfg.Static()
	if !cfg.MCP.Enabled {
		return out
	}
	surfaces := cfg.MCP.Surfaces
	if len(surfaces) == 0 {
		surfaces = []string{"admin"}
	}
	surfacesJSON, _ := json.Marshal(surfaces)
	allowed := map[string]bool{}
	for _, name := range aicfg.MCPAllowedNames() {
		allowed[name] = true
	}
	if len(allowed) == 0 {
		return out
	}
	catalog := map[string]coremcp.Descriptor{}
	for _, entry := range coremcp.Catalog() {
		catalog[entry.Name] = entry
	}
	for name := range allowed {
		entry, ok := catalog[name]
		if !ok {
			continue
		}
		if !aicfg.MCPToolAllowed(mcpPluginKey(entry.Source), name) {
			continue
		}
		title := entry.Title
		if title == "" {
			title = entry.Name
		}
		schema := support.JSONString(entry.InputSchema)
		if schema == "" {
			schema = `{"type":"object","properties":{}}`
		}
		code := "mcp:" + name
		out[code] = Definition{
			"code": code, "name": title, "kind": "tool", "source": "mcp",
			"description": entry.Description,
			"schema_json": schema,
			"risk_level":  1, "permission_code": "", "requires_confirm": 0,
			"surfaces_json": string(surfacesJSON), "status": 1,
			"mcp_permission": entry.Permission, "mcp_source": entry.Source,
		}
	}
	return out
}

// DeclaredMCPDefinitions returns MCP tool definitions exposed by business
// plugins' config/ai declarations, for diagnostics and tests.
func DeclaredMCPDefinitions() map[string]Definition {
	return (Registry{}).whitelistedMCPDefinitions()
}

func mcpPluginKey(source string) string {
	for _, prefix := range []string{"plugin/", "plugin:"} {
		if strings.HasPrefix(source, prefix) {
			return strings.TrimPrefix(source, prefix)
		}
	}
	return ""
}

// externalMCPDefinitions discovers tools from enabled ai_mcp_connector rows
// owned by the caller (mirroring McpConnectorService::toolsForContext).
func (Registry) externalMCPDefinitions(ctx context.Context, tc ToolContext) map[string]Definition {
	out := map[string]Definition{}
	if tc.UserType == "guest" || tc.UserID <= 0 {
		return out
	}
	q := db.Table("ai_mcp_connector").WhereEq("user_type", tc.UserType).
		WhereEq("user_id", tc.UserID).WhereNull("deleted_at").WhereEq("status", 1)
	if tc.UserType == "guest" {
		q = q.WhereEq("visitor_id", tc.VisitorID)
	}
	rows, err := q.OrderByDesc("id").Get[models.MCPConnector](ctx)
	if err != nil {
		return out
	}
	selected := map[string]bool{}
	for _, id := range tc.ConnectorIDs {
		if id = strings.TrimSpace(id); id != "" {
			selected[id] = true
		}
	}
	for _, row := range rows {
		cid := strconv.FormatInt(row.ID, 10)
		if len(selected) > 0 && !selected[cid] {
			continue
		}
		var tools []support.MCPTool
		_ = support.ParseJSON(support.StrOf(row.ToolsJSON), &tools)
		for _, t := range tools {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				continue
			}
			sum := sha1.Sum([]byte(name))
			code := "extmcp:" + cid + ":" + hex.EncodeToString(sum[:])[:10]
			schema, _ := json.Marshal(t.InputSchema)
			if len(t.InputSchema) == 0 {
				schema = []byte(`{"type":"object","properties":{}}`)
			}
			desc := truncateRunes(t.Description, 500)
			out[code] = Definition{
				"code": code,
				"name": truncateRunes(row.Name, 80) + " · " + truncateRunes(name, 48),
				"kind": "tool", "source": "external_mcp", "description": desc,
				"schema_json": string(schema), "permission_code": "",
				"risk_level": 1, "requires_confirm": 0,
				"surfaces_json": `["admin","web","task","flow"]`, "status": 1,
				"mcp_connector_id": cid, "mcp_tool_name": name,
				"mcp_connector_name": row.Name,
			}
		}
	}
	return out
}

// SyncDiscovered syncs discovered definitions into ai_tool, keeping operational
// overrides (mirroring AiToolRegistry::syncDiscovered).
func (Registry) SyncDiscovered(ctx context.Context) {
	defs := (Registry{}).DiscoveryDefinitions(ctx)
	rows, err := db.Table("ai_tool").Get[models.Tool](ctx)
	if err == nil {
		for _, row := range rows {
			def, ok := defs[row.Code]
			if !ok {
				if row.Source == "plugin" || row.Source == "mcp" {
					if row.Status == 1 {
						_, _ = db.Table("ai_tool").WhereEq("id", row.ID).Update(ctx, db.Values{"status": 0, "updated_at": support.NowUnix()})
					}
				}
				continue
			}
			vals := db.Values{
				"name": def.Str("name", row.Code), "kind": def.Str("kind", "tool"),
				"source": def.Str("source", "builtin"), "description": def.Str("description", ""),
				"schema_json":   def.Str("schema_json", "{}"),
				"surfaces_json": def.Str("surfaces_json", "[]"),
				"updated_at":    support.NowUnix(),
			}
			if def.Str("source", "") == "builtin" {
				vals["permission_code"] = def.Str("permission_code", "")
				vals["risk_level"] = def.Int("risk_level", 0)
				vals["requires_confirm"] = def.Int("requires_confirm", 0)
			} else if row.PermissionCode == "" {
				vals["permission_code"] = def.Str("permission_code", "")
			}
			_, _ = db.Table("ai_tool").WhereEq("id", row.ID).Update(ctx, vals)
			delete(defs, row.Code)
		}
	}
	now := support.NowUnix()
	for code, def := range defs {
		_ = db.Table("ai_tool").Insert(ctx, db.Values{
			"id": snowflake.Next(), "tenant_id": 0, "code": code,
			"name": def.Str("name", code), "kind": def.Str("kind", "tool"),
			"source": def.Str("source", "builtin"), "description": def.Str("description", ""),
			"schema_json":      def.Str("schema_json", "{}"),
			"permission_code":  def.Str("permission_code", ""),
			"risk_level":       def.Int("risk_level", 0),
			"requires_confirm": def.Int("requires_confirm", 0),
			"surfaces_json":    def.Str("surfaces_json", "[]"), "status": 1,
			"created_at": now, "updated_at": now,
		})
	}
}

// All returns every definition merged with ai_tool operational overrides.
func (Registry) All(ctx context.Context) map[string]Definition {
	defs := (Registry{}).DiscoveryDefinitions(ctx)
	rows, err := db.Table("ai_tool").WhereNull("deleted_at").Get[models.Tool](ctx)
	if err != nil {
		return defs
	}
	for _, row := range rows {
		def, ok := defs[row.Code]
		if !ok {
			continue
		}
		def["status"] = row.Status
		if row.RiskLevel > int64(def.Int("risk_level", 0)) {
			def["risk_level"] = row.RiskLevel
		}
		if row.RequiresConfirm > int64(def.Int("requires_confirm", 0)) {
			def["requires_confirm"] = row.RequiresConfirm
		}
		if row.PermissionCode != "" {
			def["permission_code"] = row.PermissionCode
		}
		if row.SurfacesJSON != "" {
			def["surfaces_json"] = row.SurfacesJSON
		}
		def["remark"] = support.StrOf(row.Remark)
		def["id"] = strconv.FormatInt(row.ID, 10)
		defs[row.Code] = def
	}
	return defs
}

// Get returns one merged definition or nil.
func (r Registry) Get(ctx context.Context, code string) Definition {
	return r.All(ctx)[code]
}

// ForSurface filters definitions available on one surface for one caller.
func (r Registry) ForSurface(ctx context.Context, surface string, tc ToolContext, opts Options) map[string]Definition {
	defs := r.All(ctx)
	for code, def := range (Registry{}).externalMCPDefinitions(ctx, tc) {
		if _, exists := defs[code]; !exists {
			defs[code] = def
		}
	}
	exclude := map[string]bool{}
	for _, code := range opts.ExcludeCodes {
		exclude[code] = true
	}
	only := map[string]bool{}
	for _, code := range opts.ToolCodes {
		only[code] = true
	}
	out := map[string]Definition{}
	for code, def := range defs {
		if def.Int("status", 1) != 1 {
			continue
		}
		if !def.ContainsSurface(surface) {
			continue
		}
		if def.Str("kind", "tool") != "tool" {
			continue
		}
		if def.Str("source", "") == "mcp" {
			pluginKey := mcpPluginKey(def.Str("mcp_source", ""))
			rawName := strings.TrimPrefix(code, "mcp:")
			if !aicfg.MCPToolAllowed(pluginKey, rawName) && !aicfg.MCPToolAllowed(pluginKey, code) {
				continue
			}
		}
		if exclude[code] || (len(only) > 0 && !only[code]) {
			continue
		}
		perm := def.Str("permission_code", "")
		if perm != "" && !hasPermission(tc.Permissions, perm) {
			continue
		}
		if code == "run_code" {
			if aset.Get(ctx, "sandbox_enabled", "0") != "1" {
				continue
			}
			if surface == "task" && aset.Get(ctx, "sandbox_in_task", "0") != "1" {
				continue
			}
			if surface == "flow" && aset.Get(ctx, "sandbox_in_flow", "0") != "1" {
				continue
			}
		}
		out[code] = def
	}
	return out
}

// Specs converts surface-filtered definitions into LLM tool specs. The
// returned map pairs each LLM function name with its internal tool code.
func (r Registry) Specs(ctx context.Context, surface string, tc ToolContext, opts Options) ([]llm.ToolSpec, map[string]string) {
	defs := r.ForSurface(ctx, surface, tc, opts)
	codes := make([]string, 0, len(defs))
	for code := range defs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	specs := make([]llm.ToolSpec, 0, len(codes))
	nameToCode := map[string]string{}
	for _, code := range codes {
		def := defs[code]
		name := NeuronNameOf(code)
		nameToCode[name] = code
		specs = append(specs, llm.ToolSpec{
			Name:        name,
			Description: strings.TrimSpace(def.Str("name", code) + "：" + def.Str("description", "")),
			Parameters:  def.Schema(),
		})
	}
	return specs, nameToCode
}

// ResolveCode maps an LLM function name (or raw code) to an internal tool code.
func (r Registry) ResolveCode(ctx context.Context, surface string, tc ToolContext, nameOrCode string) string {
	defs := r.ForSurface(ctx, surface, tc, Options{})
	if _, ok := defs[nameOrCode]; ok {
		return nameOrCode
	}
	for code := range defs {
		if NeuronNameOf(code) == nameOrCode {
			return code
		}
	}
	return nameOrCode
}

func hasPermission(permissions []string, required string) bool {
	for _, p := range permissions {
		if p == "*" || p == required {
			return true
		}
	}
	return false
}

// Executor executes one tool call with permission, surface, sandbox, confirmation
// and risk checks, recording an audit log entry (like AiToolExecutor).
type Executor struct {
	Registry Registry
}

func (e Executor) Execute(ctx context.Context, code string, args map[string]any, tc ToolContext) (Result, error) {
	if args == nil {
		args = map[string]any{}
	}
	var def Definition
	if strings.HasPrefix(code, "extmcp:") {
		def = (Registry{}).externalMCPDefinitions(ctx, tc)[code]
	} else {
		def = e.Registry.Get(ctx, code)
	}
	if def == nil {
		return Result{}, fmt.Errorf("工具不存在：%s", code)
	}
	if def.Int("status", 1) != 1 {
		return Result{Status: "failed", Summary: "工具已停用", Error: "ai_tool_disabled"}, nil
	}
	if !def.ContainsSurface(tc.Surface) {
		return Result{Status: "failed", Summary: "当前场景不可用该工具", Error: "ai_tool_unavailable"}, nil
	}
	perm := def.Str("permission_code", "")
	if perm != "" && !hasPermission(tc.Permissions, perm) {
		(support.AuditLogger{}).Log(ctx, "tool."+code, "tool", code, args, "denied", 0, reqContext(tc), tc.ActorName, "ai_tool_denied")
		return Result{Status: "failed", Summary: "无权限使用该工具", Error: "ai_tool_denied"}, nil
	}
	if code == "run_code" {
		return e.runCode(ctx, args, tc)
	}
	if def.Int("requires_confirm", 0) == 1 && tc.ActionToken == "" && (tc.Surface == "admin" || tc.Surface == "web") {
		return Result{}, &ConfirmationRequired{ToolCode: code, Args: args}
	}
	started := time.Now()
	res, err := e.dispatch(ctx, code, args, tc, def)
	if err != nil {
		var confirm *ConfirmationRequired
		if errors.As(err, &confirm) {
			return Result{}, err
		}
		res = Result{Status: "failed", Summary: "工具执行失败：" + truncateRunes(err.Error(), 200), Error: "exception"}
	}
	status := "failed"
	if res.Status == "success" {
		status = "success"
	}
	(support.AuditLogger{}).Log(ctx, "tool."+code, "tool", code, args, status, time.Since(started).Milliseconds(), reqContext(tc), tc.ActorName, res.Error)
	return res, nil
}

func reqContext(tc ToolContext) support.AiRequestContext {
	return support.AiRequestContext{
		TenantID: tc.TenantID, Channel: tc.Channel, UserType: tc.UserType,
		UserID: tc.UserID, VisitorID: tc.VisitorID, RequestID: tc.RequestID,
		IP: tc.IP, UserAgent: tc.UserAgent, AllowedMenuIDs: tc.AllowedMenuIDs,
	}
}

func (e Executor) dispatch(ctx context.Context, code string, args map[string]any, tc ToolContext, def Definition) (Result, error) {
	switch def.Str("source", "builtin") {
	case "mcp":
		return e.callLocalMCP(ctx, code, args, tc, def)
	case "external_mcp":
		return e.callExternalMCP(ctx, def, args, tc)
	}
	switch code {
	case "cmd.help":
		lines := []string{}
		for c, d := range e.Registry.All(ctx) {
			if d.Str("kind", "") == "command" && d.Int("status", 1) == 1 {
				desc := d.Str("description", d.Str("name", c))
				lines = append(lines, "/"+c+" - "+desc)
			}
		}
		sort.Strings(lines)
		return Result{Status: "success", Summary: "可用命令：\n" + strings.Join(lines, "\n")}, nil
	case "cmd.me", "get_current_user":
		display := tc.ActorName
		if display == "" {
			display = tc.UserType + "#" + strconv.FormatInt(tc.UserID, 10)
		}
		raw, _ := json.Marshal(map[string]any{"user_type": tc.UserType, "user_id": tc.UserID, "display": display})
		return Result{Status: "success", Summary: string(raw)}, nil
	case "cmd.menus", "list_my_menus":
		return Result{Status: "success", Summary: e.menusText(ctx, support.StrOf(args["keyword"]), tc)}, nil
	case "cmd.page", "navigate_page":
		input := strings.TrimSpace(support.StrOf(args["path"]))
		if input == "" {
			return Result{Status: "failed", Summary: "缺少 path 参数"}, nil
		}
		pathVal, label := e.resolveMenuPath(ctx, input, tc)
		if pathVal == "" {
			return Result{Status: "failed", Summary: "未找到匹配的后台菜单「" + truncateRunes(input, 64) + "」，可用 /menus 查看可选菜单"}, nil
		}
		summary := "可跳转到 " + pathVal
		if label != "" {
			summary += "（" + label + "）"
		}
		return Result{Status: "success", Summary: summary, Data: map[string]any{"navigate": pathVal, "navigate_label": label}}, nil
	case "cmd.task", "cmd.agent":
		return Result{Status: "success", Summary: "该命令由前端本地处理"}, nil
	case "get_current_time":
		tz := support.StrOf(args["timezone"])
		if tz == "" {
			tz = "Asia/Shanghai"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			loc = time.Now().Location()
		}
		return Result{Status: "success", Summary: time.Now().In(loc).Format("2006-01-02 15:04:05")}, nil
	case "search_web":
		return e.searchWeb(ctx, args), nil
	case "knowledge_search":
		return e.knowledgeSearch(ctx, args), nil
	case "file_read":
		return e.fileRead(ctx, args, tc), nil
	case "file_analyze":
		return e.fileAnalyze(ctx, args, tc), nil
	case "save_memory":
		content := strings.TrimSpace(support.StrOf(args["content"]))
		if content == "" {
			return Result{Status: "failed", Summary: "记忆内容不能为空"}, nil
		}
		now := support.NowUnix()
		category := support.StrOf(args["category"])
		if category == "" {
			category = "fact"
		}
		_ = db.Table("ai_memory").Insert(ctx, db.Values{
			"id": snowflake.Next(), "tenant_id": tc.TenantID, "user_type": tc.UserType,
			"user_id": tc.UserID, "category": category,
			"content": truncateRunes(content, 500), "source_type": "tool",
			"status": 1, "created_at": now, "updated_at": now,
		})
		return Result{Status: "success", Summary: "已记住"}, nil
	case "write_artifact", "write_pdf":
		if code == "write_pdf" {
			args["artifact_type"] = "pdf"
		}
		return e.writeArtifact(ctx, args, tc), nil
	case "project_file_list":
		return e.projectFileList(ctx, args, tc), nil
	case "project_file_read":
		return e.projectFileRead(ctx, args, tc), nil
	case "project_file_delete":
		return e.projectFileDelete(ctx, args, tc), nil
	default:
		return Result{Status: "failed", Summary: "未实现的工具：" + code, Error: "ai_base_unimplemented"}, nil
	}
}

func (e Executor) ownedFile(ctx context.Context, id string, tc ToolContext) *models.File {
	if id == "" {
		return nil
	}
	row, err := db.Table("ai_file").WhereEq("id", id).First[models.File](ctx)
	if err != nil || row.ID == 0 {
		return nil
	}
	if tc.UserType == "admin" {
		return &row
	}
	if row.UserID != tc.UserID {
		return nil
	}
	if tc.UserType != "" && row.UserType != tc.UserType {
		return nil
	}
	if tc.UserType == "guest" && row.VisitorID != tc.VisitorID {
		return nil
	}
	return &row
}

func (e Executor) fileRead(ctx context.Context, args map[string]any, tc ToolContext) Result {
	f := e.ownedFile(ctx, support.StrOf(args["file_id"]), tc)
	if f == nil {
		return Result{Status: "failed", Summary: "文件不存在或无权限"}
	}
	text := support.StrOf(f.TextExtracted)
	abs := (support.ArtifactStorage{}).Abs(f.Path)
	if text == "" && (support.ArtifactStorage{}).Exists(f.Path) {
		if (support.FileText{}).Supports(f.Ext) {
			text = truncateRunes((support.FileText{}).Extract(abs, f.Ext), 2*1024*1024)
			if text != "" {
				_, _ = db.Table("ai_file").WhereEq("id", f.ID).Update(ctx, db.Values{
					"text_extracted": text, "parse_status": "ready", "updated_at": support.NowUnix(),
				})
			}
		}
	}
	if text == "" {
		return Result{Status: "failed", Summary: "文件尚未解析完成或暂不支持文本提取"}
	}
	header := fmt.Sprintf("[文件] %s（%s，%d 字节）", f.Name, f.Ext, f.Size)
	return Result{Status: "success", Summary: header + "\n" + truncateRunes(text, 6000)}
}

func (e Executor) fileAnalyze(ctx context.Context, args map[string]any, tc ToolContext) Result {
	f := e.ownedFile(ctx, support.StrOf(args["file_id"]), tc)
	if f == nil {
		return Result{Status: "failed", Summary: "文件不存在或无权限"}
	}
	abs := (support.ArtifactStorage{}).Abs(f.Path)
	if !(support.ArtifactStorage{}).Exists(f.Path) {
		return Result{Status: "failed", Summary: "文件已清理"}
	}
	ext := strings.ToLower(f.Ext)
	table := (support.FileText{}).TableRows(abs, ext, 5000)
	var summary string
	if len(table.Headers) > 0 {
		summary = (support.FileAnalysis{}).AnalyzeTable(f.Name, table)
	} else {
		text := support.StrOf(f.TextExtracted)
		if text == "" && (support.FileText{}).Supports(ext) {
			text = (support.FileText{}).Extract(abs, ext)
		}
		summary = (support.FileAnalysis{}).AnalyzeText(f.Name, text)
	}
	if question := strings.TrimSpace(support.StrOf(args["question"])); question != "" {
		summary = "分析关注点：" + question + "\n\n" + summary
	}
	return Result{
		Status: "success", Summary: truncateRunes(summary, 8000),
		Data: map[string]any{"file_id": strconv.FormatInt(f.ID, 10), "name": f.Name, "ext": ext},
	}
}

func (e Executor) searchWeb(ctx context.Context, args map[string]any) Result {
	key := aset.Get(ctx, "search_api_key", "")
	if key == "" {
		return Result{Status: "failed", Summary: "联网搜索未配置搜索 Key", Error: "not_configured"}
	}
	plain, _ := (support.SecretBox{}).Decrypt(key)
	query := truncateRunes(support.StrOf(args["query"]), 100)
	base := strings.TrimRight(aset.Get(ctx, "search_base_url", "https://api.bochaai.com"), "/")
	payload, _ := json.Marshal(map[string]any{"query": query, "count": 5})
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/v1/web-search", bytes.NewReader(payload))
	if err != nil {
		return Result{Status: "failed", Summary: "搜索服务不可用", Error: "search_unavailable"}
	}
	req.Header.Set("Authorization", "Bearer "+plain)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return Result{Status: "failed", Summary: "搜索服务不可用", Error: "search_unavailable"}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return Result{Status: "failed", Summary: "搜索服务不可用", Error: "search_unavailable"}
	}
	var decoded struct {
		Data struct {
			WebPages struct {
				Value []struct {
					Name    string `json:"name"`
					Snippet string `json:"snippet"`
					URL     string `json:"url"`
				} `json:"value"`
			} `json:"webPages"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &decoded)
	items := decoded.Data.WebPages.Value
	if len(items) == 0 {
		var alt struct {
			WebPages struct {
				Value []struct {
					Name    string `json:"name"`
					Snippet string `json:"snippet"`
					URL     string `json:"url"`
				} `json:"value"`
			} `json:"webPages"`
		}
		_ = json.Unmarshal(body, &alt)
		items = alt.WebPages.Value
	}
	lines := []string{}
	for i, it := range items {
		if i >= 5 {
			break
		}
		lines = append(lines, fmt.Sprintf("%d. %s - %s (%s)", i+1, it.Name, it.Snippet, it.URL))
	}
	if len(lines) == 0 {
		return Result{Status: "success", Summary: "未找到相关结果"}
	}
	return Result{Status: "success", Summary: strings.Join(lines, "\n")}
}

func (e Executor) knowledgeSearch(ctx context.Context, args map[string]any) Result {
	query := strings.TrimSpace(support.StrOf(args["query"]))
	if query == "" {
		return Result{Status: "failed", Summary: "缺少 query 参数"}
	}
	words := strings.Fields(query)
	q := db.Table("ai_knowledge_chunk")
	q = q.WhereGroup(func(sub *db.Query) *db.Query {
		sub = sub.WhereLike("content", "%"+query+"%", false)
		for _, w := range words {
			sub = sub.OrWhereLike("content", "%"+w+"%", false)
		}
		return sub
	})
	if ids := support.SliceOf(args["kb_ids"]); len(ids) > 0 {
		q = q.WhereIn("kb_id", support.ToInt64Slice(args["kb_ids"]))
	}
	rows, err := q.Limit(5).Get[models.KnowledgeChunk](ctx)
	if err != nil || len(rows) == 0 {
		return Result{Status: "success", Summary: "（未检索到相关资料）"}
	}
	lines := []string{}
	for i, r := range rows {
		lines = append(lines, fmt.Sprintf("[资料 %d] %s", i+1, truncateRunes(r.Content, 500)))
	}
	return Result{Status: "success", Summary: strings.Join(lines, "\n")}
}

func (e Executor) projectIDOfContext(ctx context.Context, tc ToolContext) int64 {
	if tc.ConversationID <= 0 {
		return 0
	}
	conv, err := db.Table("ai_conversation").WhereEq("id", tc.ConversationID).First[models.Conversation](ctx)
	if err != nil {
		return 0
	}
	return conv.ProjectID
}

var pathDotRe = regexp.MustCompile(`(^|/)\.\.?(/|$)`)
var pathSlashRe = regexp.MustCompile(`/+`)
var pathCtrlRe = regexp.MustCompile(`[\x00-\x1f]`)

func normalizeProjectPath(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	raw = strings.Trim(raw, "/")
	raw = pathDotRe.ReplaceAllString(raw, "/")
	raw = strings.ReplaceAll(raw, "..", "")
	raw = pathSlashRe.ReplaceAllString(raw, "/")
	raw = strings.TrimSpace(pathCtrlRe.ReplaceAllString(raw, ""))
	return strings.Trim(raw, "/")
}

func (e Executor) projectFileQuery(projectID int64, tc ToolContext) *db.Query {
	q := db.Table("ai_file").WhereEq("kind", "artifact").WhereEq("project_id", projectID).WhereNull("deleted_at")
	if tc.UserType != "admin" {
		q = q.WhereEq("user_type", tc.UserType).WhereEq("user_id", tc.UserID)
	}
	return q
}

func (e Executor) projectFileList(ctx context.Context, args map[string]any, tc ToolContext) Result {
	projectID := e.projectIDOfContext(ctx, tc)
	if projectID <= 0 {
		return Result{Status: "failed", Summary: "当前会话未归属项目，请先在项目下开启会话再使用项目工作区工具", Error: "ai_project_required"}
	}
	prefix := normalizeProjectPath(support.StrOf(args["path"]))
	q := e.projectFileQuery(projectID, tc).OrderBy("name")
	if prefix != "" {
		q = q.WhereLike("name", prefix+"/%", false)
	}
	rows, err := q.Get[models.File](ctx)
	if err != nil || len(rows) == 0 {
		msg := "项目工作区暂无文件，可直接用 write_artifact 按路径创建"
		if prefix != "" {
			msg = "目录 " + prefix + "/ 下暂无文件"
		}
		return Result{Status: "success", Summary: msg, Data: map[string]any{"items": []any{}}}
	}
	items := make([]map[string]any, 0, len(rows))
	lines := make([]string, 0, len(rows))
	for _, f := range rows {
		items = append(items, map[string]any{
			"path": f.Name, "ext": f.Ext, "size": f.Size, "version": f.Version,
			"updated_at": support.Int64Of(f.UpdatedAt),
		})
		lines = append(lines, fmt.Sprintf("%s (%s, %s, v%d)", f.Name, f.Ext, formatBytes(f.Size), f.Version))
	}
	return Result{
		Status:  "success",
		Summary: fmt.Sprintf("项目工作区共 %d 个文件：\n%s", len(items), strings.Join(lines, "\n")),
		Data:    map[string]any{"items": items},
	}
}

func formatBytes(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s + "B"
	}
	var parts []string
	for i := len(s); i > 0; i -= 3 {
		start := i - 3
		if start < 0 {
			start = 0
		}
		parts = append([]string{s[start:i]}, parts...)
	}
	return strings.Join(parts, ",") + "B"
}

func (e Executor) projectFileRead(ctx context.Context, args map[string]any, tc ToolContext) Result {
	projectID := e.projectIDOfContext(ctx, tc)
	if projectID <= 0 {
		return Result{Status: "failed", Summary: "当前会话未归属项目，请先在项目下开启会话再使用项目工作区工具", Error: "ai_project_required"}
	}
	p := normalizeProjectPath(support.StrOf(args["path"]))
	if p == "" {
		return Result{Status: "failed", Summary: "缺少文件路径 path"}
	}
	f, err := e.projectFileQuery(projectID, tc).WhereEq("name", truncateRunes(p, 255)).OrderByDesc("version").First[models.File](ctx)
	if err != nil || f.ID == 0 {
		return Result{Status: "failed", Summary: "项目内不存在文件：" + p, Error: "ai_file_not_found"}
	}
	raw, err := (support.ArtifactStorage{}).Read(f.Path)
	if err != nil {
		return Result{Status: "failed", Summary: "文件已被清理", Error: "ai_file_missing"}
	}
	content := string(raw)
	truncated := len([]rune(content)) > 60000
	return Result{
		Status:  "success",
		Summary: fmt.Sprintf("文件 %s（v%d，%s，%dB）内容：\n%s", p, f.Version, f.Ext, len(raw), truncateRunes(content, 60000)),
		Data:    map[string]any{"path": p, "version": f.Version, "truncated": truncated},
	}
}

func (e Executor) projectFileDelete(ctx context.Context, args map[string]any, tc ToolContext) Result {
	projectID := e.projectIDOfContext(ctx, tc)
	if projectID <= 0 {
		return Result{Status: "failed", Summary: "当前会话未归属项目，请先在项目下开启会话再使用项目工作区工具", Error: "ai_project_required"}
	}
	p := normalizeProjectPath(support.StrOf(args["path"]))
	if p == "" {
		return Result{Status: "failed", Summary: "缺少文件路径 path"}
	}
	f, err := e.projectFileQuery(projectID, tc).WhereEq("name", truncateRunes(p, 255)).OrderByDesc("version").First[models.File](ctx)
	if err != nil || f.ID == 0 {
		return Result{Status: "failed", Summary: "项目内不存在文件：" + p, Error: "ai_file_not_found"}
	}
	(support.ArtifactStorage{}).Delete(f.Path)
	_, _ = db.Table("ai_file").WhereEq("id", f.ID).Delete(ctx)
	touchProject(ctx, projectID)
	return Result{Status: "success", Summary: "已删除项目文件：" + p, Data: map[string]any{"path": p}}
}

func touchProject(ctx context.Context, projectID int64) {
	if projectID <= 0 {
		return
	}
	_, _ = db.Table("ai_project").WhereEq("id", projectID).Update(ctx, db.Values{"last_active_at": support.NowUnix()})
}

var artifactTypes = map[string][3]string{
	"markdown": {"md", "text/markdown; charset=utf-8", "markdown"},
	"md":       {"md", "text/markdown; charset=utf-8", "markdown"},
	"html":     {"html", "text/html; charset=utf-8", "html"},
	"htm":      {"htm", "text/html; charset=utf-8", "html"},
	"table":    {"csv", "text/csv; charset=utf-8", "table"},
	"csv":      {"csv", "text/csv; charset=utf-8", "table"},
	"json":     {"json", "application/json; charset=utf-8", "json"},
	"text":     {"txt", "text/plain; charset=utf-8", "text"},
	"txt":      {"txt", "text/plain; charset=utf-8", "text"},
	"docx":     {"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx"},
	"word":     {"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "docx"},
	"pdf":      {"pdf", "application/pdf", "pdf"},
	"css":      {"css", "text/css; charset=utf-8", "text"},
	"js":       {"js", "text/javascript; charset=utf-8", "text"},
	"ts":       {"ts", "text/plain; charset=utf-8", "text"},
	"py":       {"py", "text/plain; charset=utf-8", "text"},
	"xml":      {"xml", "text/xml; charset=utf-8", "text"},
	"yml":      {"yml", "text/plain; charset=utf-8", "text"},
	"yaml":     {"yaml", "text/plain; charset=utf-8", "text"},
	"sql":      {"sql", "text/plain; charset=utf-8", "text"},
	"sh":       {"sh", "text/plain; charset=utf-8", "text"},
	"svg":      {"svg", "image/svg+xml", "text"},
}

func (e Executor) writeArtifact(ctx context.Context, args map[string]any, tc ToolContext) Result {
	title := strings.TrimSpace(support.StrOf(args["title"]))
	if title == "" {
		title = strings.TrimSpace(support.StrOf(args["filename"]))
	}
	if title == "" {
		title = "产物"
	}
	title = normalizeProjectPath(title)
	if title == "" {
		title = "产物"
	}
	content := support.StrOf(args["content"])
	if content == "" {
		return Result{Status: "failed", Summary: "产物内容不能为空"}
	}
	extTitle := strings.ToLower(path.Ext(title))
	extTitle = strings.TrimPrefix(extTitle, ".")
	typ := strings.ToLower(strings.TrimSpace(support.StrOf(args["artifact_type"])))
	var ext, mime, artifactType string
	if info, ok := artifactTypes[typ]; ok {
		ext, mime, artifactType = info[0], info[1], info[2]
	} else if extTitle != "" {
		ext = extTitle
		mime = "text/plain; charset=utf-8"
		artifactType = "text"
		if info, ok := artifactTypes[extTitle]; ok {
			ext, mime, artifactType = info[0], info[1], info[2]
		}
	} else {
		ext, mime, artifactType = "md", "text/markdown; charset=utf-8", "markdown"
	}
	if extTitle == "" || !strings.HasSuffix(strings.ToLower(title), "."+ext) {
		base := title
		if extTitle != "" && len(title) > len(extTitle)+1 {
			base = title[:len(title)-len(extTitle)-1]
		}
		if base == "" {
			base = "产物"
		}
		title = base + "." + ext
	}
	title = truncateRunes(title, 255)
	binary := []byte(content)
	switch ext {
	case "docx":
		binary = support.DocxWriter(content)
	case "pdf":
		lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
		binary = support.PdfWriter(title, lines)
	}
	rel := fmt.Sprintf("runtime/ai/files/%d/artifacts/%s/%s_%s", tc.TenantID, time.Now().Format("200601"), support.RandomHex(6), title)
	if err := (support.ArtifactStorage{}).Put(rel, binary); err != nil {
		return Result{Status: "failed", Summary: "产物写入失败"}
	}
	var spaceID, projectID int64
	if tc.ConversationID > 0 {
		if conv, err := db.Table("ai_conversation").WhereEq("id", tc.ConversationID).First[models.Conversation](ctx); err == nil {
			spaceID, projectID = conv.SpaceID, conv.ProjectID
		}
	}
	var existing *models.File
	if projectID > 0 {
		if f, err := e.projectFileQuery(projectID, tc).WhereEq("name", title).OrderByDesc("version").First[models.File](ctx); err == nil && f.ID > 0 {
			existing = &f
		}
	} else if tc.ConversationID > 0 || tc.TaskID > 0 {
		q := db.Table("ai_file").WhereEq("kind", "artifact").WhereEq("name", title).WhereNull("deleted_at")
		if tc.ConversationID > 0 {
			q = q.WhereEq("conversation_id", tc.ConversationID)
		} else {
			q = q.WhereEq("task_id", tc.TaskID)
		}
		if f, err := q.OrderByDesc("version").First[models.File](ctx); err == nil && f.ID > 0 {
			existing = &f
		}
	}
	now := support.NowUnix()
	sourceDomain := "general"
	if projectID > 0 {
		sourceDomain = "project"
	}
	sum := sha256Hex(binary)
	metaJSON := fmt.Sprintf(`{"source":"tool","artifact_type":%q}`, artifactType)
	truncatedText := truncateRunes(content, 2*1024*1024)
	var fileID int64
	var version int64
	if existing != nil {
		oldVersion := existing.Version
		snapshotRel := (support.ArtifactStorage{}).VersionRel(existing.Path, int(oldVersion))
		if (support.ArtifactStorage{}).Copy(existing.Path, snapshotRel) == nil {
			_ = db.Table("ai_artifact_version").Insert(ctx, db.Values{
				"id": snowflake.Next(), "tenant_id": tc.TenantID, "file_id": existing.ID,
				"version": oldVersion, "path": snapshotRel, "size": existing.Size,
				"sha256": existing.Sha256, "change_note": "", "source": "tool",
				"created_at": now, "created_by": tc.UserID,
			})
		}
		version = oldVersion + 1
		vals := db.Values{
			"path": rel, "size": len(binary), "sha256": sum, "version": version,
			"space_id": spaceID, "project_id": projectID, "source_domain": sourceDomain,
			"last_access_at": now, "text_extracted": truncatedText,
			"meta_json": metaJSON, "updated_at": now,
		}
		if tc.ConversationID > 0 {
			vals["conversation_id"] = tc.ConversationID
		}
		_, _ = db.Table("ai_file").WhereEq("id", existing.ID).Update(ctx, vals)
		fileID = existing.ID
	} else {
		version = 1
		fileID = snowflake.Next()
		_ = db.Table("ai_file").Insert(ctx, db.Values{
			"id": fileID, "tenant_id": tc.TenantID, "user_type": tc.UserType,
			"user_id": tc.UserID, "visitor_id": tc.VisitorID,
			"conversation_id": tc.ConversationID, "name": title, "kind": "artifact",
			"artifact_type": artifactType, "mime": mime, "ext": ext, "size": len(binary),
			"path": rel, "sha256": sum, "space_id": spaceID, "project_id": projectID,
			"source_domain": sourceDomain, "version": 1, "last_access_at": now,
			"task_id": tc.TaskID, "step_id": tc.StepID,
			"text_extracted": truncatedText, "parse_status": "ready",
			"meta_json": metaJSON, "status": 1, "created_at": now, "updated_at": now,
		})
	}
	touchProject(ctx, projectID)
	var summary string
	if projectID > 0 {
		summary = fmt.Sprintf("已写入项目文件树：%s（file_id: %d，第 %d 版）。文件已同步到项目工作区，可直接在编辑器中打开。", title, fileID, version)
	} else {
		summary = fmt.Sprintf("已生成产物：%s（file_id: %d，第 %d 版）。可在产物列表中预览或下载。", title, fileID, version)
	}
	return Result{
		Status: "success", Summary: summary,
		Data: map[string]any{
			"file_id": strconv.FormatInt(fileID, 10), "name": title,
			"artifact_type": artifactType, "size": len(binary), "version": version,
		},
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (e Executor) runCode(ctx context.Context, args map[string]any, tc ToolContext) (Result, error) {
	enabled := aset.Get(ctx, "sandbox_enabled", "0") == "1" &&
		((tc.Surface == "task" && aset.Get(ctx, "sandbox_in_task", "0") == "1") ||
			(tc.Surface == "flow" && aset.Get(ctx, "sandbox_in_flow", "0") == "1"))
	if !enabled {
		return Result{Status: "failed", Summary: "沙盒执行未启用或运行时不可用", Error: "ai_tool_sandbox_disabled"}, nil
	}
	language := support.StrOf(args["language"])
	if language == "" {
		language = "python"
	}
	code := support.StrOf(args["code"])
	if language != "python" || code == "" || len(code) > 65536 {
		return Result{Status: "failed", Summary: "参数不合法：language 仅支持 python，code 1-64KB", Error: "invalid_args"}, nil
	}
	policy, _ := json.Marshal(map[string]any{
		"timeout_s":     aset.GetInt(ctx, "sandbox_timeout_s", 30),
		"memory_mb":     aset.GetInt(ctx, "sandbox_memory_mb", 256),
		"cpus":          aset.GetInt(ctx, "sandbox_cpus", 1),
		"pids_limit":    aset.GetInt(ctx, "sandbox_pids_limit", 64),
		"network":       false,
		"image":         aset.Get(ctx, "sandbox_python_image", "python:3.11-alpine"),
		"max_output_kb": aset.GetInt(ctx, "sandbox_max_output_kb", 100),
	})
	filesJSON, _ := json.Marshal(args["files"])
	source := "task"
	if tc.Surface == "flow" {
		source = "flow"
	}
	_ = db.Table("ai_sandbox_job").Insert(ctx, db.Values{
		"id": snowflake.Next(), "tenant_id": tc.TenantID, "source": source,
		"task_id": tc.TaskID, "task_step_id": tc.StepID, "flow_run_id": tc.FlowRunID,
		"flow_node_id": tc.FlowNodeID, "user_type": tc.UserType, "user_id": tc.UserID,
		"visitor_id": tc.VisitorID, "language": language, "code": code,
		"files_json": string(filesJSON), "policy_json": string(policy),
		"status": "queued", "request_id": tc.RequestID,
		"created_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	return Result{Status: "failed", Summary: "沙盒作业已入队，等待执行", Error: "ai_sandbox_pending"}, nil
}

// callLocalMCP runs a compiled-in MCP tool in-process, mirroring PHP
// AiMcpToolBridge::execute() without an HTTP loopback call.
func (e Executor) callLocalMCP(ctx context.Context, code string, args map[string]any, tc ToolContext, _ Definition) (Result, error) {
	name := strings.TrimPrefix(code, "mcp:")
	authorize := func(_ context.Context, required string) error {
		if required == "" {
			return nil
		}
		if required == "login" {
			if tc.UserID <= 0 {
				return coremcp.ErrForbidden
			}
			return nil
		}
		if !hasPermission(tc.Permissions, required) {
			return coremcp.ErrForbidden
		}
		return nil
	}
	out, err := coremcp.Invoke(ctx, name, args, authorize)
	if err != nil {
		if errors.Is(err, coremcp.ErrForbidden) {
			return Result{Status: "failed", Summary: "无权限使用该 MCP 工具", Error: "ai_tool_denied"}, nil
		}
		return Result{Status: "failed", Summary: "MCP 工具执行失败：" + truncateRunes(err.Error(), 200), Error: "exception"}, nil
	}
	text := support.JSONString(out)
	if text == "" {
		text = fmt.Sprint(out)
	}
	max := aicfg.Static().Limits["tool_output_max_chars"]
	if max <= 0 {
		max = 8000
	}
	data, _ := out.(map[string]any)
	if data == nil {
		data = map[string]any{"result": out}
	}
	return Result{Status: "success", Summary: truncateRunes(text, max), Data: data}, nil
}

func (e Executor) callExternalMCP(ctx context.Context, def Definition, args map[string]any, tc ToolContext) (Result, error) {
	cid := def.Str("mcp_connector_id", "")
	name := def.Str("mcp_tool_name", "")
	row, err := db.Table("ai_mcp_connector").WhereEq("id", cid).
		WhereEq("user_type", tc.UserType).WhereEq("user_id", tc.UserID).
		WhereNull("deleted_at").First[models.MCPConnector](ctx)
	if err != nil || row.ID == 0 {
		return Result{Status: "failed", Summary: "连接器不存在", Error: "ai_mcp_connector_not_found"}, nil
	}
	if row.Status != 1 {
		return Result{Status: "failed", Summary: "MCP 连接器已停用", Error: "mcp_connector_disabled"}, nil
	}
	var headers map[string]string
	rawHeaders := support.StrOf(row.HeadersJSON)
	if rawHeaders != "" {
		if (support.SecretBox{}).IsCipher(rawHeaders) {
			plain, err := (support.SecretBox{}).Decrypt(rawHeaders)
			if err == nil {
				rawHeaders = plain
			}
		}
		_ = json.Unmarshal([]byte(rawHeaders), &headers)
	}
	client := support.NewMCPClient(row.URL, headers, 20*time.Second)
	if _, err := client.Initialize(ctx); err != nil {
		return Result{Status: "failed", Summary: "MCP 连接器不可用：" + truncateRunes(err.Error(), 200), Error: "mcp_connector_error"}, nil
	}
	res := client.Call(ctx, name, args)
	return Result{Status: res.Status, Summary: res.Summary, Error: res.Error}, nil
}

func (e Executor) visibleMenus(ctx context.Context, tc ToolContext) *db.Query {
	q := db.Table("sys_menu").WhereEq("type", 2).WhereEq("enabled", 1)
	if tc.AllowedMenuIDs != nil {
		if len(tc.AllowedMenuIDs) == 0 {
			return nil
		}
		for _, id := range tc.AllowedMenuIDs {
			if id == "*" {
				return q
			}
		}
		return q.WhereIn("id", tc.AllowedMenuIDs)
	}
	// Without explicit allowed menu IDs, only super admins (permissions ["*"])
	// can resolve admin menus; otherwise deny to avoid leaking routes.
	if hasPermission(tc.Permissions, "*") {
		return q
	}
	return nil
}

type menuRow struct {
	ID    int64  `db:"id" json:"id"`
	Title string `db:"title" json:"title"`
	Path  string `db:"path" json:"path"`
	Sort  int64  `db:"sort" json:"sort"`
}

func (e Executor) menusText(ctx context.Context, keyword string, tc ToolContext) string {
	q := e.visibleMenus(ctx, tc)
	if q == nil {
		return "没有匹配的菜单"
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw != "" {
		q = q.WhereGroup(func(sub *db.Query) *db.Query {
			return sub.WhereLike("title", "%"+keyword+"%", false).OrWhereLike("path", "%"+keyword+"%", false)
		})
	}
	rows, err := q.OrderBy("sort").Limit(30).Get[menuRow](ctx)
	if err != nil || len(rows) == 0 {
		return "没有匹配的菜单"
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, r.Title+" "+r.Path)
	}
	return strings.Join(lines, "\n")
}

func (e Executor) resolveMenuPath(ctx context.Context, input string, tc ToolContext) (string, string) {
	input = strings.TrimSpace(input)
	if input == "" || strings.Contains(input, "://") || strings.HasPrefix(strings.ToLower(input), "javascript:") {
		return "", ""
	}
	q := e.visibleMenus(ctx, tc)
	if q == nil {
		return "", ""
	}
	rows, err := q.OrderBy("sort").Limit(500).Get[menuRow](ctx)
	if err != nil {
		return "", ""
	}
	normalized := "/" + strings.TrimLeft(input, "/")
	var exact *menuRow
	var fuzzy []menuRow
	for i := range rows {
		r := &rows[i]
		if r.Path == "" {
			continue
		}
		p := "/" + strings.TrimLeft(r.Path, "/")
		if p == normalized || (r.Title != "" && r.Title == input) {
			exact = r
			break
		}
		if r.Title != "" && strings.Contains(strings.ToLower(r.Title), strings.ToLower(input)) {
			fuzzy = append(fuzzy, *r)
		} else if normalized != "/" && strings.HasPrefix(p, normalized) {
			fuzzy = append(fuzzy, *r)
		}
	}
	hit := exact
	if hit == nil && len(fuzzy) == 1 {
		hit = &fuzzy[0]
	}
	if hit == nil {
		return "", ""
	}
	return "/" + strings.TrimLeft(hit.Path, "/"), hit.Title
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if max <= 0 || len(r) <= max {
		return s
	}
	return string(r[:max])
}

// Package mcpconnector implements the site-facing external MCP connector
// endpoints, mirroring PHP
// plugin/ai/app/api/controller/McpConnectorController.php.
package mcpconnector

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/common"
	"madong/plugin/ai/internal/service/mcp"
	"madong/plugin/ai/internal/support"
)

func memberID(r *web.Request) (int64, *web.Response) {
	info := support.NewContext(r, "web")
	if info.UserType != "member" || info.UserID <= 0 {
		return 0, common.FailCode(r, "请先登录", 401)
	}
	return info.UserID, nil
}

// ConnectorList answers GET /api/ai/mcp/connector/list.
func ConnectorList(r *web.Request) *web.Response {
	uid, deny := memberID(r)
	if deny != nil {
		return deny
	}
	items, err := (mcp.Service{}).ListForOwner(r.Context(), "member", uid, "")
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// ConnectorCreate answers POST /api/ai/mcp/connector/create.
func ConnectorCreate(r *web.Request) *web.Response {
	uid, deny := memberID(r)
	if deny != nil {
		return deny
	}
	item, err := (mcp.Service{}).Create(r.Context(), support.InputAll(r), "member", uid, "")
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", item)
}

// ConnectorUpdate answers POST /api/ai/mcp/connector/update.
func ConnectorUpdate(r *web.Request) *web.Response {
	uid, deny := memberID(r)
	if deny != nil {
		return deny
	}
	data := support.InputAll(r)
	item, err := (mcp.Service{}).Update(r.Context(), support.StrOf(data["id"]), data, "member", uid, "")
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", item)
}

// ConnectorDelete answers POST /api/ai/mcp/connector/delete.
func ConnectorDelete(r *web.Request) *web.Response {
	uid, deny := memberID(r)
	if deny != nil {
		return deny
	}
	data := support.InputAll(r)
	if err := (mcp.Service{}).Delete(r.Context(), support.StrOf(data["id"]), "member", uid, ""); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ConnectorTest answers POST /api/ai/mcp/connector/test.
func ConnectorTest(r *web.Request) *web.Response {
	uid, deny := memberID(r)
	if deny != nil {
		return deny
	}
	res, err := (mcp.Service{}).Test(r.Context(), support.InputAll(r), "member", uid, "")
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", res)
}

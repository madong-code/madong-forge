// Package assistant exposes the admin assistant endpoints (PHP
// app/adminapi/controller/AssistantController.php) backed by the shared chat
// service.
package assistant

import (
	"context"
	"strconv"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/chat"
	"madong/plugin/ai/internal/service/common"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

// Bootstrap answers GET /ai/assistant/bootstrap.
func Bootstrap(r *web.Request) *web.Response {
	data, err := chat.Bootstrap(r.Context())
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Conversations answers GET /ai/chat/conversations.
func Conversations(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.Conversations(r.Context(), info, support.InputAll(r), "admin", true)
	if err != nil {
		return chat.Fail(r, err)
	}
	return common.List(data["items"], support.Int64Of(data["total"]),
		support.IntOf(data["page_no"]), support.IntOf(data["page_size"]))
}

// Messages answers GET /ai/chat/messages.
func Messages(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.Messages(r.Context(), info, support.InputAll(r), "admin", true)
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Send answers POST /ai/chat/send.
func Send(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	in := support.InputAll(r)
	if !chat.AllowRate(r.Context(), info) {
		return chat.Fail(r, chat.ErrQuotaExceeded)
	}
	in["actor_name"] = (support.AuditLogger{}).ResolveActorName(r.Context(), "admin", "admin", info.UserID)
	perms, menuIDs := adminGrants(r.Context(), info.UserID)
	in["permissions"] = perms
	info.AllowedMenuIDs = menuIDs
	data, err := chat.SendMessage(r.Context(), info, in)
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Stop answers POST /ai/chat/stop.
func Stop(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.Stop(r.Context(), info, support.InputAll(r))
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Continue answers POST /ai/chat/continue.
func Continue(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	in := support.InputAll(r)
	perms, _ := adminGrants(r.Context(), info.UserID)
	in["permissions"] = perms
	data, err := chat.Continue(r.Context(), info, in)
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// ActionDecide answers POST /ai/action/decide on the admin surface.
func ActionDecide(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.Decide(r.Context(), info, support.InputAll(r))
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Pin answers POST /ai/chat/pin.
func Pin(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	if err := chat.Pin(r.Context(), info, support.InputAll(r), "admin"); err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// Rename answers POST /ai/chat/rename.
func Rename(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	if err := chat.Rename(r.Context(), info, support.InputAll(r), "admin"); err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ConversationDelete answers DELETE /ai/chat/conversation/{id}.
func ConversationDelete(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	id := r.PathValue("id")
	if id == "" {
		id = r.RouteField("id")
	}
	if err := chat.ConversationDelete(r.Context(), info, id, "admin"); err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ConversationsBatchDelete answers POST /ai/chat/conversations/batch-delete.
func ConversationsBatchDelete(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	data, err := chat.ConversationsBatchDelete(r.Context(), info, support.InputAll(r), "admin")
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Upload answers POST /ai/chat/upload.
func Upload(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	var form struct {
		File *web.Upload `json:"file"`
	}
	if err := r.BindInto(&form); err != nil || form.File == nil {
		return chat.Fail(r, chat.ErrMissingFile)
	}
	data, err := chat.Upload(r.Context(), info, form.File)
	if err != nil {
		return chat.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// adminGrants resolves the admin's permission codes and allowed menu IDs
// (PHP CurrentUser::isSuperAdmin() / getPermissions()).
func adminGrants(ctx context.Context, adminID int64) ([]string, []string) {
	if adminID <= 0 {
		return []string{"*"}, []string{"*"}
	}
	row, err := aistore.Table("sys_admin").Select("is_super").WhereEq("id", adminID).First[struct {
		IsSuper int64 `db:"is_super"`
	}](ctx)
	if err == nil && row.IsSuper == 1 {
		return []string{"*"}, []string{"*"}
	}
	roleIDs, err := aistore.Table("sys_admin_role").WhereEq("admin_id", adminID).Pluck[int64](ctx, "role_id")
	if err != nil || len(roleIDs) == 0 {
		return []string{}, []string{}
	}
	menuIDs, err := aistore.Table("sys_role_menu").WhereIn("role_id", roleIDs).Pluck[int64](ctx, "menu_id")
	if err != nil || len(menuIDs) == 0 {
		return []string{}, []string{}
	}
	ids := make([]string, 0, len(menuIDs))
	for _, id := range menuIDs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	codes, err := aistore.Table("sys_menu").WhereIn("id", menuIDs).WhereEq("enabled", 1).
		WhereNotNull("code").WhereNe("code", "").Pluck[string](ctx, "code")
	if err != nil {
		codes = []string{}
	}
	return codes, ids
}

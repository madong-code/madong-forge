// Package chat exposes the site-facing chat endpoints (PHP
// app/api/controller/ChatController.php) for members and enabled guests.
package chat

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	chatsvc "madong/plugin/ai/internal/service/chat"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

// webContext mirrors PHP BaseController::webContext: logged-in members use
// their user ID; anonymous visitors require guest_enabled=1 and a valid
// visitor_id (header x-visitor-id or query visitor_id).
func webContext(r *web.Request) (support.AiRequestContext, bool) {
	info := support.NewContext(r, "web")
	if info.UserType == "member" && info.UserID > 0 {
		return info, true
	}
	if aset.Get(r.Context(), "guest_enabled", "0") != "1" || info.VisitorID == "" {
		return info, false
	}
	return info, true
}

func loginRequired(r *web.Request) *web.Response {
	return common.FailCode(r, "请先登录", 401)
}

// Send answers POST /ai/chat/send (web surface).
func Send(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	if !chatsvc.AllowRate(r.Context(), info) {
		return chatsvc.Fail(r, chatsvc.ErrQuotaExceeded)
	}
	in := support.InputAll(r)
	in["permissions"] = []string{}
	data, err := chatsvc.SendMessage(r.Context(), info, in)
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Stop answers POST /ai/chat/stop (web surface).
func Stop(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	data, err := chatsvc.Stop(r.Context(), info, support.InputAll(r))
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Conversations answers GET /ai/chat/conversations (web surface).
func Conversations(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	data, err := chatsvc.Conversations(r.Context(), info, support.InputAll(r), "web", false)
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return common.List(data["items"], support.Int64Of(data["total"]),
		support.IntOf(data["page_no"]), support.IntOf(data["page_size"]))
}

// Messages answers GET /ai/chat/messages (web surface).
func Messages(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	data, err := chatsvc.Messages(r.Context(), info, support.InputAll(r), "web", false)
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Rename answers POST /ai/chat/rename (web surface).
func Rename(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	if err := chatsvc.Rename(r.Context(), info, support.InputAll(r), "web"); err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// Pin answers POST /ai/chat/pin (web surface).
func Pin(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	if err := chatsvc.Pin(r.Context(), info, support.InputAll(r), "web"); err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ConversationDelete answers DELETE /ai/chat/conversation/{id} (web surface).
func ConversationDelete(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	id := r.PathValue("id")
	if id == "" {
		id = r.RouteField("id")
	}
	if err := chatsvc.ConversationDelete(r.Context(), info, id, "web"); err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// ActionDecide answers POST /ai/action/decide (web surface).
func ActionDecide(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	data, err := chatsvc.Decide(r.Context(), info, support.InputAll(r))
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

// Continue answers POST /ai/chat/continue (web surface).
func Continue(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return loginRequired(r)
	}
	in := support.InputAll(r)
	in["permissions"] = []string{}
	data, err := chatsvc.Continue(r.Context(), info, in)
	if err != nil {
		return chatsvc.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", data)
}

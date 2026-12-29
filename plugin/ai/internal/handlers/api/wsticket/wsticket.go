// Package wsticket implements the site-facing WebSocket ticket endpoint,
// mirroring PHP plugin/ai/app/api/controller/WsTicketController.php.
package wsticket

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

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

// Ticket answers POST /api/ai/ws/ticket: issues a one-time WS upgrade ticket
// for a logged-in member or an enabled guest with a valid visitor ID.
func Ticket(r *web.Request) *web.Response {
	if _, ok := webContext(r); !ok {
		return common.FailCode(r, "请先登录", 401)
	}
	payload, err := (support.WsTicketService{}).Issue(r.Context(), support.NewContext(r, "web"))
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", payload)
}

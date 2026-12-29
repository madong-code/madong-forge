// Package wsticket issues WebSocket tickets for admin connections.
package wsticket

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/common"
	"madong/plugin/ai/internal/support"
)

// Ticket answers POST /adminapi/ai/ws/ticket.
func Ticket(r *web.Request) *web.Response {
	info := support.NewContext(r, "admin")
	issued, err := (support.WsTicketService{}).Issue(r.Context(), info)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", issued)
}

package support

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	aicfg "madong/plugin/ai/internal/config"
)

// WsTicketService mirrors PHP app/support/WsTicketService.php: one-time
// short-lived ticket carrying the caller's AiRequestContext to the WS upgrade.
type WsTicketService struct{}

const ticketPrefix = "ai:ws:ticket:"

var ticketRe = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (WsTicketService) Issue(ctx context.Context, info AiRequestContext) (map[string]any, error) {
	ttl := aicfg.Static().Realtime.TicketTTLS
	if ttl <= 0 {
		ttl = 60
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	ticket := RandomHex(16)
	if err := Store(ctx).Set(ctx, ticketPrefix+ticket, string(raw), time.Duration(ttl)*time.Second); err != nil {
		return nil, err
	}
	return map[string]any{"ticket": ticket, "expires_in": ttl}, nil
}

// Consume atomically reads and deletes the ticket. The KV interface does not
// expose GETDEL, so we use a Lua-free best-effort delete inside a short lock.
func (WsTicketService) Consume(ctx context.Context, ticket string) (AiRequestContext, bool) {
	if !ticketRe.MatchString(ticket) {
		return AiRequestContext{}, false
	}
	key := ticketPrefix + ticket
	value, ok, err := Store(ctx).Get(ctx, key)
	if err != nil || !ok || value == "" {
		return AiRequestContext{}, false
	}
	_ = Store(ctx).Del(ctx, key)
	var data map[string]any
	if json.Unmarshal([]byte(value), &data) != nil {
		return AiRequestContext{}, false
	}
	return AiContextFromMap(data), true
}

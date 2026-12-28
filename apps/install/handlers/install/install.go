package install

import (
	"encoding/json"
	"go.laravel.com/web"
	svcinstall "madong/apps/install/services/install"
	"madong/core/foundation/sse"
)

// bridge adapts the local sse.Event to the framework's web.EventStream sender.
func bridge(send func(web.Event) error) svcinstall.Sender {
	return func(event sse.Event) error {
		payload, err := json.Marshal(event.Payload)
		if err != nil {
			payload = []byte(`{"error":"JSON encode error"}`)
		}

		return send(web.Event{Name: event.Name, Data: string(payload), ID: event.UUID})
	}
}

// Install answers GET/POST /install: the PHP SSE installer (create database,
// migrate, seed, create admin, write .env, write storage/install.lock).
// Register the route with Timeout(0) so the stream is not cancelled.
func Install(r *web.Request) *web.Response {
	body := readBody(r)

	return web.EventStream{
		Stream: func(send func(web.Event) error) error {
			return svcinstall.Run(r.Context(), body, bridge(send))
		},
		WithoutEndEvent: true,
	}.Response()
}

package plugin

import (
	"encoding/json"
	"go.laravel.com/web"
	"madong/core/foundation/sse"
	coreplugin "madong/core/plugin"
)

// bridge adapts the engine's sse.Event stream to the framework's
// EventStream sender: the PHP payload JSON rides verbatim as the data
// string, the event name and UUID cross over unchanged. The framework
// writes "event:/data:/id:" frames with flush per event — the wire contract
// the PHP Sse tool kept.
func bridge(send func(web.Event) error) coreplugin.Sender {
	return func(event sse.Event) error {
		payload, err := json.Marshal(event.Payload)
		if err != nil {
			payload = []byte(`{"error":"JSON encode error"}`)
		}

		return send(web.Event{Name: event.Name, Data: string(payload), ID: event.UUID})
	}
}

// stream builds the SSE response for one engine pipeline. WithoutEndEvent
// keeps the frame sequence identical to the PHP generator (which never sent
// a trailing "</stream>").
func stream(r *web.Request, produce func(send coreplugin.Sender) error) *web.Response {
	return web.EventStream{
		Stream: func(send func(web.Event) error) error {
			return produce(bridge(send))
		},
		WithoutEndEvent: true,
	}.Response()
}

// Install answers GET /plugin/{key}/install: the install pipeline as an
// event stream. The route must register with Timeout(0).
func Install(r *web.Request) *web.Response {
	var input struct {
		Source string `json:"source"`
	}
	if err := r.QueryInto(&input); err != nil {
		return web.Fail(err)
	}

	if input.Source == "" {
		input.Source = "remote"
	}

	key := r.PathValue("key")
	engine := paths(r)

	return stream(r, func(send coreplugin.Sender) error {
		if input.Source == "release" {
			return coreplugin.InstallFromRelease(r.Context(), engine, key, send)
		}
		return coreplugin.Install(r.Context(), engine, key, input.Source, send)
	})
}

// Uninstall answers GET /plugin/{key}/uninstall.
func Uninstall(r *web.Request) *web.Response {
	key := r.PathValue("key")
	engine := paths(r)

	return stream(r, func(send coreplugin.Sender) error {
		return coreplugin.Uninstall(r.Context(), engine, key, send)
	})
}

// InstallDependencies answers GET /plugin/{key}/dependencies/install: the
// 补装 stream. The Go engine merges declarations (no composer/pnpm child
// process), matching the PHP force=true semantics minus the binary runs.
func InstallDependencies(r *web.Request) *web.Response {
	key := r.PathValue("key")
	engine := paths(r)

	return stream(r, func(send coreplugin.Sender) error {
		report, err := coreplugin.ReinstallDependencies(r.Context(), engine, key, send)
		if err != nil {
			return err
		}

		status, _ := report["status"].(string)

		return send(sse.Completed("依赖补装流程结束（状态："+status+"）", report, "", nil, nil))
	})
}

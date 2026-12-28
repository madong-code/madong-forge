// Package terminal serves /terminal/*, mirroring the PHP TerminalController
// with a safe, explicitly whitelisted command catalog persisted in sys_config.
// Only fixed argument vectors from the built-in catalog are ever passed to
// os/exec; user-supplied command strings and variables cannot reach a shell.
//
// Endpoints and permissions (no #[AllowAnonymous]):
//   - GET  /terminal           -> terminal:exec            (SSE event stream)
//   - GET  /terminal/commands  -> terminal:config:commands
//   - GET  /terminal/config    -> terminal:config:read
//   - POST/PUT /terminal/config -> terminal:config:update
//   - POST /terminal/execute   -> terminal:exec
package terminal

import (
	"encoding/json"
	"fmt"
	"go.laravel.com/config"
	"go.laravel.com/web"
	svcterminal "madong/apps/admin/services/devtools/terminal"
	"madong/apps/shared"
	"madong/core/foundation/envelope"
	"madong/core/foundation/sse"
	"os"
	"strconv"
)

func backendRoot(r *web.Request) string {
	if cfg := config.From(r); cfg != nil && cfg.App.BasePath != "" {
		return cfg.App.BasePath
	}
	dir, _ := os.Getwd()
	return dir
}

// sendEvent adapts the local sse.Event to the framework's EventStream sender.
// The PHP payload JSON rides verbatim as the data string, so the shared
// frontend's parseEvent(event.data) receives {data,event,uuid,extend,key,date}.
func sendEvent(send func(web.Event) error, event sse.Event) error {
	payload, err := json.Marshal(event.Payload)
	if err != nil {
		payload = []byte(`{"error":"JSON encode error"}`)
	}
	return send(web.Event{Name: event.Name, Data: string(payload), ID: event.UUID})
}

// Config answers GET /terminal/config.
func Config(r *web.Request) *web.Response {
	cfg, err := svcterminal.LoadConfig(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("获取配置成功", map[string]any{
		"enabled":             cfg.Enabled,
		"npm_package_manager": cfg.NpmPackageManager,
		"npm_registry":        cfg.NpmRegistry,
		"package_managers":    cfg.PackageManagers,
		"frontend_programs":   cfg.FrontendPrograms,
		"whitelist":           cfg.Whitelist,
	})
}

// SaveConfig answers POST/PUT /terminal/config. Only catalog keys are accepted
// into the whitelist, so a config write can never authorize a new command.
func SaveConfig(r *web.Request) *web.Response {
	ctx := r.Context()
	uid, _ := shared.RequestUserID(r)

	if err := svcterminal.SaveConfig(ctx, uid, func() (map[string]any, error) {
		var body map[string]any
		if err := r.BindInto(&body); err != nil {
			return nil, err
		}
		return body, nil
	}); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("配置更新成功", []any{})
}

// Commands answers GET /terminal/commands with the whitelisted catalog
// grouped in the PHP web.command_groups shape.
func Commands(r *web.Request) *web.Response {
	out, err := svcterminal.Commands(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("获取命令列表成功", out)
}

// UpdateConfig is an alias of SaveConfig kept for callers using the PHP
// controller method name.
func UpdateConfig(r *web.Request) *web.Response {
	return SaveConfig(r)
}

// Index answers GET /terminal (the PHP SSE endpoint) with the progress,
// completed, and error frames the shared admin terminal expects.
func Index(r *web.Request) *web.Response {
	key := r.URL.Query().Get("command")
	uuid := r.URL.Query().Get("uuid")
	extendText := r.URL.Query().Get("extend")
	var extend map[string]any
	if extendText != "" {
		_ = json.Unmarshal([]byte(extendText), &extend)
	}

	return web.EventStream{
		WithoutEndEvent: true,
		Stream: func(send func(web.Event) error) error {
			emit := func(event sse.Event) error {
				return sendEvent(send, event)
			}
			if key == "" || uuid == "" {
				return emit(sse.Error("参数错误：缺少command或uuid参数", nil, uuid, extend, nil))
			}

			// stage=connected switches the frontend task from Connecting to Executing.
			if err := emit(sse.Progress("连接成功", 5, map[string]any{"stage": "connected"}, uuid, extend, nil)); err != nil {
				return err
			}

			resolved, err := svcterminal.Resolve(r.Context(), key, backendRoot(r))
			if err != nil {
				return emit(sse.Error("执行失败："+err.Error(), nil, uuid, extend, nil))
			}

			if err := emit(sse.Progress(resolved.Display, 10, map[string]any{
				"stage": "before", "command": resolved.Display,
			}, uuid, extend, nil)); err != nil {
				return err
			}

			chunks := 0
			sink := func(chunk string) error {
				chunks++
				progress := min(90, 15+chunks*2)
				return emit(sse.Progress(chunk, progress, map[string]any{"stage": "output"}, uuid, extend, nil))
			}

			result, err := svcterminal.ExecuteResolved(r.Context(), resolved, sink)
			if err != nil {
				return emit(sse.Error("命令启动失败："+err.Error(), nil, uuid, extend, nil))
			}

			if err := emit(sse.Progress("退出代码: "+strconv.Itoa(result.ExitCode), 95, map[string]any{
				"stage": "after", "exitCode": result.ExitCode,
			}, uuid, extend, nil)); err != nil {
				return err
			}

			message := "Success"
			if !result.Success {
				message = fmt.Sprintf("执行失败，退出代码: %d", result.ExitCode)
			}
			return emit(sse.Completed(message, map[string]any{
				"success":  result.Success,
				"exitCode": result.ExitCode,
				"command":  resolved.Key,
			}, uuid, extend, nil))
		},
	}.Response()
}

// Exec is an alias of Index kept for callers using the PHP method name.
func Exec(r *web.Request) *web.Response {
	return Index(r)
}

// Execute answers POST /terminal/execute, matching the PHP
// executeSimple result shape plus captured output.
func Execute(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	key, _ := body["command_key"].(string)
	if key == "" {
		key, _ = body["command"].(string)
	}
	sessionUUID, _ := body["session_uuid"].(string)
	if key == "" {
		return envelope.FailMsg("命令不能为空")
	}

	result, err := svcterminal.RunWhitelisted(r.Context(), key)
	if err != nil {
		return envelope.SuccessMsg(err.Error(), map[string]any{
			"success":      false,
			"message":      err.Error(),
			"exitCode":     1,
			"command_key":  key,
			"session_uuid": sessionUUID,
		})
	}

	return envelope.SuccessMsg(result.Message, map[string]any{
		"success":      result.ExitCode == 0,
		"message":      result.Message,
		"exitCode":     result.ExitCode,
		"output":       result.Output,
		"command_key":  key,
		"session_uuid": sessionUUID,
	})
}

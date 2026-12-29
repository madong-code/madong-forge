// Package taskh implements the admin AI assistant task endpoints
// (PHP app/adminapi/controller/TaskController.php).
//
// Route / permission mapping (all require admin JWT, ai:assistant:use):
//
//	GET  /ai/task/list
//	GET  /ai/task/detail
//	POST /ai/task/create
//	POST /ai/task/cancel
//	POST /ai/task/delete
package taskh

import (
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/service/common"
	svctask "madong/plugin/ai/internal/service/task"
	"madong/plugin/ai/internal/support"
)

// TaskList answers GET /ai/task/list.
func TaskList(r *web.Request) *web.Response {
	page, limit := common.Page(r, 20, 100)
	items, total, err := (svctask.Runner{}).List(r.Context(), support.NewContext(r, "admin").UserID,
		r.URL.Query().Get("status"), r.URL.Query().Get("keyword"), page, limit)
	if err != nil {
		return common.Fail(r, err)
	}
	return common.List(items, total, page, limit)
}

// TaskDetail answers GET /ai/task/detail.
func TaskDetail(r *web.Request) *web.Response {
	id := r.URL.Query().Get("id")
	if id == "" {
		id = r.URL.Query().Get("task_id")
	}
	detail, err := (svctask.Runner{}).Detail(r.Context(), support.NewContext(r, "admin").UserID, id)
	if err != nil {
		return common.FailCode(r, err.Error(), 0)
	}
	return envelope.SuccessMsg("ok", detail)
}

// TaskCreate answers POST /ai/task/create.
func TaskCreate(r *web.Request) *web.Response {
	in := support.InputAll(r)
	adminID := support.NewContext(r, "admin").UserID
	input := svctask.CreateInput{
		AdminID:  adminID,
		Goal:     support.StrOf(in["goal"]),
		AgentID:  support.Int64Of(in["agent_id"]),
		ModelID:  support.Int64Of(in["model_id"]),
		TaskType: support.StrOf(in["task_type"]),
	}
	if raw, ok := in["max_steps"]; ok {
		input.MaxSteps = support.Int64Of(raw)
		input.HasMaxSet = true
	}
	taskID, convID, streamID, err := (svctask.Runner{}).Create(r.Context(), input)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"task_id":         taskID,
		"conversation_id": convID,
		"stream_id":       streamID,
	})
}

// TaskCancel answers POST /ai/task/cancel.
func TaskCancel(r *web.Request) *web.Response {
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	if id == "" {
		id = support.StrOf(in["task_id"])
	}
	if err := (svctask.Runner{}).Cancel(r.Context(), support.NewContext(r, "admin").UserID, id); err != nil {
		return common.FailCode(r, err.Error(), 0)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// TaskDelete answers POST /ai/task/delete.
func TaskDelete(r *web.Request) *web.Response {
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	if id == "" {
		id = support.StrOf(in["task_id"])
	}
	if err := (svctask.Runner{}).Delete(r.Context(), support.NewContext(r, "admin").UserID, id); err != nil {
		return common.FailCode(r, err.Error(), 0)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

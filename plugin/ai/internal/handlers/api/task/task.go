// Package taskh implements the site-facing task endpoints, mirroring PHP
// plugin/ai/app/api/controller/TaskController.php.
package taskh

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var taskTypes = []string{"general", "research", "writing", "data"}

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

func denyLogin(r *web.Request) *web.Response {
	return common.FailCode(r, "请先登录", 401)
}

func ownedQuery(q *aistore.Query, info support.AiRequestContext) *aistore.Query {
	return common.OwnerScope(q, info, false).WhereNull("deleted_at")
}

func rowMap(row any) map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func decodeArray(raw *string) []any {
	var out []any
	_ = support.ParseJSON(support.StrOf(raw), &out)
	if out == nil {
		out = []any{}
	}
	return out
}

func decodeObject(raw *string) map[string]any {
	var out map[string]any
	_ = support.ParseJSON(support.StrOf(raw), &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func queueName() string {
	q := aicfg.Static().Queue.Agent
	if q == "" {
		return "ai:agent"
	}
	return q
}

// TaskCreate answers POST /api/ai/task/create.
func TaskCreate(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	goal := strings.TrimSpace(support.StrOf(in["goal"]))
	if n := utf8.RuneCountInString(goal); n < 10 || n > 4000 {
		return common.FailCode(r, "任务目标需 10-4000 字", 0)
	}
	setting := aset.GetInt(ctx, "task_max_concurrent", 1)
	running, err := ownedQuery(aistore.Table("ai_task"), info).
		WhereIn("status", []string{"queued", "planning", "running"}).Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	if running >= setting {
		return common.Fail(r, errors.New("ai_task_limit_exceeded"))
	}
	agentID := support.Int64Of(in["agent_id"])
	var snapshotJSON any
	if agentID > 0 {
		agent, err := aistore.Table("ai_agent").WhereEq("id", agentID).WhereEq("status", 1).
			WhereNull("deleted_at").First[models.Agent](ctx)
		if err != nil || agent.ID == 0 || agent.Mode == "chat" {
			return common.FailCode(r, "专家不可用于任务", 0)
		}
		snapshot := map[string]any{
			"name":          agent.Name,
			"system_prompt": agent.SystemPrompt,
			"model_id":      agent.ModelID,
			"tool_codes":    decodeArray(agent.ToolCodesJSON),
			"kb_ids":        decodeArray(agent.KBIdsJSON),
			"params":        decodeObject(agent.ParamsJSON),
		}
		if raw, err := json.Marshal(snapshot); err == nil {
			snapshotJSON = string(raw)
		}
	}
	var conv models.Conversation
	if convID := strings.TrimSpace(support.StrOf(in["conversation_id"])); convID != "" {
		conv, _ = common.OwnerScope(aistore.Table("ai_conversation").WhereEq("id", support.Int64Of(convID)).
			WhereEq("channel", "web").WhereNull("deleted_at"), info, true).
			First[models.Conversation](ctx)
	}
	spaceID, projectID := int64(0), int64(0)
	if pid := support.Int64Of(in["project_id"]); pid > 0 {
		project, err := ownedQuery(aistore.Table("ai_project").WhereEq("id", pid), info).
			First[models.Project](ctx)
		if err == nil && project.ID > 0 {
			projectID = project.ID
			spaceID = project.SpaceID
		}
	}
	if conv.ID > 0 && projectID == 0 {
		spaceID = conv.SpaceID
		projectID = conv.ProjectID
	}
	now := support.NowUnix()
	title := runeCut(goal, 24)
	if conv.ID == 0 {
		convID := snowflake.Next()
		err = aistore.Table("ai_conversation").Insert(ctx, aistore.Values{
			"id": convID, "tenant_id": info.TenantID, "channel": "web",
			"user_type": info.UserType, "user_id": info.UserID, "visitor_id": info.VisitorID,
			"title": title, "agent_id": agentID, "agent_snapshot_json": snapshotJSON,
			"mode": "task", "source": "task",
			"space_id": spaceID, "project_id": projectID,
			"created_at": now, "updated_at": now,
			"created_by": info.UserID, "updated_by": info.UserID,
		})
		if err != nil {
			return common.Fail(r, err)
		}
		conv.ID = convID
	}
	taskType := support.StrOf(in["task_type"])
	if taskType == "" {
		taskType = "general"
	}
	if !inStrings(taskType, taskTypes) {
		taskType = "general"
	}
	maxSteps := int64(aset.GetInt(ctx, "task_max_steps", 12))
	if raw, ok := in["max_steps"]; ok {
		maxSteps = support.Int64Of(raw)
	}
	if maxSteps < 1 {
		maxSteps = 1
	}
	if maxSteps > 20 {
		maxSteps = 20
	}
	taskID := snowflake.Next()
	err = aistore.Table("ai_task").Insert(ctx, aistore.Values{
		"id": taskID, "tenant_id": info.TenantID, "conversation_id": conv.ID,
		"user_type": info.UserType, "user_id": info.UserID, "visitor_id": info.VisitorID,
		"agent_id": agentID, "agent_snapshot_json": snapshotJSON,
		"model_id": support.Int64Of(in["model_id"]),
		"title":    title, "goal": goal, "task_type": taskType,
		"status": "queued", "step_total": 0, "step_done": 0, "max_steps": maxSteps,
		"created_at": now, "updated_at": now,
		"created_by": info.UserID, "updated_by": info.UserID,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	taskIDStr := strconv.FormatInt(taskID, 10)
	payload, _ := json.Marshal(map[string]any{
		"type": "task", "task_id": taskIDStr, "tenant_id": 0, "request_id": "",
	})
	if err := support.Store(ctx).RPush(ctx, queueName(), string(payload)); err != nil {
		_, _ = aistore.Table("ai_task").WhereEq("id", taskID).Update(ctx, aistore.Values{
			"status": "failed", "error_msg": "队列服务不可用", "updated_at": support.NowUnix(),
		})
		return common.Fail(r, errors.New("ai_base_queue_failed"))
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"task_id":         taskIDStr,
		"conversation_id": strconv.FormatInt(conv.ID, 10),
		"stream_id":       "task:" + taskIDStr,
	})
}

// TaskList answers GET /api/ai/task/list.
func TaskList(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	q := ownedQuery(aistore.Table("ai_task"), info)
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		q = q.WhereEq("status", status)
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).
		Get[models.Task](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	convIDs := make([]int64, 0, len(rows))
	for _, t := range rows {
		if t.ConversationID > 0 {
			convIDs = append(convIDs, t.ConversationID)
		}
	}
	type convOwnership struct {
		ID        int64 `db:"id"`
		SpaceID   int64 `db:"space_id"`
		ProjectID int64 `db:"project_id"`
	}
	convMap := map[int64]convOwnership{}
	if len(convIDs) > 0 {
		convs, err := common.OwnerScope(aistore.Table("ai_conversation").WhereIn("id", convIDs).
			WhereNull("deleted_at"), info, false).
			Get[convOwnership](ctx)
		if err == nil {
			for _, c := range convs {
				convMap[c.ID] = c
			}
		}
	}
	items := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		item := rowMap(t)
		owner := convMap[t.ConversationID]
		item["space_id"] = owner.SpaceID
		item["project_id"] = owner.ProjectID
		items = append(items, item)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"items": items, "total": total, "page_no": page, "page_size": limit,
	})
}

// TaskDetail answers GET /api/ai/task/detail.
func TaskDetail(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("task_id"))
	}
	task, err := ownedQuery(aistore.Table("ai_task").WhereEq("id", support.Int64Of(id)), info).
		First[models.Task](ctx)
	if err != nil || task.ID == 0 {
		return common.FailCode(r, "任务不存在", 404)
	}
	steps, err := aistore.Table("ai_task_step").WhereEq("task_id", task.ID).
		OrderBy("seq").Get[models.TaskStep](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(steps))
	for _, s := range steps {
		item := rowMap(s)
		item["detail"] = decodeObject(s.DetailJSON)
		delete(item, "detail_json")
		items = append(items, item)
	}
	taskArr := rowMap(task)
	spaceID, projectID := int64(0), int64(0)
	if task.ConversationID > 0 {
		conv, err := aistore.Table("ai_conversation").WhereEq("id", task.ConversationID).
			WhereNull("deleted_at").First[models.Conversation](ctx)
		if err == nil && conv.ID > 0 {
			spaceID = conv.SpaceID
			projectID = conv.ProjectID
		}
	}
	taskArr["space_id"] = spaceID
	taskArr["project_id"] = projectID
	return envelope.SuccessMsg("ok", map[string]any{"task": taskArr, "steps": items})
}

// TaskCancel answers POST /api/ai/task/cancel.
func TaskCancel(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	id := strings.TrimSpace(support.StrOf(in["id"]))
	if id == "" {
		id = strings.TrimSpace(support.StrOf(in["task_id"]))
	}
	task, err := ownedQuery(aistore.Table("ai_task").WhereEq("id", support.Int64Of(id)), info).
		First[models.Task](ctx)
	if err != nil || task.ID == 0 {
		return common.FailCode(r, "任务不存在", 404)
	}
	if task.Status == "succeeded" || task.Status == "failed" || task.Status == "cancelled" {
		return envelope.SuccessMsg("ok", map[string]any{})
	}
	taskIDStr := strconv.FormatInt(task.ID, 10)
	now := support.NowUnix()
	_, _ = aistore.Table("ai_task").WhereEq("id", task.ID).Update(ctx, aistore.Values{
		"cancel_requested": 1, "updated_at": now,
	})
	_ = support.Store(ctx).Set(ctx, "ai:cancel:task:"+taskIDStr, "1", 3600*time.Second)
	_, err = aistore.Table("ai_task").WhereEq("id", task.ID).Update(ctx, aistore.Values{
		"status": "cancelled", "error_msg": "用户取消", "finished_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	jobs, err := aistore.Table("ai_sandbox_job").WhereEq("task_id", task.ID).
		WhereIn("status", []string{"queued", "running"}).Get[models.SandboxJob](ctx)
	if err == nil {
		for _, job := range jobs {
			_ = support.Store(ctx).Set(ctx, "ai:cancel:sandbox:"+strconv.FormatInt(job.ID, 10), "1", 1800*time.Second)
		}
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// TaskDelete answers POST /api/ai/task/delete.
func TaskDelete(r *web.Request) *web.Response {
	info, ok := webContext(r)
	if !ok {
		return denyLogin(r)
	}
	ctx := r.Context()
	in := support.InputAll(r)
	id := strings.TrimSpace(support.StrOf(in["id"]))
	if id == "" {
		id = strings.TrimSpace(support.StrOf(in["task_id"]))
	}
	task, err := ownedQuery(aistore.Table("ai_task").WhereEq("id", support.Int64Of(id)), info).
		First[models.Task](ctx)
	if err != nil || task.ID == 0 {
		return common.FailCode(r, "任务不存在", 404)
	}
	if task.Status == "queued" || task.Status == "planning" || task.Status == "running" {
		return common.FailCode(r, "任务执行中，请先取消再删除", 0)
	}
	_, _ = aistore.Table("ai_task_step").WhereEq("task_id", task.ID).Delete(ctx)
	now := support.NowUnix()
	if _, err := aistore.Table("ai_task").WhereEq("id", task.ID).Update(ctx, aistore.Values{
		"deleted_at": now, "updated_at": now,
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

func runeCut(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func inStrings(v string, list []string) bool {
	for _, item := range list {
		if v == item {
			return true
		}
	}
	return false
}

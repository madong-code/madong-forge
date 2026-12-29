// Package task implements the AI assistant task runner and task management
// operations, mirroring PHP app/service/TaskRunner.php and
// app/adminapi/controller/TaskController.php.
package task

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/realtime"
	llm "madong/plugin/ai/internal/service/llm"
	aset "madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/support"
)

const queueAgent = "ai:agent"

var (
	localLockMu sync.Mutex
	localLocks  = map[string]bool{}
)

// Runner mirrors PHP TaskRunner plus the admin TaskController operations.
type Runner struct{}

// CreatePayload contains the validated task creation inputs plus the admin ID.
type CreateInput struct {
	AdminID   int64
	Goal      string
	AgentID   int64
	ModelID   int64
	TaskType  string
	MaxSteps  int64
	HasMaxSet bool
}

// Create validates inputs, creates the conversation and task, and enqueues the
// task onto ai:agent. It returns the task ID, conversation ID and stream ID.
func (Runner) Create(ctx context.Context, in CreateInput) (string, string, string, error) {
	goal := strings.TrimSpace(in.Goal)
	n := utf8.RuneCountInString(goal)
	if n < 10 || n > 4000 {
		return "", "", "", errors.New("任务目标需 10-4000 字")
	}
	running, err := db.Table("ai_task").
		WhereEq("user_type", "admin").WhereEq("user_id", in.AdminID).
		WhereIn("status", []string{"queued", "planning", "running"}).
		WhereNull("deleted_at").Count(ctx)
	if err != nil {
		return "", "", "", err
	}
	if int64(running) >= int64(aset.GetInt(ctx, "task_max_concurrent", 1)) {
		return "", "", "", errors.New("ai_task_limit_exceeded")
	}

	var snapshot map[string]any
	if in.AgentID > 0 {
		agent, err := db.Table("ai_agent").WhereEq("id", in.AgentID).WhereEq("status", 1).
			WhereNull("deleted_at").First[models.Agent](ctx)
		if err != nil || agent.ID == 0 || agent.Mode == "chat" {
			return "", "", "", errors.New("专家不可用于任务")
		}
		snapshot = map[string]any{
			"name":          agent.Name,
			"system_prompt": agent.SystemPrompt,
			"model_id":      agent.ModelID,
			"tool_codes":    decodeObject(support.StrOf(agent.ToolCodesJSON)),
			"kb_ids":        decodeObject(support.StrOf(agent.KBIdsJSON)),
			"params":        decodeObject(support.StrOf(agent.ParamsJSON)),
		}
	}
	snapshotJSON := ""
	if snapshot != nil {
		snapshotJSON = support.JSONString(snapshot)
	}
	title := truncateRunes(goal, 24)
	now := support.NowUnix()
	convID := snowflake.Next()
	err = db.Table("ai_conversation").Insert(ctx, db.Values{
		"id":                  convID,
		"tenant_id":           0,
		"channel":             "admin",
		"user_type":           "admin",
		"user_id":             in.AdminID,
		"visitor_id":          "",
		"title":               title,
		"agent_id":            in.AgentID,
		"agent_snapshot_json": nullableString(snapshotJSON),
		"mode":                "task",
		"source":              "task",
		"space_id":            0,
		"project_id":          0,
		"created_at":          now,
		"updated_at":          now,
	})
	if err != nil {
		return "", "", "", err
	}
	taskType := in.TaskType
	if !inStrings(taskType, []string{"general", "research", "writing", "data"}) {
		taskType = "general"
	}
	maxSteps := in.MaxSteps
	if !in.HasMaxSet || maxSteps <= 0 {
		maxSteps = int64(aset.GetInt(ctx, "task_max_steps", 12))
	}
	maxSteps = minInt64(20, maxInt64(1, maxSteps))
	taskID := snowflake.Next()
	err = db.Table("ai_task").Insert(ctx, db.Values{
		"id":                  taskID,
		"tenant_id":           0,
		"conversation_id":     convID,
		"user_type":           "admin",
		"user_id":             in.AdminID,
		"visitor_id":          "",
		"agent_id":            in.AgentID,
		"agent_snapshot_json": nullableString(snapshotJSON),
		"model_id":            in.ModelID,
		"title":               title,
		"goal":                goal,
		"task_type":           taskType,
		"status":              "queued",
		"step_total":          0,
		"step_done":           0,
		"max_steps":           maxSteps,
		"created_at":          now,
		"updated_at":          now,
	})
	if err != nil {
		return "", "", "", err
	}
	payload, _ := json.Marshal(map[string]any{
		"type":       "task",
		"task_id":    support.StrOf(taskID),
		"tenant_id":  0,
		"request_id": "",
	})
	if err := support.Store(ctx).RPush(ctx, queueAgent, string(payload)); err != nil {
		_, _ = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
			"status": "failed", "error_msg": "队列服务不可用", "updated_at": support.NowUnix(),
		})
		return "", "", "", errors.New("ai_base_queue_failed")
	}
	return support.StrOf(taskID), support.StrOf(convID), "task:" + support.StrOf(taskID), nil
}

// List returns the admin's tasks with status/keyword filters and pagination.
func (Runner) List(ctx context.Context, adminID int64, status, keyword string, page, limit int) ([]models.Task, int64, error) {
	q := db.Table("ai_task").WhereEq("user_type", "admin").WhereEq("user_id", adminID).
		WhereNull("deleted_at")
	if strings.TrimSpace(status) != "" {
		q = q.WhereEq("status", strings.TrimSpace(status))
	}
	if strings.TrimSpace(keyword) != "" {
		q = q.WhereLike("title", "%"+strings.TrimSpace(keyword)+"%", false)
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).Get[models.Task](ctx)
	return rows, int64(total), err
}

// DetailRow is the task detail response shape (steps carry decoded detail).
type DetailRow struct {
	Task  map[string]any   `json:"task"`
	Steps []map[string]any `json:"steps"`
}

// Detail returns one owned task plus its ordered steps.
func (Runner) Detail(ctx context.Context, adminID int64, taskID string) (DetailRow, error) {
	task, err := ownedTask(ctx, adminID, taskID)
	if err != nil || task.ID == 0 {
		return DetailRow{}, errors.New("任务不存在")
	}
	stepRows, err := db.Table("ai_task_step").WhereEq("task_id", taskID).
		OrderBy("seq").Get[models.TaskStep](ctx)
	if err != nil {
		return DetailRow{}, err
	}
	steps := make([]map[string]any, 0, len(stepRows))
	for _, s := range stepRows {
		m := rowMap(s)
		detail := decodeObject(support.StrOf(s.DetailJSON))
		if detail == nil {
			detail = map[string]any{}
		}
		m["detail"] = detail
		delete(m, "detail_json")
		steps = append(steps, m)
	}
	return DetailRow{Task: rowMap(task), Steps: steps}, nil
}

// Cancel marks an owned active task as cancelled and sets cancellation flags.
func (Runner) Cancel(ctx context.Context, adminID int64, taskID string) error {
	task, err := ownedTask(ctx, adminID, taskID)
	if err != nil || task.ID == 0 {
		return errors.New("任务不存在")
	}
	if inStrings(task.Status, []string{"succeeded", "failed", "cancelled"}) {
		return nil
	}
	now := support.NowUnix()
	_, err = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
		"cancel_requested": 1,
		"status":           "cancelled",
		"error_msg":        "用户取消",
		"finished_at":      now,
		"updated_at":       now,
	})
	if err != nil {
		return err
	}
	_ = support.Store(ctx).Set(ctx, "ai:cancel:task:"+taskID, "1", 3600*time.Second)
	jobs, err := db.Table("ai_sandbox_job").WhereEq("task_id", taskID).
		WhereIn("status", []string{"queued", "running"}).Get[models.SandboxJob](ctx)
	if err == nil {
		for _, job := range jobs {
			_ = support.Store(ctx).Set(ctx, "ai:cancel:sandbox:"+support.StrOf(job.ID), "1", 1800*time.Second)
		}
	}
	return nil
}

// Delete removes an owned inactive task and its steps (soft delete).
func (Runner) Delete(ctx context.Context, adminID int64, taskID string) error {
	task, err := ownedTask(ctx, adminID, taskID)
	if err != nil || task.ID == 0 {
		return errors.New("任务不存在")
	}
	if inStrings(task.Status, []string{"queued", "planning", "running"}) {
		return errors.New("任务执行中，请先取消再删除")
	}
	_, _ = db.Table("ai_task_step").WhereEq("task_id", taskID).Delete(ctx)
	_, err = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
		"deleted_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	return err
}

func ownedTask(ctx context.Context, adminID int64, taskID string) (models.Task, error) {
	if strings.TrimSpace(taskID) == "" {
		return models.Task{}, nil
	}
	return db.Table("ai_task").WhereEq("id", taskID).
		WhereEq("user_type", "admin").WhereEq("user_id", adminID).
		WhereNull("deleted_at").First[models.Task](ctx)
}

// ---------------------------------------------------------------------------
// Worker execution (PHP app/service/TaskRunner.php)
// ---------------------------------------------------------------------------

// Run executes a queued task: plan generation via llm.Client, step execution,
// realtime streaming and final result persistence.
func (Runner) Run(ctx context.Context, taskID string) error {
	task, err := db.Table("ai_task").WhereEq("id", taskID).
		WhereNull("deleted_at").First[models.Task](ctx)
	if err != nil || task.ID == 0 || task.Status != "queued" {
		return nil
	}
	lockKey := "ai:lock:task:" + taskID
	localLockMu.Lock()
	if localLocks[lockKey] {
		localLockMu.Unlock()
		return nil
	}
	localLocks[lockKey] = true
	localLockMu.Unlock()
	_ = support.Store(ctx).Set(ctx, lockKey, "1", 900*time.Second)
	defer func() {
		_ = support.Store(ctx).Del(ctx, lockKey)
		localLockMu.Lock()
		delete(localLocks, lockKey)
		localLockMu.Unlock()
	}()

	uid := "web:" + task.UserType + ":" + support.StrOf(task.UserID)
	if task.UserType == "guest" && task.VisitorID != "" {
		uid += ":" + task.VisitorID
	}
	streamID := "task:" + taskID
	push := func(frame map[string]any) {
		_, _ = realtime.Publish(ctx, uid, frame, streamID)
	}
	_, _ = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
		"status": "planning", "started_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	push(map[string]any{"e": "stream", "d": map[string]any{
		"type": "status", "scope": "task", "id": taskID, "status": "planning",
	}})

	snapshot := decodeObject(support.StrOf(task.AgentSnapshotJSON))
	model, err := llm.Resolve(ctx, "task_exec",
		support.Int64Of(snapshot["model_id"]), task.ModelID, []string{"tools"}, true)
	if err != nil {
		finishFailed(ctx, task, uid, streamID, err.Error(), push)
		return nil
	}
	system := "你是AI助手 的任务执行器。请按步骤完成用户目标，输出简洁中文结果。"
	if sp := strings.TrimSpace(support.StrOf(snapshot["system_prompt"])); sp != "" {
		system += "\n\n【专家设定】\n" + sp
	}
	planPrompt := "请为用户目标制定执行计划，返回 JSON：{\"summary\":\"...\",\"steps\":[{\"title\":\"...\",\"goal\":\"...\"}]}，步骤不超过 " +
		support.StrOf(task.MaxSteps) + " 步。\n目标：" + task.Goal
	planRes, err := (llm.Client{}).Chat(ctx, model, system, []llm.Message{{Role: "user", Content: planPrompt}}, nil, llm.Options{})
	if err != nil {
		finishFailed(ctx, task, uid, streamID, err.Error(), push)
		return nil
	}
	plan := extractPlan(planRes.Content, task.Goal, int(task.MaxSteps))
	_, _ = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
		"plan_json": support.JSONString(plan.JSON()), "step_total": len(plan.Steps),
		"status": "running", "updated_at": support.NowUnix(),
	})
	planSteps := []map[string]any{}
	for i, s := range plan.Steps {
		planSteps = append(planSteps, map[string]any{
			"seq": i + 1, "title": s.Title, "status": "pending",
		})
	}
	push(map[string]any{"e": "stream", "d": map[string]any{
		"type": "plan", "summary": plan.Summary, "steps": planSteps,
	}})
	llm.LogUsage(ctx, map[string]any{
		"tenant_id": task.TenantID, "user_type": task.UserType, "user_id": task.UserID,
		"visitor_id": task.VisitorID, "conversation_id": task.ConversationID, "task_id": task.ID,
	}, model, planRes, "task_plan", "web", "success", "")

	contextText := ""
	done := int64(0)
	summaries := []string{}
	for i, stepPlan := range plan.Steps {
		seq := i + 1
		title := stepPlan.Title
		goal := stepPlan.Goal
		if !checkCancel(ctx, taskID, task) {
			_, _ = db.Table("ai_task_step").WhereEq("task_id", taskID).WhereEq("seq", seq).Update(ctx, db.Values{
				"status": "failed", "error_msg": "任务已取消", "finished_at": support.NowUnix(),
			})
			push(map[string]any{"e": "stream", "d": map[string]any{
				"type": "step", "seq": seq, "title": title, "status": "failed", "error": "任务已取消",
			}})
			push(map[string]any{"e": "completed", "d": map[string]any{
				"stream_id": streamID, "status": "aborted", "kind": "task",
				"task_id": taskID, "error": "已取消",
			}})
			return nil
		}
		now := support.NowUnix()
		stepID := snowflake.Next()
		err := db.Table("ai_task_step").Insert(ctx, db.Values{
			"id": stepID, "tenant_id": task.TenantID, "task_id": taskID,
			"seq": seq, "title": truncateRunes(title, 128), "goal": goal,
			"status": "running", "started_at": now, "created_at": now, "updated_at": now,
		})
		if err != nil {
			finishFailed(ctx, task, uid, streamID, err.Error(), push)
			return nil
		}
		stepTitle := truncateRunes(title, 128)
		push(map[string]any{"e": "stream", "d": map[string]any{
			"type": "step", "seq": seq, "title": stepTitle, "status": "running",
		}})
		stepPrompt := "任务总目标：" + task.Goal + "\n已完成步骤结果：\n" + orDefault(contextText, "（无）") +
			"\n请完成当前步骤：" + stepTitle + "\n步骤目标：" + goal + "\n直接输出结果，不要输出过程说明。"
		res, err := (llm.Client{}).Chat(ctx, model, system, []llm.Message{{Role: "user", Content: stepPrompt}}, nil, llm.Options{})
		if err != nil {
			_, _ = db.Table("ai_task_step").WhereEq("id", stepID).Update(ctx, db.Values{
				"status": "failed", "error_msg": truncateRunes(err.Error(), 1000), "finished_at": support.NowUnix(),
			})
			finishFailed(ctx, task, uid, streamID, err.Error(), push)
			return nil
		}
		summary := truncateRunes(res.Content, 2000)
		_, _ = db.Table("ai_task_step").WhereEq("id", stepID).Update(ctx, db.Values{
			"summary": summary, "status": "succeeded", "finished_at": support.NowUnix(), "updated_at": support.NowUnix(),
		})
		done++
		_, _ = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
			"step_done":         done,
			"prompt_tokens":     task.PromptTokens + int64(res.PromptTokens),
			"completion_tokens": task.CompletionTokens + int64(res.CompletionTokens),
			"updated_at":        support.NowUnix(),
		})
		task.PromptTokens += int64(res.PromptTokens)
		task.CompletionTokens += int64(res.CompletionTokens)
		summaries = append(summaries, "【"+stepTitle+"】\n"+summary)
		contextText += "步骤" + strconv.Itoa(seq) + "（" + stepTitle + "）：" + summary + "\n"
		push(map[string]any{"e": "stream", "d": map[string]any{
			"type": "step", "seq": seq, "title": stepTitle, "status": "succeeded", "summary": summary,
		}})
		llm.LogUsage(ctx, map[string]any{
			"tenant_id": task.TenantID, "user_type": task.UserType, "user_id": task.UserID,
			"visitor_id": task.VisitorID, "conversation_id": task.ConversationID, "task_id": task.ID,
		}, model, res, "task_exec", "web", "success", "")
	}

	final := "任务完成：" + task.Goal + "\n\n" + strings.Join(summaries, "\n\n")
	finishedTs := support.NowUnix()
	startedTs := finishedTs
	if task.StartedAt != nil {
		startedTs = *task.StartedAt
	}
	_, _ = db.Table("ai_task").WhereEq("id", taskID).Update(ctx, db.Values{
		"result_summary": final,
		"status":         "succeeded",
		"finished_at":    finishedTs,
		"duration_ms":    maxInt64(0, finishedTs-startedTs) * 1000,
		"updated_at":     finishedTs,
	})
	if task.ConversationID > 0 {
		msg := final
		_ = db.Table("ai_message").Insert(ctx, db.Values{
			"id": snowflake.Next(), "tenant_id": task.TenantID,
			"conversation_id": task.ConversationID, "role": "assistant",
			"content": msg, "status": "completed",
			"created_at": finishedTs, "updated_at": finishedTs,
		})
	}
	push(map[string]any{"e": "completed", "d": map[string]any{
		"stream_id": streamID, "status": "success", "kind": "task", "task_id": taskID,
	}})
	return nil
}

func finishFailed(ctx context.Context, task models.Task, uid, streamID, msg string, push func(map[string]any)) {
	cancelled := task.Status == "cancelled" || strings.Contains(msg, "cancelled")
	status := "failed"
	if cancelled {
		status = "aborted"
		msg = "已取消"
	} else {
		_, _ = db.Table("ai_task").WhereEq("id", task.ID).Update(ctx, db.Values{
			"status": "failed", "error_msg": truncateRunes(msg, 500),
			"finished_at": support.NowUnix(), "updated_at": support.NowUnix(),
		})
	}
	push(map[string]any{"e": "completed", "d": map[string]any{
		"stream_id": streamID, "status": status, "kind": "task",
		"task_id": support.StrOf(task.ID), "error": msg,
	}})
}

func checkCancel(ctx context.Context, taskID string, task models.Task) bool {
	if task.CancelRequested == 1 {
		return false
	}
	ok, err := support.Store(ctx).Exists(ctx, "ai:cancel:task:"+taskID)
	return err != nil || !ok
}

var jsonBlockRe = regexp.MustCompile(`(?s)\{.*\}`)

// PlanStep is one step produced by the LLM planner.
type PlanStep struct {
	Title string `json:"title"`
	Goal  string `json:"goal"`
}

// Plan is the parsed execution plan stored in ai_task.plan_json.
type Plan struct {
	Summary string     `json:"summary"`
	Steps   []PlanStep `json:"steps"`
}

// JSON returns the plan as a generic map for DB persistence.
func (p Plan) JSON() map[string]any {
	steps := make([]map[string]any, 0, len(p.Steps))
	for _, s := range p.Steps {
		steps = append(steps, map[string]any{"title": s.Title, "goal": s.Goal})
	}
	return map[string]any{"summary": p.Summary, "steps": steps}
}

// extractPlan parses the LLM's JSON plan with a single-step fallback, matching
// PHP TaskRunner::extractPlan.
func extractPlan(content, goal string, maxSteps int) Plan {
	var decoded map[string]any
	if m := jsonBlockRe.FindString(content); m != "" {
		_ = json.Unmarshal([]byte(m), &decoded)
	}
	fallback := Plan{
		Summary: goal,
		Steps:   []PlanStep{{Title: "执行任务", Goal: goal}},
	}
	if len(decoded) == 0 {
		return fallback
	}
	steps := []PlanStep{}
	for _, raw := range support.SliceOf(decoded["steps"]) {
		s := support.MapOf(raw)
		title := strings.TrimSpace(support.StrOf(s["title"]))
		sgoal := strings.TrimSpace(support.StrOf(s["goal"]))
		if title == "" {
			continue
		}
		steps = append(steps, PlanStep{
			Title: truncateRunes(title, 128),
			Goal:  orDefault(sgoal, title),
		})
		if len(steps) >= maxSteps {
			break
		}
	}
	if len(steps) == 0 {
		steps = fallback.Steps
	}
	summary := strings.TrimSpace(support.StrOf(decoded["summary"]))
	if summary == "" {
		summary = goal
	}
	return Plan{Summary: truncateRunes(summary, 500), Steps: steps}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func decodeObject(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out map[string]any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil
	}
	return out
}

func rowMap(row any) map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return map[string]any{}
	}
	return out
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func inStrings(v string, list []string) bool {
	for _, item := range list {
		if v == item {
			return true
		}
	}
	return false
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

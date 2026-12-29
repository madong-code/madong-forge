// Package workers implements the AI plugin's in-process queue consumers and
// scheduler, mirroring PHP app/process/Ai*Process.php and app/queue/*.
package workers

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	aicfg "madong/plugin/ai/internal/config"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/realtime"
	"madong/plugin/ai/internal/service/chat"
	"madong/plugin/ai/internal/service/flow"
	"madong/plugin/ai/internal/service/knowledge"
	"madong/plugin/ai/internal/service/llm"
	"madong/plugin/ai/internal/service/sandbox"
	"madong/plugin/ai/internal/service/setting"
	"madong/plugin/ai/internal/service/task"
	"madong/plugin/ai/internal/service/tool"
	"madong/plugin/ai/internal/support"
)

var startOnce sync.Once

// Start launches the queue consumers and scheduler loop once per process.
func Start(ctx context.Context) {
	startOnce.Do(func() {
		cfg, _ := aicfg.LoadWorkers()
		if cfg.Agent.Enabled {
			go consumeLoop(ctx, "ai:agent", ConsumeAgent)
			go heartbeat(ctx, "agent-worker")
		}
		if cfg.Flow.Enabled {
			go consumeLoop(ctx, "ai:flow", ConsumeFlow)
			go heartbeat(ctx, "flow-worker")
		}
		if cfg.Sandbox.Enabled {
			go consumeLoop(ctx, "ai:sandbox", ConsumeSandbox)
			go heartbeat(ctx, "sandbox-worker")
		}
		if cfg.Schedule.Enabled {
			go scheduleLoop(ctx)
		}
	})
}

func heartbeat(ctx context.Context, name string) {
	store := support.Store(ctx)
	_ = store.Set(ctx, "ai:heartbeat:"+name, support.StrOf(support.NowUnix()), 90*time.Second)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = store.Set(ctx, "ai:heartbeat:"+name, support.StrOf(support.NowUnix()), 90*time.Second)
		}
	}
}

func consumeLoop(ctx context.Context, queue string, fn func(context.Context, map[string]any)) {
	store := support.Store(ctx)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i := 0; i < 16; i++ {
				raw, ok, err := store.LPop(ctx, queue)
				if err != nil || !ok {
					break
				}
				var payload map[string]any
				if json.Unmarshal([]byte(raw), &payload) != nil {
					continue
				}
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("ai worker [%s] panic: %v", queue, r)
						}
					}()
					fn(ctx, payload)
				}()
			}
		}
	}
}

// ConsumeAgent handles the ai:agent queue (mirrors AgentConsumer::consume).
func ConsumeAgent(ctx context.Context, data map[string]any) {
	switch support.StrOf(data["type"]) {
	case "chat", "chat_continue", "regenerate":
		chat.RunChat(ctx, data)
	case "task":
		_ = (task.Runner{}).Run(ctx, support.StrOf(data["task_id"]))
	case "kb_process":
		_ = knowledge.ProcessDoc(ctx, support.Int64Of(data["doc_id"]))
	case "file_parse":
		parseFile(ctx, support.Int64Of(data["file_id"]))
	case "agent_preview":
		agentPreview(ctx, data)
	case "card":
		cardRun(ctx, data)
	case "model_test", "tool_test":
		// Admin handlers execute these inline; keep a no-op branch for parity.
	}
}

// ConsumeFlow handles the ai:flow queue (mirrors FlowConsumer::consume).
func ConsumeFlow(ctx context.Context, data map[string]any) {
	var p flow.Payload
	raw, _ := json.Marshal(data)
	_ = json.Unmarshal(raw, &p)
	if p.RunID <= 0 {
		p.RunID = support.Int64Of(data["run_id"])
	}
	if p.RunID <= 0 {
		return
	}
	_ = (flow.Executor{}).Run(ctx, p.RunID, data)
}

// ConsumeSandbox handles the ai:sandbox queue (mirrors SandboxConsumer::consume).
func ConsumeSandbox(ctx context.Context, data map[string]any) {
	_ = (sandbox.SandboxManager{}).RunJob(ctx, support.Int64Of(data["job_id"]))
}

func parseFile(ctx context.Context, fileID int64) {
	if fileID <= 0 {
		return
	}
	file, err := db.Table("ai_file").WhereEq("id", fileID).First[models.File](ctx)
	if err != nil || file.ID == 0 {
		return
	}
	abs := (support.ArtifactStorage{}).Abs(file.Path)
	ext := stringsLower(file.Ext)
	status := "unsupported"
	text := ""
	if _, err := os.Stat(abs); err != nil {
		status = "failed"
	} else if (support.FileText{}).Supports(ext) {
		text = (support.FileText{}).Extract(abs, ext)
		status = "ready"
	}
	runes := []rune(text)
	if len(runes) > 2*1024*1024 {
		text = string(runes[:2*1024*1024])
	}
	_, _ = db.Table("ai_file").WhereEq("id", fileID).Update(ctx, db.Values{
		"text_extracted": text, "parse_status": status,
	})
}

func stringsLower(s string) string {
	return strings.ToLower(s)
}

func agentPreview(ctx context.Context, data map[string]any) {
	streamID := support.StrOf(data["stream_id"])
	adminID := support.Int64Of(data["admin_id"])
	if streamID == "" {
		return
	}
	draft := support.MapOf(data["draft"])
	uid := "admin:admin:" + support.StrOf(adminID)
	store := support.Store(ctx)
	finish := func(payload map[string]any, status, errMsg string) {
		raw, _ := json.Marshal(payload)
		_ = store.Set(ctx, "ai:preview:"+streamID, string(raw), 300*time.Second)
		_, _ = realtime.Publish(ctx, uid, map[string]any{
			"e": "completed",
			"d": map[string]any{"stream_id": streamID, "status": status, "kind": "agent_preview", "error": errMsg},
		}, streamID)
	}
	_, _ = realtime.Publish(ctx, uid, map[string]any{
		"e": "stream", "d": map[string]any{"type": "start"},
	}, streamID)
	m, err := llm.Resolve(ctx, "agent_preview", 0, support.Int64Of(draft["model_id"]), nil, false)
	if err != nil {
		finish(map[string]any{"status": "failed", "error": err.Error()}, "failed", err.Error())
		return
	}
	system := support.StrOf(draft["system_prompt"])
	if system == "" {
		system = "你是AI助手 的专家助手，请用中文简洁回答。"
	}
	messages := []llm.Message{{Role: "user", Content: support.StrOf(draft["content"])}}
	res, err := (llm.Client{}).Stream(ctx, m, system, messages, nil, llm.Options{}, func(frame map[string]any) {
		_, _ = realtime.Publish(ctx, uid, map[string]any{"e": "stream", "d": frame}, streamID)
	})
	if err != nil {
		finish(map[string]any{"status": "failed", "error": res.Error}, "failed", res.Error)
		return
	}
	finish(map[string]any{
		"status": "done", "content": res.Content,
		"usage": map[string]any{"prompt_tokens": res.PromptTokens, "completion_tokens": res.CompletionTokens},
	}, "success", "")
}

func cardRun(ctx context.Context, data map[string]any) {
	cardID := support.Int64Of(data["card_id"])
	runID := support.Int64Of(data["run_id"])
	if cardID <= 0 || runID <= 0 {
		return
	}
	card, err := db.Table("ai_card").WhereEq("id", cardID).First[models.Card](ctx)
	if err != nil || card.ID == 0 {
		return
	}
	run, err := db.Table("ai_card_run").WhereEq("id", runID).First[models.CardRun](ctx)
	if err != nil || run.ID == 0 || run.Status != "queued" {
		return
	}
	now := support.NowUnix()
	_, _ = db.Table("ai_card_run").WhereEq("id", runID).Update(ctx, db.Values{"status": "running", "started_at": now})
	m, err := llm.Resolve(ctx, "chat", 0, card.ModelID, nil, true)
	if err != nil {
		_, _ = db.Table("ai_card_run").WhereEq("id", runID).Update(ctx, db.Values{"status": "failed", "error_msg": err.Error(), "finished_at": now})
		return
	}
	res, err := (llm.Client{}).Chat(ctx, m, "你是AI助手 的助手，请根据提示生成卡片内容。",
		[]llm.Message{{Role: "user", Content: card.Prompt}}, nil, llm.Options{})
	if err != nil {
		_, _ = db.Table("ai_card_run").WhereEq("id", runID).Update(ctx, db.Values{"status": "failed", "error_msg": res.Error, "finished_at": now})
		_, _ = db.Table("ai_card").WhereEq("id", cardID).Update(ctx, db.Values{"fail_count": card.FailCount + 1, "last_run_status": "failed"})
		return
	}
	output := res.Content
	if card.OutputType == "brief" {
		runes := []rune(output)
		if len(runes) > 300 {
			output = string(runes[:300])
		}
	}
	_, _ = db.Table("ai_card_run").WhereEq("id", runID).Update(ctx, db.Values{
		"status": "success", "output": output, "finished_at": now,
		"prompt_tokens": res.PromptTokens, "completion_tokens": res.CompletionTokens,
	})
	_, _ = db.Table("ai_card").WhereEq("id", cardID).Update(ctx, db.Values{
		"last_run_at": now, "last_run_status": "success", "fail_count": 0,
	})
	llm.LogUsage(ctx, map[string]any{
		"user_type": "member", "user_id": card.UserID,
		"card_id": cardID, "card_run_id": runID,
	}, m, res, "chat", "web", "success", "")
	_, _ = realtime.Publish(ctx, "web:member:"+support.StrOf(card.UserID), map[string]any{
		"e": "notify", "d": map[string]any{"type": "card_updated", "card_id": cardID, "run_id": runID, "status": "success"},
	}, "")
}

func scheduleLoop(ctx context.Context) {
	heartbeat(ctx, "scheduler")
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("ai scheduler panic: %v", r)
					}
				}()
				TickScheduler(ctx)
			}()
		}
	}
}

// TickScheduler performs one maintenance + trigger/card dispatch pass,
// mirroring PHP AiSchedulerProcess.
func TickScheduler(ctx context.Context) {
	store := support.Store(ctx)
	locked, _, _ := store.Get(ctx, "ai:lock:sched:tick")
	if locked == "1" {
		return
	}
	_ = store.Set(ctx, "ai:lock:sched:tick", "1", 25*time.Second)
	now := support.NowUnix()

	// Stale streaming messages, expired confirmations and log retention.
	_, _ = db.Table("ai_message").WhereEq("status", "streaming").
		WhereLt("updated_at", now-900).Update(ctx, db.Values{"status": "aborted", "updated_at": now})
	_, _ = db.Table("ai_action").WhereEq("status", "pending").
		WhereLt("expires_at", now).Update(ctx, db.Values{"status": "expired", "updated_at": now})
	if days := setting.GetInt(ctx, "log_retention_days", 90); days > 0 {
		_, _ = db.Table("ai_llm_log").WhereLt("created_at", now-int64(days)*86400).Delete(ctx)
	}
	cleanupFiles(ctx, now)
	fireDueTriggers(ctx, now)
	fireDueCards(ctx, now)
}

func cleanupFiles(ctx context.Context, now int64) {
	storage := support.ArtifactStorage{}
	memberDays := setting.GetInt(ctx, "file_retention_days_member", 90)
	guestDays := setting.GetInt(ctx, "file_retention_days_guest", 7)
	var stale []models.File
	if memberDays > 0 {
		cut := now - int64(memberDays)*86400
		rows, _ := db.Table("ai_file").WhereEq("kind", "artifact").
			WhereNull("deleted_at").WhereNe("user_type", "guest").
			WhereEq("project_id", 0).WhereLt("created_at", cut).
			Limit(200).Get[models.File](ctx)
		stale = append(stale, rows...)
	}
	if guestDays > 0 {
		cut := now - int64(guestDays)*86400
		rows, _ := db.Table("ai_file").WhereEq("user_type", "guest").
			WhereNull("deleted_at").WhereEq("project_id", 0).
			WhereLt("created_at", cut).Limit(200).Get[models.File](ctx)
		stale = append(stale, rows...)
	}
	for _, file := range stale {
		versions, _ := db.Table("ai_artifact_version").WhereEq("file_id", file.ID).
			Get[models.ArtifactVersion](ctx)
		for _, v := range versions {
			storage.Delete(v.Path)
			_, _ = db.Table("ai_artifact_version").WhereEq("id", v.ID).Delete(ctx)
		}
		storage.Delete(file.Path)
		_, _ = db.Table("ai_file").WhereEq("id", file.ID).Update(ctx, db.Values{"status": 0})
		_, _ = db.Table("ai_file").WhereEq("id", file.ID).Delete(ctx)
	}
	if days := setting.GetInt(ctx, "artifact_version_retention_days", 30); days > 0 {
		cut := now - int64(days)*86400
		versions, _ := db.Table("ai_artifact_version").WhereLt("created_at", cut).
			Limit(300).Get[models.ArtifactVersion](ctx)
		for _, v := range versions {
			storage.Delete(v.Path)
			_, _ = db.Table("ai_artifact_version").WhereEq("id", v.ID).Delete(ctx)
		}
	}
	// Sandbox temporary directories older than 7 days.
	root := storage.Abs("runtime/ai/sandbox")
	if entries, err := os.ReadDir(root); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			full := filepath.Join(root, entry.Name())
			if info, err := os.Stat(full); err == nil && now-info.ModTime().Unix() > 7*86400 {
				_ = os.RemoveAll(full)
			}
		}
	}
}

func fireDueTriggers(ctx context.Context, now int64) {
	triggers, err := db.Table("ai_flow_trigger").WhereEq("type", "schedule").
		WhereEq("status", 1).WhereLe("next_run_at", now).Limit(20).
		Get[models.FlowTrigger](ctx)
	if err != nil {
		return
	}
	cron := support.Cron{}
	for _, tr := range triggers {
		cfg := support.MapOf(nil)
		_ = support.ParseJSON(support.StrOf(tr.ConfigJSON), &cfg)
		expr := support.StrOf(cfg["cron"])
		updates := db.Values{}
		if !cron.Valid(expr) {
			_, _ = db.Table("ai_flow_trigger").WhereEq("id", tr.ID).Update(ctx, db.Values{
				"status": 0, "next_run_at": nil, "last_run_status": "invalid_cron", "last_run_at": now,
			})
			continue
		}
		fl, err := db.Table("ai_flow").WhereEq("id", tr.FlowID).First[models.Flow](ctx)
		next, _ := cron.Next(expr, now)
		if err != nil || fl.Status != "enabled" {
			updates = db.Values{"next_run_at": next}
			if next == 0 {
				updates["status"] = 0
				updates["next_run_at"] = nil
			}
			_, _ = db.Table("ai_flow_trigger").WhereEq("id", tr.ID).Update(ctx, updates)
			continue
		}
		runID := snowflake.Next()
		_ = db.Table("ai_flow_run").Insert(ctx, db.Values{
			"id": runID, "tenant_id": tr.TenantID, "flow_id": fl.ID, "flow_version": fl.Version,
			"trigger_id": tr.ID, "trigger_type": "schedule", "status": "queued",
			"graph_snapshot": fl.GraphJSON, "input_json": "{}", "user_type": "system", "user_id": 0,
			"created_at": now, "updated_at": now,
		})
		_ = flow.Enqueue(ctx, flow.Payload{RunID: runID}, 0)
		updates = db.Values{"last_run_at": now, "last_run_status": "queued", "next_run_at": next}
		if next == 0 {
			updates["status"] = 0
			updates["next_run_at"] = nil
		}
		_, _ = db.Table("ai_flow_trigger").WhereEq("id", tr.ID).Update(ctx, updates)
	}
}

func fireDueCards(ctx context.Context, now int64) {
	cards, err := db.Table("ai_card").WhereEq("status", "enabled").
		WhereLe("next_run_at", now).Limit(20).Get[models.Card](ctx)
	if err != nil {
		return
	}
	cron := support.Cron{}
	for _, card := range cards {
		runID := snowflake.Next()
		_ = db.Table("ai_card_run").Insert(ctx, db.Values{
			"id": runID, "tenant_id": card.TenantID, "card_id": card.ID,
			"status": "queued", "scheduled_at": now, "created_at": now,
		})
		next, err := cron.Next(card.ScheduleCron, now)
		updates := db.Values{"last_run_id": runID}
		if err != nil {
			updates["status"] = "disabled"
		} else {
			updates["next_run_at"] = next
		}
		_, _ = db.Table("ai_card").WhereEq("id", card.ID).Update(ctx, updates)
		raw, _ := json.Marshal(map[string]any{
			"type": "card", "tenant_id": card.TenantID, "channel": "web",
			"user_type": "member", "user_id": card.UserID,
			"card_id": card.ID, "run_id": runID,
		})
		_ = support.Store(ctx).RPush(ctx, "ai:agent", string(raw))
	}
}

// Ensure tool registry is initialized (keeps import graph explicit).
var _ = tool.Registry{}

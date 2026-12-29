// Package usage implements the admin AI usage and runtime health endpoints
// ported from PHP plugin/ai/app/adminapi/controller/UsageController.php.
package usage

import (
	"context"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aset "madong/plugin/ai/internal/service/setting"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func dateRange(r *web.Request) (int64, int64) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	endStr := strings.TrimSpace(r.URL.Query().Get("end_date"))
	startStr := strings.TrimSpace(r.URL.Query().Get("start_date"))
	if endStr == "" {
		endStr = today.Format("2006-01-02")
	}
	if startStr == "" {
		startStr = today.AddDate(0, 0, -6).Format("2006-01-02")
	}
	s := today.AddDate(0, 0, -6).Unix()
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", startStr+" 00:00:00", time.Local); err == nil {
		s = t.Unix()
	}
	e := now.Unix()
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", endStr+" 23:59:59", time.Local); err == nil {
		e = t.Unix()
	}
	if e-s > 366*86400 {
		s = e - 366*86400
	}
	if s > e {
		s, e = e, s
	}
	return s, e
}

// Summary answers GET /ai/usage/summary.
func Summary(r *web.Request) *web.Response {
	ctx := r.Context()
	s, e := dateRange(r)
	rows, err := aistore.Table("ai_llm_log").WhereBetween("created_at", s, e).
		Get[models.LLMLog](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	total := len(rows)
	failed, pt, ct, lat := 0, int64(0), int64(0), int64(0)
	for _, row := range rows {
		if row.Status != "success" {
			failed++
		}
		pt += row.PromptTokens
		ct += row.CompletionTokens
		lat += row.LatencyMs
	}
	avg := 0
	if total > 0 {
		avg = int(math.Round(float64(lat) / float64(total)))
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"requests":          total,
		"success":           total - failed,
		"failed":            failed,
		"prompt_tokens":     pt,
		"completion_tokens": ct,
		"total_tokens":      pt + ct,
		"avg_latency_ms":    avg,
		"est_cost":          0,
	})
}

// Trend answers GET /ai/usage/trend.
func Trend(r *web.Request) *web.Response {
	ctx := r.Context()
	s, e := dateRange(r)
	groupBy := strings.TrimSpace(r.URL.Query().Get("group_by"))
	rows, err := aistore.Table("ai_llm_log").WhereBetween("created_at", s, e).
		Get[models.LLMLog](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	buckets := map[string]map[string]any{}
	for _, row := range rows {
		var key string
		switch groupBy {
		case "model":
			key = strconv.FormatInt(row.ModelID, 10)
		case "scene":
			key = row.Scene
		case "channel":
			key = row.Channel
		default:
			ts := support.TimeTS(row.CreatedAt)
			if ts == nil {
				now := support.NowUnix()
				ts = &now
			}
			key = time.Unix(*ts, 0).Format("2006-01-02")
		}
		b, ok := buckets[key]
		if !ok {
			b = map[string]any{"key": key, "requests": 0, "tokens": 0, "failed": 0}
			buckets[key] = b
		}
		b["requests"] = support.Int64Of(b["requests"]) + 1
		b["tokens"] = support.Int64Of(b["tokens"]) + row.TotalTokens
		if row.Status != "success" {
			b["failed"] = support.Int64Of(b["failed"]) + 1
		}
	}
	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		items = append(items, buckets[key])
	}
	return envelope.SuccessMsg("ok", items)
}

// Log answers GET /ai/usage/log.
func Log(r *web.Request) *web.Response {
	ctx := r.Context()
	s, e := dateRange(r)
	q := aistore.Table("ai_llm_log").WhereBetween("created_at", s, e)
	for _, field := range []string{"scene", "channel", "status"} {
		if v := strings.TrimSpace(r.URL.Query().Get(field)); v != "" {
			q = q.WhereEq(field, v)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("model_id")); v != "" {
		q = q.WhereEq("model_id", support.Int64Of(v))
	}
	if v := strings.TrimSpace(r.URL.Query().Get("task_id")); v != "" {
		q = q.WhereEq("task_id", support.Int64Of(v))
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("keyword")); kw != "" {
		q = q.WhereGroup(func(sub *aistore.Query) *aistore.Query {
			return sub.WhereLike("model_code", "%"+kw+"%", false).
				OrWhereLike("error_msg", "%"+kw+"%", false).
				OrWhereLike("scene", "%"+kw+"%", false)
		})
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").ForPage(page, limit).Get[models.LLMLog](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]models.LLMLog, 0, len(rows))
	items = append(items, rows...)
	return common.List(items, int64(total), page, limit)
}

func dockerAvailable(ctx context.Context) bool {
	store := support.Store(ctx)
	if cached, ok, _ := store.Get(ctx, "ai:capability:sandbox"); ok {
		return cached == "1"
	}
	available := false
	cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := exec.CommandContext(cmdCtx, "docker", "version", "--format", "{{.Server.Version}}").CombinedOutput(); err == nil {
		available = true
	}
	val := "0"
	if available {
		val = "1"
	}
	_ = store.Set(ctx, "ai:capability:sandbox", val, 60*time.Second)
	return available
}

// Health answers GET /ai/usage/health.
func Health(r *web.Request) *web.Response {
	ctx := r.Context()
	store := support.Store(ctx)
	processes := map[string]any{}
	for _, name := range []string{"ws", "agent-worker", "flow-worker", "sandbox-worker", "scheduler"} {
		hb, ok, err := store.Get(ctx, "ai:heartbeat:"+name)
		if err != nil {
			return envelope.SuccessMsg("ok", map[string]any{
				"processes": map[string]any{}, "queues": nil, "error": "redis_unavailable",
			})
		}
		var at any
		if ok && hb != "" {
			at = support.Int64Of(hb)
		}
		processes[name] = map[string]any{"alive": ok && hb != "", "heartbeat_at": at}
	}
	queues := map[string]any{"agent": nil, "flow": nil, "sandbox": nil}
	for k, name := range map[string]string{"agent": "ai:agent", "flow": "ai:flow", "sandbox": "ai:sandbox"} {
		list, err := store.LRange(ctx, "queue:"+name, 0, -1)
		if err != nil || list == nil {
			list, err = store.LRange(ctx, name, 0, -1)
		}
		if err == nil {
			queues[k] = len(list)
		}
	}
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix()
	todayCalls, _ := aistore.Table("ai_llm_log").WhereGe("created_at", todayStart).Count(ctx)
	return envelope.SuccessMsg("ok", map[string]any{
		"processes":   processes,
		"queues":      queues,
		"today_calls": todayCalls,
		"llm": map[string]any{
			"library": "neuron-core/neuron-ai", "version": "4.1.39", "available": true,
		},
		"vector": map[string]any{
			"driver": aset.Get(ctx, "vector_driver", "none"), "available": false,
		},
		"sandbox": map[string]any{
			"runtime": "docker", "available": dockerAvailable(ctx),
			"enabled": aset.Get(ctx, "sandbox_enabled", "0") == "1",
		},
	})
}

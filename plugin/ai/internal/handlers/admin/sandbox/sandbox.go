// Package sandboxh implements the read-only sandbox job admin endpoints,
// mirroring PHP plugin/ai/app/adminapi/controller/SandboxController.php.
package sandboxh

import (
	"encoding/json"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

func runeCut(s string, max int) string {
	r := []rune(s)
	if max <= 0 || len(r) <= max {
		return s
	}
	return string(r[:max])
}

// JobList answers GET /ai/sandbox/job/list (permission ai:usage:list).
func JobList(r *web.Request) *web.Response {
	ctx := r.Context()
	q := aistore.Table("ai_sandbox_job")
	for _, field := range []string{"source", "status", "task_id", "flow_run_id", "user_id"} {
		if v := r.URL.Query().Get(field); v != "" {
			q = q.WhereEq(field, v)
		}
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).
		Get[models.SandboxJob](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, j := range rows {
		raw, _ := json.Marshal(j)
		item := map[string]any{}
		_ = json.Unmarshal(raw, &item)
		item["code"] = runeCut(j.Code, 200)
		items = append(items, item)
	}
	return common.List(items, int64(total), page, limit)
}

// JobDetail answers GET /ai/sandbox/job/detail (permission ai:usage:list).
func JobDetail(r *web.Request) *web.Response {
	jobID := support.Int64Of(r.URL.Query().Get("job_id"))
	j, err := aistore.Table("ai_sandbox_job").WhereEq("id", jobID).First[models.SandboxJob](r.Context())
	if err != nil || j.ID == 0 {
		return common.FailCode(r, "作业不存在", 404).WithStatus(404)
	}
	raw, _ := json.Marshal(j)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	out["code"] = runeCut(j.Code, 4000)
	var artifacts []any
	_ = json.Unmarshal([]byte(support.StrOf(j.ArtifactsJSON)), &artifacts)
	if artifacts == nil {
		artifacts = []any{}
	}
	out["artifacts"] = artifacts
	return envelope.SuccessMsg("ok", out)
}

// Package flowh implements the admin flow endpoints of the AI plugin
// (PHP app/adminapi/controller/FlowController.php).
//
// Route / permission mapping (all require admin JWT):
//
//	GET    /ai/flow/list                 ai:flow:list
//	GET    /ai/flow/detail               ai:flow:list
//	POST   /ai/flow/create               ai:flow:create
//	GET    /ai/flow/templates            ai:flow:list
//	POST   /ai/flow/create-from-template ai:flow:create
//	POST   /ai/flow/update               ai:flow:update
//	POST   /ai/flow/validate             ai:flow:update
//	POST   /ai/flow/publish              ai:flow:publish
//	DELETE /ai/flow/delete               ai:flow:delete
//	POST   /ai/flow/run                  ai:flow:run
//	GET    /ai/flow/runs                 ai:flow:list
//	GET    /ai/flow/run/detail           ai:flow:list
//	POST   /ai/flow/run/cancel           ai:flow:run
//	POST   /ai/flow/run/confirm          ai:flow:run
//	POST   /ai/flow/run/retry            ai:flow:run
//	POST   /ai/flow/trigger/save         ai:flow:update
//	POST   /ai/flow/trigger/delete       ai:flow:update
//	POST   /ai/flow/trigger-by-code      ai:flow:run
package flowh

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/realtime"
	"madong/plugin/ai/internal/service/common"
	svcflow "madong/plugin/ai/internal/service/flow"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var codeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{1,63}$`)

// FlowList answers GET /ai/flow/list.
func FlowList(r *web.Request) *web.Response {
	ctx := r.Context()
	kw := strings.TrimSpace(r.URL.Query().Get("keyword"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	page, limit := common.Page(r, 20, 100)

	countQ := aistore.Table("ai_flow").WhereNull("deleted_at")
	if kw != "" {
		countQ = countQ.WhereLike("name", "%"+kw+"%", false)
	}
	if status != "" {
		countQ = countQ.WhereEq("status", status)
	}
	total, err := countQ.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	q := aistore.Table("ai_flow").WhereNull("deleted_at")
	if kw != "" {
		q = q.WhereLike("name", "%"+kw+"%", false)
	}
	if status != "" {
		q = q.WhereEq("status", status)
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).Get[models.Flow](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, f := range rows {
		a := rowMap(f)
		graph, _ := svcflow.ParseGraph(f.GraphJSON)
		a["node_count"] = len(support.SliceOf(graph["nodes"]))
		delete(a, "graph_json")
		items = append(items, a)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"items": items, "total": total, "page_no": page, "page_size": limit,
	})
}

// FlowDetail answers GET /ai/flow/detail.
func FlowDetail(r *web.Request) *web.Response {
	ctx := r.Context()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	f, err := aistore.Table("ai_flow").WhereEq("id", id).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || f.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	a := rowMap(f)
	graph, _ := svcflow.ParseGraph(f.GraphJSON)
	if len(support.SliceOf(graph["nodes"])) == 0 && len(support.SliceOf(graph["edges"])) == 0 {
		graph = map[string]any{"nodes": []any{}, "edges": []any{}}
	}
	a["graph"] = graph
	triggers, err := aistore.Table("ai_flow_trigger").WhereEq("flow_id", f.ID).
		WhereNull("deleted_at").OrderBy("id").Get[models.FlowTrigger](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(triggers))
	for _, t := range triggers {
		x := rowMap(t)
		x["config"] = decodeObject(support.StrOf(t.ConfigJSON))
		items = append(items, x)
	}
	a["triggers"] = items
	return envelope.SuccessMsg("ok", a)
}

// FlowCreate answers POST /ai/flow/create.
func FlowCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	name := strings.TrimSpace(support.StrOf(in["name"]))
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return common.FailCode(r, "名称必填且不超过 64 字", 0)
	}
	code := strings.TrimSpace(support.StrOf(in["code"]))
	if code != "" {
		if !codeRe.MatchString(code) {
			return common.FailCode(r, "流程编码需以字母开头，2-64 位字母数字下划线点横线", 0)
		}
		if exists, err := flowCodeExists(ctx, code, ""); err != nil {
			return common.Fail(r, err)
		} else if exists {
			return common.FailCode(r, "流程编码已存在："+code, 0)
		}
	}
	graph := map[string]any{"nodes": []any{}, "edges": []any{}}
	warnings := []string{}
	if hasGraphInput(in) {
		parsed, err := svcflow.ParseGraphInput(in)
		if err != nil {
			return common.FailCode(r, err.Error(), 0)
		}
		graph = parsed
		if errs := svcflow.Errors(graph); len(errs) > 0 {
			return common.FailCode(r, "流程图校验失败："+strings.Join(errs, "；"), 0)
		}
		warnings = svcflow.Warnings(graph)
	}
	id := snowflake.Next()
	now := support.NowUnix()
	var codeVal any
	if code != "" {
		codeVal = code
	}
	err := aistore.Table("ai_flow").Insert(ctx, aistore.Values{
		"id": id, "tenant_id": support.Int64Of(in["tenant_id"]),
		"name": name, "code": codeVal,
		"description": support.StrOf(in["description"]),
		"category":    valueOr(support.StrOf(in["category"]), "general"),
		"icon":        support.StrOf(in["icon"]),
		"graph_json":  support.JSONString(graph),
		"version":     1, "status": "draft",
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": support.StrOf(id), "warnings": warnings})
}

// FlowTemplates answers GET /ai/flow/templates (WorkspaceCatalogService::flowTemplates).
func FlowTemplates(r *web.Request) *web.Response {
	rows, err := aistore.Table("ai_flow").WhereEq("is_template", 1).WhereEq("status", "disabled").
		WhereNull("deleted_at").OrderBy("id").Get[models.Flow](r.Context())
	if err != nil {
		return envelope.SuccessMsg("ok", map[string]any{"items": []any{}})
	}
	items := make([]map[string]any, 0, len(rows))
	for _, f := range rows {
		graph, _ := svcflow.ParseGraph(f.GraphJSON)
		items = append(items, map[string]any{
			"id":           support.StrOf(f.ID),
			"template_key": support.StrOf(f.TemplateKey),
			"name":         f.Name,
			"description":  f.Description,
			"nodes_count":  len(support.SliceOf(graph["nodes"])),
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// FlowCreateFromTemplate answers POST /ai/flow/create-from-template.
func FlowCreateFromTemplate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	key := support.StrOf(in["template_key"])
	template, err := aistore.Table("ai_flow").WhereEq("template_key", key).WhereEq("is_template", 1).
		WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || template.ID == 0 {
		return common.FailCode(r, "编排模板不存在", 404)
	}
	graph, err := svcflow.ParseGraph(template.GraphJSON)
	if err != nil {
		return common.FailCode(r, err.Error(), 0)
	}
	if errs := svcflow.Errors(graph); len(errs) > 0 {
		return common.FailCode(r, "模板图数据无效："+strings.Join(errs, "；"), 0)
	}
	name := support.StrOf(in["name"])
	if name == "" {
		name = template.Name + "（副本）"
	}
	id := snowflake.Next()
	now := support.NowUnix()
	err = aistore.Table("ai_flow").Insert(ctx, aistore.Values{
		"id": id, "tenant_id": template.TenantID, "name": name,
		"description": template.Description, "category": template.Category,
		"icon": template.Icon, "graph_json": support.JSONString(graph),
		"version": 1, "status": "draft", "is_template": 0, "template_key": nil,
		"created_by": adminID(r), "created_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"flow_id": support.StrOf(id)})
}

// FlowUpdate answers POST /ai/flow/update.
func FlowUpdate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	row, err := aistore.Table("ai_flow").WhereEq("id", id).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || row.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	if _, ok := in["version"]; ok && support.Int64Of(in["version"]) != row.Version {
		return common.Fail(r, errors.New("ai_flow_version_conflict"))
	}
	values := aistore.Values{"updated_at": support.NowUnix()}
	if name, ok := in["name"]; ok {
		values["name"] = strings.TrimSpace(support.StrOf(name))
	}
	if codeRaw, ok := in["code"]; ok {
		code := strings.TrimSpace(support.StrOf(codeRaw))
		if code != "" {
			if !codeRe.MatchString(code) {
				return common.FailCode(r, "流程编码需以字母开头，2-64 位字母数字下划线点横线", 0)
			}
			if exists, err := flowCodeExists(ctx, code, id); err != nil {
				return common.Fail(r, err)
			} else if exists {
				return common.FailCode(r, "流程编码已存在："+code, 0)
			}
			values["code"] = code
		} else {
			values["code"] = nil
		}
	}
	if v, ok := in["description"]; ok {
		values["description"] = support.StrOf(v)
	}
	if v, ok := in["category"]; ok {
		values["category"] = support.StrOf(v)
	}
	warnings := []string{}
	if hasGraphInput(in) {
		graph, err := svcflow.ParseGraphInput(in)
		if err != nil {
			return common.FailCode(r, err.Error(), 0)
		}
		if errs := svcflow.Errors(graph); len(errs) > 0 {
			return common.FailCode(r, "流程图校验失败："+strings.Join(errs, "；"), 0)
		}
		warnings = svcflow.Warnings(graph)
		values["graph_json"] = support.JSONString(graph)
	}
	values["version"] = row.Version + 1
	if _, err := aistore.Table("ai_flow").WhereEq("id", id).Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"version": row.Version + 1, "warnings": warnings})
}

// FlowValidate answers POST /ai/flow/validate.
func FlowValidate(r *web.Request) *web.Response {
	in := support.InputAll(r)
	graph, err := svcflow.ParseGraphInput(in)
	if err != nil {
		return common.Fail(r, err)
	}
	issues := svcflow.Issues(graph)
	errs := []string{}
	warns := []string{}
	seenErr, seenWarn := map[string]bool{}, map[string]bool{}
	for _, issue := range issues {
		if issue.Level == "error" {
			if !seenErr[issue.Message] {
				seenErr[issue.Message] = true
				errs = append(errs, issue.Message)
			}
		} else if !seenWarn[issue.Message] {
			seenWarn[issue.Message] = true
			warns = append(warns, issue.Message)
		}
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"valid": len(errs) == 0, "errors": errs, "warnings": warns, "issues": issues,
	})
}

// FlowPublish answers POST /ai/flow/publish.
func FlowPublish(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	row, err := aistore.Table("ai_flow").WhereEq("id", id).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || row.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	status := valueOr(support.StrOf(in["status"]), "enabled")
	if status != "enabled" && status != "disabled" {
		return common.FailCode(r, "状态不合法", 0)
	}
	if status == "enabled" {
		graph, _ := svcflow.ParseGraph(row.GraphJSON)
		if errs := svcflow.Errors(graph); len(errs) > 0 {
			return common.FailCode(r, strings.Join(errs, "；"), 0)
		}
	} else {
		_, _ = aistore.Table("ai_flow_run").WhereEq("flow_id", row.ID).WhereEq("status", "queued").Update(ctx, aistore.Values{
			"status": "cancelled", "error_msg": "流程已停用",
			"finished_at": support.NowUnix(), "updated_at": support.NowUnix(),
		})
	}
	if _, err := aistore.Table("ai_flow").WhereEq("id", id).Update(ctx, aistore.Values{
		"status": status, "updated_at": support.NowUnix(),
	}); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// FlowDelete answers DELETE /ai/flow/delete.
func FlowDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	row, err := aistore.Table("ai_flow").WhereEq("id", id).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || row.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	running, err := aistore.Table("ai_flow_run").WhereEq("flow_id", row.ID).
		WhereIn("status", []string{"queued", "running", "waiting"}).Exists(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	if running {
		return common.FailCode(r, "存在运行中的实例，不能删除", 0)
	}
	_, err = aistore.Table("ai_flow").WhereEq("id", id).Update(ctx, aistore.Values{
		"deleted_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// FlowRun answers POST /ai/flow/run.
func FlowRun(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	row, err := aistore.Table("ai_flow").WhereEq("id", support.StrOf(in["id"])).
		WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || row.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	if row.Status != "enabled" {
		return common.Fail(r, errors.New("ai_flow_not_enabled"))
	}
	var input any = map[string]any{}
	switch v := in["input"].(type) {
	case string:
		decoded := decodeObject(v)
		if decoded != nil {
			input = decoded
		}
	case map[string]any:
		input = v
	}
	runID := snowflake.Next()
	now := support.NowUnix()
	err = aistore.Table("ai_flow_run").Insert(ctx, aistore.Values{
		"id": runID, "tenant_id": row.TenantID, "flow_id": row.ID,
		"flow_version": row.Version, "trigger_id": 0, "trigger_type": "manual",
		"status": "queued", "graph_snapshot": row.GraphJSON,
		"input_json": support.JSONString(input), "user_type": "admin",
		"user_id": adminID(r), "created_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	storePermissions(r, runID)
	if err := svcflow.Enqueue(ctx, svcflow.Payload{RunID: runID}, 0); err != nil {
		return common.Fail(r, errors.New("ai_base_queue_failed"))
	}
	return envelope.SuccessMsg("ok", map[string]any{"run_id": support.StrOf(runID)})
}

// FlowRuns answers GET /ai/flow/runs.
func FlowRuns(r *web.Request) *web.Response {
	ctx := r.Context()
	flowID := strings.TrimSpace(r.URL.Query().Get("flow_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	page, limit := common.Page(r, 20, 100)
	countQ := aistore.Table("ai_flow_run")
	q := aistore.Table("ai_flow_run")
	if flowID != "" {
		countQ = countQ.WhereEq("flow_id", flowID)
		q = q.WhereEq("flow_id", flowID)
	}
	if status != "" {
		countQ = countQ.WhereEq("status", status)
		q = q.WhereEq("status", status)
	}
	total, err := countQ.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("id").Offset((page - 1) * limit).Limit(limit).Get[models.FlowRun](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"items": rows, "total": total, "page_no": page, "page_size": limit,
	})
}

// FlowRunDetail answers GET /ai/flow/run/detail.
func FlowRunDetail(r *web.Request) *web.Response {
	ctx := r.Context()
	runID := strings.TrimSpace(r.URL.Query().Get("run_id"))
	run, err := aistore.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || run.ID == 0 {
		return common.FailCode(r, "运行实例不存在", 404)
	}
	logs, err := aistore.Table("ai_flow_run_log").WhereEq("run_id", run.ID).
		OrderBy("seq").Get[models.FlowRunLog](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(logs))
	for _, l := range logs {
		a := rowMap(l)
		a["input"] = decodeAny(support.StrOf(l.InputJSON))
		a["output"] = decodeAny(support.StrOf(l.OutputJSON))
		items = append(items, a)
	}
	return envelope.SuccessMsg("ok", map[string]any{"run": rowMap(run), "logs": items})
}

// FlowRunCancel answers POST /ai/flow/run/cancel.
func FlowRunCancel(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	runID := support.StrOf(in["run_id"])
	run, err := aistore.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || run.ID == 0 {
		return common.FailCode(r, "运行实例不存在", 404)
	}
	if run.Status == "success" || run.Status == "failed" || run.Status == "cancelled" {
		return envelope.SuccessMsg("ok", map[string]any{})
	}
	_, _ = aistore.Table("ai_flow_run").WhereEq("id", runID).Update(ctx, aistore.Values{
		"status": "cancelled", "error_msg": "用户取消",
		"finished_at": support.NowUnix(), "updated_at": support.NowUnix(),
	})
	_ = support.Store(ctx).Set(ctx, "ai:cancel:flow:"+runID, "1", 1800*time.Second)
	return envelope.SuccessMsg("ok", map[string]any{})
}

// FlowRunConfirm answers POST /ai/flow/run/confirm.
func FlowRunConfirm(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	runID := support.StrOf(in["run_id"])
	run, err := aistore.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || run.ID == 0 {
		return common.FailCode(r, "运行实例不存在", 404)
	}
	if run.Status != "waiting" {
		return common.Fail(r, errors.New("ai_flow_run_not_waiting"))
	}
	decision := strings.ToLower(strings.TrimSpace(valueOr(support.StrOf(in["decision"]), "approve")))
	if decision != "approve" && decision != "reject" {
		return common.FailCode(r, "决策参数不合法（仅支持 approve / reject）", 0)
	}
	log, err := aistore.Table("ai_flow_run_log").WhereEq("run_id", runID).WhereEq("status", "waiting").
		OrderByDesc("seq").First[models.FlowRunLog](ctx)
	if err != nil || log.ID == 0 {
		return common.Fail(r, errors.New("ai_flow_run_not_waiting"))
	}
	operatorID := adminID(r)
	out := decodeObject(support.StrOf(log.OutputJSON))
	out["decision"] = decision
	out["decided_by"] = operatorID
	out["decided_at"] = support.NowUnix()
	if decision == "approve" {
		affected, err := aistore.Table("ai_flow_run").WhereEq("id", runID).WhereEq("status", "waiting").
			Update(ctx, aistore.Values{"status": "running", "updated_at": support.NowUnix()})
		if err != nil || affected == 0 {
			return common.Fail(r, errors.New("ai_flow_run_not_waiting"))
		}
		_, _ = aistore.Table("ai_flow_run_log").WhereEq("id", log.ID).Update(ctx, aistore.Values{
			"status": "success", "output_json": support.JSONString(out),
			"finished_at": support.NowUnix(),
		})
		storePermissions(r, run.ID)
		if err := svcflow.Enqueue(ctx, svcflow.Payload{
			RunID: run.ID, Resume: &svcflow.ResumePayload{NodeID: log.NodeID},
		}, 0); err != nil {
			_, _ = aistore.Table("ai_flow_run").WhereEq("id", runID).WhereEq("status", "running").
				Update(ctx, aistore.Values{"status": "waiting", "updated_at": support.NowUnix()})
			_, _ = aistore.Table("ai_flow_run_log").WhereEq("id", log.ID).Update(ctx, aistore.Values{
				"status": "waiting", "finished_at": nil,
			})
			return common.FailCode(r, "恢复运行失败："+err.Error(), 0)
		}
		return envelope.SuccessMsg("ok", map[string]any{"run_id": runID, "status": "resuming"})
	}
	affected, err := aistore.Table("ai_flow_run").WhereEq("id", runID).WhereEq("status", "waiting").
		Update(ctx, aistore.Values{
			"status": "cancelled", "error_msg": "用户拒绝",
			"finished_at": support.NowUnix(), "updated_at": support.NowUnix(),
		})
	if err != nil || affected == 0 {
		return common.Fail(r, errors.New("ai_flow_run_not_waiting"))
	}
	_, _ = aistore.Table("ai_flow_run_log").WhereEq("id", log.ID).Update(ctx, aistore.Values{
		"status": "failed", "error_msg": "用户拒绝",
		"output_json": support.JSONString(out), "finished_at": support.NowUnix(),
	})
	fresh, err := aistore.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || fresh.ID == 0 {
		fresh = run
	}
	notifyStatus(ctx, fresh, "cancelled")
	return envelope.SuccessMsg("ok", map[string]any{"run_id": runID, "status": "cancelled"})
}

// FlowRunRetry answers POST /ai/flow/run/retry.
func FlowRunRetry(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	runID := support.StrOf(in["run_id"])
	run, err := aistore.Table("ai_flow_run").WhereEq("id", runID).First[models.FlowRun](ctx)
	if err != nil || run.ID == 0 {
		return common.FailCode(r, "运行实例不存在", 404)
	}
	if run.Status != "failed" && run.Status != "cancelled" {
		return common.FailCode(r, "仅失败或已取消的运行可以重试", 0)
	}
	flow, err := aistore.Table("ai_flow").WhereEq("id", run.FlowID).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || flow.ID == 0 || flow.Status != "enabled" {
		return common.Fail(r, errors.New("ai_flow_not_enabled"))
	}
	newID := snowflake.Next()
	now := support.NowUnix()
	err = aistore.Table("ai_flow_run").Insert(ctx, aistore.Values{
		"id": newID, "tenant_id": run.TenantID, "flow_id": run.FlowID,
		"flow_version": flow.Version, "trigger_id": 0, "trigger_type": "manual",
		"status": "queued", "graph_snapshot": flow.GraphJSON,
		"input_json": run.InputJSON, "user_type": "admin",
		"user_id": adminID(r), "created_at": now, "updated_at": now,
	})
	if err != nil {
		return common.Fail(r, err)
	}
	storePermissions(r, newID)
	if err := svcflow.Enqueue(ctx, svcflow.Payload{RunID: newID}, 0); err != nil {
		return common.Fail(r, errors.New("ai_base_queue_failed"))
	}
	return envelope.SuccessMsg("ok", map[string]any{"run_id": support.StrOf(newID)})
}

// TriggerSave answers POST /ai/flow/trigger/save.
func TriggerSave(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	flowID := support.StrOf(in["flow_id"])
	flow, err := aistore.Table("ai_flow").WhereEq("id", flowID).WhereNull("deleted_at").First[models.Flow](ctx)
	if err != nil || flow.ID == 0 {
		return common.FailCode(r, "流程不存在", 404)
	}
	triggerType := valueOr(support.StrOf(in["type"]), "manual")
	if !inStrings(triggerType, []string{"manual", "schedule", "api"}) {
		return common.FailCode(r, "触发类型不合法", 0)
	}
	config := decodeObject(support.StrOf(in["config_json"]))
	if raw, ok := in["config"]; ok {
		if m, ok := raw.(map[string]any); ok {
			config = m
		} else {
			config = map[string]any{}
		}
	}
	if config == nil {
		config = map[string]any{}
	}
	var existing *models.FlowTrigger
	if id := support.StrOf(in["id"]); id != "" {
		row, err := aistore.Table("ai_flow_trigger").WhereEq("id", id).
			WhereNull("deleted_at").First[models.FlowTrigger](ctx)
		if err != nil || row.ID == 0 {
			return common.FailCode(r, "触发器不存在", 404)
		}
		if row.FlowID != flow.ID {
			return common.FailCode(r, "触发器不属于当前流程", 0)
		}
		existing = &row
	}
	if triggerType == "api" {
		code := strings.TrimSpace(support.StrOf(config["code"]))
		if !codeRe.MatchString(code) {
			return common.FailCode(r, "API 触发器需配置合法 code（字母开头，2-64 位字母数字下划线点横线）", 0)
		}
		exceptID := ""
		if existing != nil {
			exceptID = support.StrOf(existing.ID)
		}
		if exists, err := apiCodeExists(ctx, code, exceptID); err != nil {
			return common.Fail(r, err)
		} else if exists {
			return common.FailCode(r, "触发器 code 已存在："+code, 0)
		}
		config["code"] = code
	}
	var nextRun any
	if triggerType == "schedule" {
		cron := support.StrOf(config["cron"])
		if !(support.Cron{}).Valid(cron) {
			return common.FailCode(r, "cron 表达式不合法（标准 5 段）", 0)
		}
		ts, err := (support.Cron{}).Next(cron, support.NowUnix())
		if err != nil {
			return common.FailCode(r, "cron 表达式无法计算下次执行时间", 0)
		}
		nextRun = ts
	}
	values := aistore.Values{
		"flow_id": flow.ID, "type": triggerType,
		"config_json": support.JSONString(config),
		"status":      support.Int64Of(in["status"]),
		"next_run_at": nextRun,
		"updated_at":  support.NowUnix(),
	}
	if _, ok := in["status"]; !ok {
		values["status"] = 1
	}
	if existing != nil {
		if _, err := aistore.Table("ai_flow_trigger").WhereEq("id", existing.ID).Update(ctx, values); err != nil {
			return common.Fail(r, err)
		}
		return envelope.SuccessMsg("ok", map[string]any{"id": support.StrOf(existing.ID)})
	}
	id := snowflake.Next()
	values["id"] = id
	values["tenant_id"] = flow.TenantID
	values["created_at"] = support.NowUnix()
	if err := aistore.Table("ai_flow_trigger").Insert(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": support.StrOf(id)})
}

// TriggerDelete answers POST /ai/flow/trigger/delete.
func TriggerDelete(r *web.Request) *web.Response {
	in := support.InputAll(r)
	id := support.StrOf(in["id"])
	if id != "" {
		_, _ = aistore.Table("ai_flow_trigger").WhereEq("id", id).
			WhereNull("deleted_at").Update(r.Context(), aistore.Values{
			"deleted_at": support.NowUnix(), "updated_at": support.NowUnix(),
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{})
}

// TriggerByCode answers POST /ai/flow/trigger-by-code.
func TriggerByCode(r *web.Request) *web.Response {
	in := support.InputAll(r)
	code := strings.TrimSpace(support.StrOf(in["code"]))
	payload := map[string]any{}
	switch v := in["payload"].(type) {
	case string:
		payload = decodeObject(v)
	case map[string]any:
		payload = v
	}
	actor := svcflow.TriggerActor{
		UserType:    "admin",
		UserID:      adminID(r),
		TenantID:    support.Int64Of(in["tenant_id"]),
		Permissions: []string{"*"},
	}
	runID, err := svcflow.TriggerByCode(r.Context(), code, payload, actor)
	if err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"run_id": support.StrOf(runID)})
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func hasGraphInput(in map[string]any) bool {
	if _, ok := in["graph"]; ok {
		return true
	}
	if s, ok := in["graph_json"].(string); ok && strings.TrimSpace(s) != "" {
		return true
	}
	return false
}

func flowCodeExists(ctx context.Context, code, exceptID string) (bool, error) {
	q := aistore.Table("ai_flow").WhereEq("code", code)
	if exceptID != "" {
		q = q.WhereNe("id", exceptID)
	}
	return q.Exists(ctx)
}

func apiCodeExists(ctx context.Context, code, exceptID string) (bool, error) {
	rows, err := aistore.Table("ai_flow_trigger").WhereEq("type", "api").
		WhereNull("deleted_at").Get[models.FlowTrigger](ctx)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if exceptID != "" && support.StrOf(row.ID) == exceptID {
			continue
		}
		cfg := decodeObject(support.StrOf(row.ConfigJSON))
		if strings.TrimSpace(support.StrOf(cfg["code"])) == code {
			return true, nil
		}
	}
	return false, nil
}

func storePermissions(r *web.Request, runID int64) {
	perms := []string{"*"}
	svcflow.StorePermissions(r.Context(), runID, perms)
}

func notifyStatus(ctx context.Context, run models.FlowRun, status string) {
	if run.UserType != "admin" || run.UserID <= 0 {
		return
	}
	_, _ = realtime.Publish(ctx, "admin:admin:"+strconv.FormatInt(run.UserID, 10), map[string]any{
		"e": "notify",
		"d": map[string]any{
			"type": "flow_status", "run_id": support.StrOf(run.ID),
			"flow_id": support.StrOf(run.FlowID), "status": status,
		},
	}, "")
}

func decodeAny(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil
	}
	return out
}

func valueOr(v, fallback string) string {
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

func adminID(r *web.Request) int64 { return support.NewContext(r, "admin").UserID }

func decodeObject(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal([]byte(raw), &out) != nil || out == nil {
		return map[string]any{}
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

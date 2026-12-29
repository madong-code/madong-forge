// Package model implements the admin AI model/provider endpoints ported from
// PHP plugin/ai/app/adminapi/controller/ModelController.php.
package model

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"madong/plugin/ai/internal/models"
	"madong/plugin/ai/internal/service/common"
	llm "madong/plugin/ai/internal/service/llm"
	aistore "madong/plugin/ai/internal/store"
	"madong/plugin/ai/internal/support"
)

var httpURLRe = regexp.MustCompile(`^https?://`)

var scenes = []string{
	"chat", "assistant", "task_plan", "task_exec", "flow_llm", "title", "agent_preview", "embed",
}

func strVal(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case bool:
		if x {
			return "1"
		}
		return ""
	case float64, float32, int, int64, int32, uint64, json.Number:
		return strings.TrimSpace(support.StrOf(x))
	default:
		return ""
	}
}

func present(in map[string]any, key string) (any, bool) {
	v, ok := in[key]
	return v, ok && v != nil
}

func phpTruthy(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != "" && x != "0"
	case float64, float32, int, int64, int32, uint64, json.Number:
		return support.Int64Of(v) != 0
	case map[string]any:
		return len(x) > 0
	case []any:
		return len(x) > 0
	default:
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.Map, reflect.Slice, reflect.Array:
			return rv.Len() > 0
		default:
			return true
		}
	}
}

func clampInt(v any, min, max, def int) int64 {
	n := support.IntOf(v)
	if n == 0 && v == nil {
		n = def
	}
	if n < min {
		n = min
	}
	if n > max {
		n = max
	}
	return int64(n)
}

func floatVal(v any, def float64) float64 {
	if v == nil {
		return def
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return def
		}
		return f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return def
		}
		return f
	default:
		return float64(support.Int64Of(v))
	}
}

func failNotFound(r *web.Request, msg string) *web.Response {
	return common.FailCode(r, msg, 404).WithStatus(http.StatusNotFound)
}

func successEmpty() *web.Response {
	return envelope.SuccessMsg("ok", map[string]any{})
}

func masks(p models.Provider) map[string]any {
	raw, _ := json.Marshal(p)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	delete(out, "api_key_cipher")
	out["api_key_mask"] = p.ApiKeyMask
	out["api_key_configured"] = support.StrOf(p.ApiKeyCipher) != ""
	return out
}

func rowMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func normalizeCaps(caps map[string]any) map[string]any {
	out := map[string]any{
		"vision": 0, "reasoning": 0, "tools": 0, "json": 0, "embedding": 0,
	}
	for k := range out {
		if phpTruthy(caps[k]) {
			out[k] = 1
		}
	}
	if support.Int64Of(out["embedding"]) == 1 {
		out["vision"], out["reasoning"], out["tools"], out["json"] = 0, 0, 0, 0
	}
	return out
}

func decodeCaps(raw string) map[string]any {
	caps := map[string]any{}
	_ = support.ParseJSON(raw, &caps)
	return caps
}

func encryptAPIKey(key string) (cipher, mask string, err error) {
	box := support.SecretBox{}
	if _, err := box.Generate(); err != nil {
		return "", "", err
	}
	cipher, err = box.Encrypt(key)
	if err != nil {
		return "", "", err
	}
	return cipher, box.Mask(key), nil
}

func unbindModel(ctx context.Context, modelID int64) {
	now := support.NowUnix()
	_, _ = aistore.Table("ai_scene_model").WhereEq("model_id", modelID).
		Update(ctx, aistore.Values{"model_id": 0, "updated_at": now})
	_, _ = aistore.Table("ai_agent").WhereEq("model_id", modelID).
		Update(ctx, aistore.Values{"model_id": 0, "updated_at": now})
}

func softDelete(ctx context.Context, table string, id int64) {
	now := support.NowUnix()
	_, _ = aistore.Table(table).WhereEq("id", id).WhereNull("deleted_at").
		Update(ctx, aistore.Values{"deleted_at": now, "updated_at": now})
}

func resetDefaults(ctx context.Context, exceptID int64) {
	_, _ = aistore.Table("ai_model").WhereNe("id", exceptID).WhereNull("deleted_at").
		Update(ctx, aistore.Values{"is_default": 0, "updated_at": support.NowUnix()})
}

// ProviderList answers GET /ai/provider/list.
func ProviderList(r *web.Request) *web.Response {
	ctx := r.Context()
	q := aistore.Table("ai_provider").WhereNull("deleted_at")
	if kw := strings.TrimSpace(r.URL.Query().Get("keyword")); kw != "" {
		q = q.WhereContains("name", kw)
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderBy("sort").OrderByDesc("id").ForPage(page, limit).Get[models.Provider](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, masks(row))
	}
	return common.List(items, int64(total), page, limit)
}

// ProviderDetail answers GET /ai/provider/detail.
func ProviderDetail(r *web.Request) *web.Response {
	ctx := r.Context()
	id := support.Int64Of(r.URL.Query().Get("id"))
	row, err := aistore.Table("ai_provider").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Provider](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "接入点不存在")
	}
	return envelope.SuccessMsg("ok", masks(row))
}

// ProviderCreate answers POST /ai/provider/create.
func ProviderCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	name := strVal(in["name"])
	baseURL := strVal(in["base_url"])
	if name == "" || baseURL == "" || !httpURLRe.MatchString(baseURL) {
		return common.FailCode(r, "名称与 http(s) 接口地址必填", 0)
	}
	cipher, mask := "", ""
	if key := strVal(in["api_key"]); key != "" {
		var err error
		cipher, mask, err = encryptAPIKey(key)
		if err != nil {
			return common.Fail(r, err)
		}
	}
	var extraHeaders any
	if v, ok := present(in, "extra_headers"); ok {
		extraHeaders = support.JSONString(v)
	}
	info := support.NewContext(r, "admin")
	now := support.NowUnix()
	id := snowflake.Next()
	values := aistore.Values{
		"id":                 id,
		"tenant_id":          info.TenantID,
		"name":               name,
		"protocol":           "openai",
		"base_url":           baseURL,
		"api_key_cipher":     cipher,
		"api_key_mask":       mask,
		"extra_headers_json": extraHeaders,
		"timeout_seconds":    clampInt(in["timeout_seconds"], 5, 300, 120),
		"status":             support.Int64Of(in["status"]),
		"sort":               support.Int64Of(in["sort"]),
		"remark":             strVal(in["remark"]),
		"created_at":         now,
		"updated_at":         now,
		"created_by":         info.UserID,
		"updated_by":         info.UserID,
	}
	if _, ok := present(in, "status"); !ok {
		values["status"] = 1
	}
	if err := aistore.Table("ai_provider").Insert(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// ProviderUpdate answers POST /ai/provider/update.
func ProviderUpdate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_provider").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Provider](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "接入点不存在")
	}
	values := aistore.Values{}
	if v, ok := present(in, "name"); ok {
		values["name"] = strVal(v)
	}
	if v, ok := present(in, "base_url"); ok {
		baseURL := strVal(v)
		if !httpURLRe.MatchString(baseURL) {
			return common.FailCode(r, "接口地址需为 http(s) URL", 0)
		}
		values["base_url"] = baseURL
	}
	if v, ok := present(in, "timeout_seconds"); ok {
		values["timeout_seconds"] = clampInt(v, 5, 300, 120)
	}
	if v, ok := present(in, "status"); ok {
		values["status"] = support.Int64Of(v)
	}
	if v, ok := present(in, "sort"); ok {
		values["sort"] = support.Int64Of(v)
	}
	if v, ok := present(in, "remark"); ok {
		values["remark"] = strVal(v)
	}
	if key := strVal(in["api_key"]); key != "" && !strings.Contains(key, "****") {
		cipher, mask, err := encryptAPIKey(key)
		if err != nil {
			return common.Fail(r, err)
		}
		values["api_key_cipher"] = cipher
		values["api_key_mask"] = mask
	}
	info := support.NewContext(r, "admin")
	values["updated_at"] = support.NowUnix()
	values["updated_by"] = info.UserID
	if _, err := aistore.Table("ai_provider").WhereEq("id", id).WhereNull("deleted_at").
		Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	return successEmpty()
}

// ProviderDelete answers DELETE /ai/provider/delete.
func ProviderDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	idStr := strVal(in["id"])
	if idStr == "" {
		idStr = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	id := support.Int64Of(idStr)
	row, err := aistore.Table("ai_provider").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Provider](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "接入点不存在")
	}
	ids, err := aistore.Table("ai_model").WhereEq("provider_id", id).WhereNull("deleted_at").
		Pluck[int64](ctx, "id")
	if err != nil {
		return common.Fail(r, err)
	}
	for _, modelID := range ids {
		unbindModel(ctx, modelID)
		softDelete(ctx, "ai_model", modelID)
	}
	softDelete(ctx, "ai_provider", id)
	return successEmpty()
}

// ProviderTest answers POST /ai/provider/test.
func ProviderTest(r *web.Request) *web.Response {
	return submitTest(r, "provider")
}

// ModelList answers GET /ai/model/list.
func ModelList(r *web.Request) *web.Response {
	ctx := r.Context()
	q := aistore.Table("ai_model").WhereNull("deleted_at")
	kw := strings.TrimSpace(r.URL.Query().Get("keyword"))
	if kw != "" {
		q = q.WhereGroup(func(sub *aistore.Query) *aistore.Query {
			return sub.WhereLike("name", "%"+kw+"%", false).
				OrWhereLike("model_code", "%"+kw+"%", false)
		})
	}
	if pid := strings.TrimSpace(r.URL.Query().Get("provider_id")); pid != "" {
		q = q.WhereEq("provider_id", support.Int64Of(pid))
	}
	page, limit := common.Page(r, 20, 100)
	total, err := q.Count(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	rows, err := q.OrderByDesc("is_default").OrderBy("sort").OrderByDesc("id").
		ForPage(page, limit).Get[models.Model](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	providers, _ := aistore.Table("ai_provider").WhereNull("deleted_at").
		Get[models.Provider](ctx)
	providerNames := map[int64]string{}
	for _, p := range providers {
		providerNames[p.ID] = p.Name
	}
	items := make([]map[string]any, 0, len(rows))
	for _, m := range rows {
		arr := rowMap(m)
		arr["capabilities"] = decodeCaps(m.CapabilitiesJSON)
		arr["provider_name"] = providerNames[m.ProviderID]
		items = append(items, arr)
	}
	return common.List(items, int64(total), page, limit)
}

// ModelDetail answers GET /ai/model/detail.
func ModelDetail(r *web.Request) *web.Response {
	ctx := r.Context()
	id := support.Int64Of(r.URL.Query().Get("id"))
	row, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Model](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "模型不存在")
	}
	arr := rowMap(row)
	arr["capabilities"] = decodeCaps(row.CapabilitiesJSON)
	return envelope.SuccessMsg("ok", arr)
}

// ModelCreate answers POST /ai/model/create.
func ModelCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	providerID := strVal(in["provider_id"])
	name := strVal(in["name"])
	code := strVal(in["model_code"])
	if providerID == "" || name == "" || code == "" {
		return common.FailCode(r, "接入点、名称、模型标识必填", 0)
	}
	provider, err := aistore.Table("ai_provider").WhereEq("id", support.Int64Of(providerID)).
		WhereNull("deleted_at").First[models.Provider](ctx)
	if err != nil || provider.ID == 0 {
		return common.FailCode(r, "接入点不存在", 0)
	}
	exists, err := aistore.Table("ai_model").WhereEq("provider_id", provider.ID).
		WhereEq("model_code", code).WhereNull("deleted_at").Exists(ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	if exists {
		return common.Fail(r, errors.New("ai_model_code_duplicated"))
	}
	caps := normalizeCaps(support.MapOf(in["capabilities"]))
	isEmbedding := support.Int64Of(caps["embedding"]) == 1
	allowWeb := support.Int64Of(in["allow_web"])
	if _, ok := present(in, "allow_web"); !ok {
		allowWeb = 1
	}
	isDefault := support.Int64Of(in["is_default"])
	id := snowflake.Next()
	info := support.NewContext(r, "admin")
	now := support.NowUnix()
	values := aistore.Values{
		"id":                id,
		"tenant_id":         info.TenantID,
		"provider_id":       provider.ID,
		"name":              name,
		"model_code":        code,
		"capabilities_json": support.JSONString(caps),
		"context_window":    clampInt(in["context_window"], 1024, 1<<30, 32000),
		"max_output":        clampInt(in["max_output"], 1, 1<<30, 4096),
		"temperature":       floatVal(in["temperature"], 0.7),
		"top_p":             floatVal(in["top_p"], 1.0),
		"price_input":       floatVal(in["price_input"], 0),
		"price_output":      floatVal(in["price_output"], 0),
		"rpm_limit":         clampInt(in["rpm_limit"], 0, 1<<30, 0),
		"allow_web":         allowWeb,
		"status":            support.Int64Of(in["status"]),
		"is_default":        isDefault,
		"sort":              support.Int64Of(in["sort"]),
		"remark":            strVal(in["remark"]),
		"created_at":        now,
		"updated_at":        now,
		"created_by":        info.UserID,
		"updated_by":        info.UserID,
	}
	if _, ok := present(in, "status"); !ok {
		values["status"] = 1
	}
	if isEmbedding {
		values["allow_web"] = 0
		values["is_default"] = 0
	}
	if err := aistore.Table("ai_model").Insert(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	if support.Int64Of(values["is_default"]) == 1 {
		resetDefaults(ctx, id)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// ModelUpdate answers POST /ai/model/update.
func ModelUpdate(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Model](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "模型不存在")
	}
	values := aistore.Values{}
	providerChanged := false
	if v, ok := present(in, "provider_id"); ok {
		pidStr := strVal(v)
		if pidStr != strconv.FormatInt(row.ProviderID, 10) {
			pid := support.Int64Of(pidStr)
			p, err := aistore.Table("ai_provider").WhereEq("id", pid).WhereNull("deleted_at").
				First[models.Provider](ctx)
			if err != nil || p.ID == 0 {
				return common.FailCode(r, "接入点不存在", 0)
			}
			values["provider_id"] = p.ID
			row.ProviderID = p.ID
			providerChanged = true
		}
	}
	if v, ok := present(in, "name"); ok {
		values["name"] = strVal(v)
	}
	if v, ok := present(in, "model_code"); ok {
		row.ModelCode = strVal(v)
		values["model_code"] = row.ModelCode
	}
	_, codePresent := present(in, "model_code")
	if providerChanged || codePresent {
		if row.ModelCode == "" {
			return common.FailCode(r, "模型标识必填", 0)
		}
		exists, err := aistore.Table("ai_model").WhereEq("provider_id", row.ProviderID).
			WhereEq("model_code", row.ModelCode).WhereNe("id", id).WhereNull("deleted_at").
			Exists(ctx)
		if err != nil {
			return common.Fail(r, err)
		}
		if exists {
			return common.Fail(r, errors.New("ai_model_code_duplicated"))
		}
	}
	if v, ok := present(in, "capabilities"); ok {
		caps := normalizeCaps(support.MapOf(v))
		row.CapabilitiesJSON = support.JSONString(caps)
		values["capabilities_json"] = row.CapabilitiesJSON
	}
	for _, field := range []string{"context_window", "max_output", "rpm_limit", "allow_web", "status", "is_default", "sort"} {
		if v, ok := present(in, field); ok {
			values[field] = support.Int64Of(v)
		}
	}
	for _, field := range []string{"temperature", "top_p", "price_input", "price_output"} {
		if v, ok := present(in, field); ok {
			values[field] = floatVal(v, 0)
		}
	}
	if v, ok := present(in, "remark"); ok {
		values["remark"] = strVal(v)
	}
	if support.Int64Of(decodeCaps(row.CapabilitiesJSON)["embedding"]) == 1 {
		values["allow_web"] = 0
		values["is_default"] = 0
	}
	info := support.NewContext(r, "admin")
	values["updated_at"] = support.NowUnix()
	values["updated_by"] = info.UserID
	if _, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	if v, ok := present(in, "is_default"); ok && support.Int64Of(v) == 1 {
		resetDefaults(ctx, id)
	}
	return successEmpty()
}

// ModelDelete answers POST /ai/model/delete.
func ModelDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	idStr := strVal(in["id"])
	if idStr == "" {
		idStr = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	id := support.Int64Of(idStr)
	row, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Model](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "模型不存在")
	}
	unbindModel(ctx, id)
	softDelete(ctx, "ai_model", id)
	return successEmpty()
}

// ModelToggle answers POST /ai/model/toggle.
func ModelToggle(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	id := support.Int64Of(in["id"])
	row, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		First[models.Model](ctx)
	if err != nil || row.ID == 0 {
		return failNotFound(r, "模型不存在")
	}
	values := aistore.Values{}
	switch strVal(in["action"]) {
	case "enable":
		values["status"] = 1
	case "disable":
		values["status"] = 0
		values["is_default"] = 0
	case "default":
		values["is_default"] = 1
	}
	info := support.NewContext(r, "admin")
	values["updated_at"] = support.NowUnix()
	values["updated_by"] = info.UserID
	if _, err := aistore.Table("ai_model").WhereEq("id", id).WhereNull("deleted_at").
		Update(ctx, values); err != nil {
		return common.Fail(r, err)
	}
	if strVal(in["action"]) == "default" {
		resetDefaults(ctx, id)
	}
	return successEmpty()
}

// ModelTest answers POST /ai/model/test.
func ModelTest(r *web.Request) *web.Response {
	return submitTest(r, "model")
}

func submitTest(r *web.Request, target string) *web.Response {
	in := support.InputAll(r)
	id := strVal(in["id"])
	draft := support.MapOf(in["draft"])
	if id == "" && len(draft) == 0 {
		return common.FailCode(r, "缺少 id", 0)
	}
	requestID := support.RandomHex(16)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 60*time.Second)
	_ = support.Store(ctx).Set(ctx, "ai:test:"+requestID,
		`{"status":"pending"}`, 120*time.Second)
	go func() {
		defer cancel()
		runModelTest(ctx, requestID, target, id, draft)
	}()
	return envelope.SuccessMsg("ok", map[string]any{"request_id": requestID})
}

func runModelTest(ctx context.Context, requestID, target, id string, draft map[string]any) {
	store := support.Store(ctx)
	save := func(payload map[string]any) {
		_ = store.Set(ctx, "ai:test:"+requestID, support.JSONString(payload), 120*time.Second)
	}
	var (
		baseURL     string
		apiKey      string
		modelCode   string
		headers     = map[string]string{}
		errMsg      string
		temperature = 0.7
		topP        = 1.0
		maxOutput   = 64.0
	)
	if target == "provider" {
		p, err := aistore.Table("ai_provider").WhereEq("id", support.Int64Of(id)).
			WhereNull("deleted_at").First[models.Provider](ctx)
		if err != nil || p.ID == 0 {
			errMsg = "接入点不存在"
		} else {
			baseURL = strVal(draft["base_url"])
			if baseURL == "" {
				baseURL = p.BaseURL
			}
			apiKey = strVal(draft["api_key"])
			if apiKey == "" {
				apiKey, _ = (support.SecretBox{}).Decrypt(support.StrOf(p.ApiKeyCipher))
			}
			_ = support.ParseJSON(support.StrOf(p.ExtraHeadersJSON), &headers)
			modelCode = strVal(draft["model"])
			if modelCode == "" {
				sample, err := aistore.Table("ai_model").WhereEq("provider_id", p.ID).
					WhereEq("status", 1).WhereNull("deleted_at").
					OrderByDesc("is_default").OrderBy("sort").OrderByDesc("id").
					First[models.Model](ctx)
				if err == nil && sample.ID > 0 {
					modelCode = sample.ModelCode
					temperature = floatVal(sample.Temperature, 0.7)
					topP = floatVal(sample.TopP, 1.0)
					maxOutput = floatVal(sample.MaxOutput, 64)
				} else {
					modelCode = "gpt-3.5-turbo"
				}
			}
		}
	} else {
		m, err := aistore.Table("ai_model").WhereEq("id", support.Int64Of(id)).
			WhereNull("deleted_at").First[models.Model](ctx)
		if err != nil || m.ID == 0 {
			errMsg = "模型不存在"
		} else {
			p, err := aistore.Table("ai_provider").WhereEq("id", m.ProviderID).
				WhereNull("deleted_at").First[models.Provider](ctx)
			if err != nil || p.ID == 0 {
				errMsg = "接入点不存在"
			} else {
				baseURL = strVal(draft["base_url"])
				if baseURL == "" {
					baseURL = p.BaseURL
				}
				apiKey, _ = (support.SecretBox{}).Decrypt(support.StrOf(p.ApiKeyCipher))
				_ = support.ParseJSON(support.StrOf(p.ExtraHeadersJSON), &headers)
				modelCode = strVal(draft["model_code"])
				if modelCode == "" {
					modelCode = m.ModelCode
				}
				temperature = floatVal(m.Temperature, 0.7)
				topP = floatVal(m.TopP, 1.0)
				maxOutput = floatVal(m.MaxOutput, 64)
			}
		}
	}
	if errMsg != "" {
		save(map[string]any{"status": "failed", "error": errMsg})
		return
	}
	mc := llm.ModelContext{
		BaseURL: baseURL, APIKey: apiKey, ModelCode: modelCode,
		Temperature: temperature, TopP: topP, MaxOutput: int(maxOutput),
		TimeoutSeconds: 30, ExtraHeaders: headers,
	}
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := (llm.Client{}).Chat(callCtx, mc, "You are a helpful assistant.",
		[]llm.Message{{Role: "user", Content: "ping"}}, nil, llm.Options{})
	if err != nil {
		errText := res.Error
		if errText == "" {
			errText = err.Error()
		}
		if strings.Contains(errText, "SSL certificate problem") {
			errText = "上游 SSL 证书校验失败，请在 backend/.env 配置 AI_HTTP_CA_BUNDLE 指向代理根证书：" + errText
		}
		runes := []rune(errText)
		if len(runes) > 200 {
			errText = string(runes[:200])
		}
		save(map[string]any{"status": "failed", "error": errText})
		return
	}
	reply := []rune(res.Content)
	if len(reply) > 100 {
		reply = reply[:100]
	}
	save(map[string]any{
		"status": "done", "latency_ms": res.LatencyMs, "latency": res.LatencyMs,
		"reply": string(reply),
	})
}

// ModelTestResult answers GET /ai/model/test-result.
func ModelTestResult(r *web.Request) *web.Response {
	ctx := r.Context()
	requestID := strings.TrimSpace(r.URL.Query().Get("request_id"))
	if requestID == "" {
		return envelope.SuccessMsg("ok", map[string]any{"status": "pending"})
	}
	raw, ok, err := support.Store(ctx).Get(ctx, "ai:test:"+requestID)
	if err != nil || !ok || raw == "" {
		return envelope.SuccessMsg("ok", map[string]any{"status": "pending"})
	}
	data := map[string]any{}
	if json.Unmarshal([]byte(raw), &data) != nil || len(data) == 0 {
		data = map[string]any{"status": "pending"}
	}
	return envelope.SuccessMsg("ok", data)
}

// ModelScenes answers GET /ai/model/scenes.
func ModelScenes(r *web.Request) *web.Response {
	ctx := r.Context()
	rows, err := aistore.Table("ai_scene_model").WhereNull("deleted_at").
		Get[models.SceneModel](ctx)
	if err != nil {
		return common.Fail(r, err)
	}
	byScene := map[string]int64{}
	for _, row := range rows {
		byScene[row.Scene] = row.ModelID
	}
	items := make([]map[string]any, 0, len(scenes))
	for _, scene := range scenes {
		items = append(items, map[string]any{
			"scene":    scene,
			"model_id": strconv.FormatInt(byScene[scene], 10),
		})
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": items})
}

// ModelSceneSave answers POST /ai/model/scene/save.
func ModelSceneSave(r *web.Request) *web.Response {
	ctx := r.Context()
	in := support.InputAll(r)
	itemsAny := in["items"]
	var entries []any
	if itemsAny == nil {
		entries = []any{in}
	} else if list := support.SliceOf(itemsAny); list != nil {
		entries = list
	} else {
		entries = []any{itemsAny}
	}
	info := support.NewContext(r, "admin")
	for _, entry := range entries {
		item := support.MapOf(entry)
		scene := strVal(item["scene"])
		if scene == "" {
			continue
		}
		modelIDStr := strVal(item["model_id"])
		modelID := int64(0)
		if modelIDStr != "" && modelIDStr != "0" {
			m, err := aistore.Table("ai_model").WhereEq("id", support.Int64Of(modelIDStr)).
				WhereEq("status", 1).WhereNull("deleted_at").First[models.Model](ctx)
			if err != nil || m.ID == 0 {
				return common.FailCode(r, "绑定的模型不存在或未启用", 0)
			}
			isEmb := support.Int64Of(decodeCaps(m.CapabilitiesJSON)["embedding"]) == 1
			if scene == "embed" && !isEmb {
				return common.Fail(r, errors.New("ai_model_embedding_required"))
			}
			if scene != "embed" && isEmb {
				return common.Fail(r, errors.New("ai_agent_model_invalid"))
			}
			modelID = m.ID
		}
		now := support.NowUnix()
		row, err := aistore.Table("ai_scene_model").WhereEq("scene", scene).
			WhereNull("deleted_at").First[models.SceneModel](ctx)
		if err == nil && row.ID > 0 {
			_, err = aistore.Table("ai_scene_model").WhereEq("id", row.ID).
				Update(ctx, aistore.Values{"model_id": modelID, "updated_at": now, "updated_by": info.UserID})
		} else {
			err = aistore.Table("ai_scene_model").Insert(ctx, aistore.Values{
				"id": snowflake.Next(), "tenant_id": info.TenantID,
				"scene": scene, "model_id": modelID,
				"created_at": now, "updated_at": now,
				"created_by": info.UserID, "updated_by": info.UserID,
			})
		}
		if err != nil {
			return common.Fail(r, err)
		}
	}
	return successEmpty()
}

// Aliases for route tables that use the PHP method names directly.
func TestResult(r *web.Request) *web.Response { return ModelTestResult(r) }
func Scenes(r *web.Request) *web.Response     { return ModelScenes(r) }
func SceneSave(r *web.Request) *web.Response  { return ModelSceneSave(r) }

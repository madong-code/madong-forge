// Package config serves /system/config/*: the key-value configuration
// surface. None of the endpoints inherit the PHP generic CRUD — every one
// is a ConfigService call — so the PHP semantics live in services/config
// and data access in services/config. The two anonymous readers
// (group/{group_code}, code/{code}) ride outside the JWT group like the PHP
// AllowAnonymous attributes.
package config

import (
	"errors"
	"go.laravel.com/web"
	svcconfig "madong/apps/admin/services/config"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"net/http"
	"strconv"
	"strings"
)

// GetByGroup answers the group half of GET /system/config/{kind}/{key}
// without a token (the PHP AllowAnonymous): every enabled row of the group
// with JSON contents decoded.
func GetByGroup(r *web.Request) *web.Response {
	ctx := r.Context()

	groupCode := r.PathValue("key")
	if groupCode == "" {
		return envelope.FailMsg("分组编码不能为空")
	}

	enabledOnly := queryBool(r, "enabled_only", true)
	withMetadata := queryBool(r, "with_metadata", false)

	result, err := svcconfig.GetByGroup(ctx, groupCode, enabledOnly, withMetadata)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", result)
}

// GetByCode answers the code half of GET /system/config/{kind}/{key}
// without a token: one row by code (+group_code, default 'default'), the
// site_setting code additionally carrying the storage runtime info.
func GetByCode(r *web.Request) *web.Response {
	ctx := r.Context()

	code := r.PathValue("key")
	if code == "" {
		return envelope.FailMsg("配置编码不能为空")
	}

	groupCode := "default"
	if raw := r.URL.Query().Get("group_code"); raw != "" {
		groupCode = raw
	}

	result, err := svcconfig.GetByCode(ctx, code, groupCode)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", result)
}

// AnonymousReaders dispatches GET /system/config/{kind}/{key} — the two
// token-free readers share one pattern because the ServeMux can't host
// group/{group_code} beside the guarded {code}/value (neither pattern
// dominates the other); {code}/value matches a strict subset of paths and
// still wins its own matches. Any other kind is unknown.
func AnonymousReaders(r *web.Request) *web.Response {
	switch r.PathValue("kind") {
	case "group":
		return GetByGroup(r)
	case "code":
		return GetByCode(r)
	}

	return web.Abort(http.StatusNotFound)
}

// TestEmail answers POST /system/config/test/email: validate, rate-limit,
// and check the SMTP config block. The Go port has no mail transport, so
// the submit lands in the log and the standard result shape rides back.
func TestEmail(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	email := svcconfig.ToString(body["email"])
	templateKey := strings.TrimSpace(svcconfig.ToString(body["template"]))

	result, err := svcconfig.TestEmail(ctx, email, templateKey)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("测试邮件已提交发送", result)
}

// TestSms answers POST /system/config/test/sms with the same contract; the
// route field mirrors the PHP platform switch.
func TestSms(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	mobile := strings.TrimSpace(svcconfig.ToString(body["mobile"]))
	templateKey := strings.TrimSpace(svcconfig.ToString(body["template"]))

	result, err := svcconfig.TestSms(ctx, mobile, templateKey)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("测试短信已提交发送", result)
}

// Store answers POST /system/config: upsert one config by code through the
// ConfigService::update pair.
func Store(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	if err := svcconfig.Store(ctx, body, uid); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("保存成功", []any{})
}

// Update answers PUT /system/config/{code}: the PHP controller always
// passes the three options (name from the body, group_code defaulting to
// ”, enabled defaulting to 0).
func Update(r *web.Request) *web.Response {
	ctx := r.Context()

	code := r.PathValue("code")

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	if err := svcconfig.Update(ctx, code, body, uid); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("更新成功", []any{})
}

// GetValue answers GET /system/config/{code}/value: the dot-path lookup
// inside the decoded content, preferring the requested group and falling
// back to the code alone.
func GetValue(r *web.Request) *web.Response {
	ctx := r.Context()

	code := r.PathValue("code")
	if code == "" {
		return envelope.FailMsg("配置项编码不能为空")
	}

	groupCode := r.URL.Query().Get("group_code")
	key := r.URL.Query().Get("key")
	if groupCode == "" || key == "" {
		return envelope.FailMsg("分组编码和配置键不能为空")
	}

	value, err := svcconfig.GetValue(ctx, code, groupCode, key)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", value)
}

// SetValue answers PUT /system/config/{code}/value: decode, set the
// dot-path, and persist through the upsert.
func SetValue(r *web.Request) *web.Response {
	ctx := r.Context()

	code := r.PathValue("code")
	if code == "" {
		return envelope.FailMsg("配置项编码不能为空")
	}

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	groupCode, _ := body["group_code"].(string)
	key, _ := body["key"].(string)
	if groupCode == "" || key == "" {
		return envelope.FailMsg("分组编码和配置键不能为空")
	}

	uid, _ := shared.RequestUserID(r)
	if err := svcconfig.SetValue(ctx, code, groupCode, key, body["value"], uid); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("更新成功", []any{})
}

// GetAllGrouped answers GET /system/config/all-grouped: every row grouped
// by group_code with JSON contents decoded. Go maps serialize with sorted
// keys, so the PHP sort_groups/sort_configs toggles are accepted but
// inherent here.
func GetAllGrouped(r *web.Request) *web.Response {
	ctx := r.Context()

	enabledOnly := queryBool(r, "enabled_only", true)
	withMetadata := queryBool(r, "with_metadata", false)
	keyBy := r.URL.Query().Get("key_by")

	var groupFilter []string
	if raw := r.URL.Query().Get("group_filter"); raw != "" {
		groupFilter = strings.Split(raw, ",")
	}

	result, err := svcconfig.GetAllGrouped(ctx, enabledOnly, groupFilter, withMetadata, keyBy)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", result)
}

// GetItems answers GET /system/config/items: the paged non-system rows
// ordered by code, each carrying the decoded content as the extra value
// key. The PHP groupCode argument never reaches the query, so it only gets
// the emptiness check here too.
func GetItems(r *web.Request) *web.Response {
	ctx := r.Context()

	groupCode := r.URL.Query().Get("groupCode")
	if groupCode == "" {
		return envelope.FailMsg("分组代码不能为空")
	}

	page := int(queryInt(r, "page", 1))
	pageSize := int(queryInt(r, "pageSize", 20))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	keyword := r.URL.Query().Get("keyword")

	result, err := svcconfig.GetItems(ctx, page, pageSize, keyword)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", result)
}

// CreateItem answers POST /system/config/item: the checked insert with the
// is_sys=0 stamp (the description body key is dropped — the table has no
// such column).
func CreateItem(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	uid, _ := shared.RequestUserID(r)
	if err := svcconfig.CreateItem(ctx, body, uid); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("创建成功", []any{})
}

// ItemDispatch dispatches PUT /system/config/{kind}/{id} — the item row
// write rides one pattern because item/{id} would conflict with the
// {code}/value and {code} wildcards (neither dominates the other); kind
// other than item is unknown. The route keeps the PHP system:config:update
// permission.
func ItemDispatch(r *web.Request) *web.Response {
	if r.PathValue("kind") != "item" {
		return web.Abort(http.StatusNotFound)
	}

	return UpdateItem(r)
}

// UpdateItem answers PUT /system/config/item/{id}: the guarded row update.
// The PHP write of the (column-less) description and the null name/content
// writes would hit SQL errors; the Go port keeps the sane fields only.
func UpdateItem(r *web.Request) *web.Response {
	ctx := r.Context()
	id := crud.PathID(r)
	uid, _ := shared.RequestUserID(r)

	if err := svcconfig.UpdateItem(ctx, id, uid, func() (map[string]any, error) {
		var body map[string]any
		if err := r.BindInto(&body); err != nil {
			return nil, err
		}
		return body, nil
	}); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("更新成功", []any{})
}

// ToggleItem answers PUT /system/config/item/{id}/toggle.
func ToggleItem(r *web.Request) *web.Response {
	ctx := r.Context()
	id := crud.PathID(r)
	uid, _ := shared.RequestUserID(r)

	if err := svcconfig.ToggleItem(ctx, id, uid, func() (map[string]any, error) {
		var body map[string]any
		if err := r.BindInto(&body); err != nil {
			return nil, err
		}
		return body, nil
	}); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("操作成功", []any{})
}

// Delete answers DELETE /system/config/{code}: the guarded soft delete by
// code (+group_code).
func Delete(r *web.Request) *web.Response {
	ctx := r.Context()

	code := r.PathValue("code")
	if code == "" {
		return envelope.FailMsg("配置编码不能为空")
	}

	groupCode := r.URL.Query().Get("group_code")
	if err := svcconfig.Delete(ctx, code, groupCode); err != nil {
		return failConfig(err)
	}

	return envelope.SuccessMsg("删除成功", []any{})
}

// failConfig renders the user-facing copy an internal error carries.
func failConfig(err error) *web.Response {
	var business *svcconfig.BusinessError
	if errors.As(err, &business) {
		return envelope.FailMsg(business.Message)
	}

	return envelope.Fail(err)
}

// queryBool mirrors the PHP truthiness of the string query params.
func queryBool(r *web.Request, key string, fallback bool) bool {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}

	return svcconfig.PhpBool(raw)
}

func queryInt(r *web.Request, key string, fallback int64) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}

	return value
}

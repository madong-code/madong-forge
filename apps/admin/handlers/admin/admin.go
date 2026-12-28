// Package admin serves /system/admin/*: the user-management surface. The
// handlers mirror the PHP AdminController + AdminService pair — the Crud
// list protocol with the dept_id pivot pre-filter, snowflake primary keys,
// the depts/posts/roles relations with their pivots, and the AdminMain
// upsert behind every save. Business logic lives in services/system and
// data access in services/system.
package admin

import (
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// Index answers GET/POST /system/admin with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.AdminOptions)
}

// Show answers GET /system/admin/{id} (the getAdminById shape).
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcsystem.AdminOptions)
}

// Store answers POST /system/admin.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.AdminWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	id, err := svcsystem.AdminStore(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/admin/{id}.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.AdminWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcsystem.AdminUpdate(r.Context(), crud.PathID(r), data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy and BatchDelete answer DELETE /system/admin/{id} and DELETE
// /system/admin; both run the AdminService::batchDelete pipeline.
func Destroy(r *web.Request) *web.Response {
	return batchDeleteAdmins(r)
}

func BatchDelete(r *web.Request) *web.Response {
	return batchDeleteAdmins(r)
}

func batchDeleteAdmins(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcsystem.AdminBatchDelete(r.Context(), ids); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Locked answers PUT /system/admin/{id}/locked.
func Locked(r *web.Request) *web.Response {
	return lockToggle(r, true)
}

// UnLocked answers PUT /system/admin/{id}/unlocked.
func UnLocked(r *web.Request) *web.Response {
	return lockToggle(r, false)
}

func lockToggle(r *web.Request, locked bool) *web.Response {
	ids, err := lockIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("Either id or data must be provided.")
	}

	if err := svcsystem.AdminLockToggle(r.Context(), ids, locked); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// lockIDs mirrors the controller: body data wins, then body id; both empty
// is an error the caller reports.
func lockIDs(r *web.Request) ([]int64, error) {
	body := bodyOf(r)

	raw, ok := body["data"]
	if !ok || crud.IsBlank(raw) {
		raw, ok = body["id"]
		if !ok || crud.IsBlank(raw) {
			return nil, nil
		}
	}

	return crud.ParseIDList(raw)
}

// ChangePassword answers PUT /system/admin/{id}/change-password: bcrypt the
// submitted password (defaulting to 123456) across the id list.
func ChangePassword(r *web.Request) *web.Response {
	body := bodyOf(r)

	ids, err := crud.ParseIDList(body["ids"])
	if err != nil {
		return envelope.Fail(err)
	}

	password := "123456"
	if text := crud.ToString(body["password"]); strings.TrimSpace(text) != "" {
		password = text
	}

	if err := svcsystem.AdminChangePassword(r.Context(), ids, password); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// GrantRole answers POST /system/admin/grant-role (AdminRoleService::save).
func GrantRole(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcsystem.AdminGrantRoleWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcsystem.AdminGrantRole(r.Context(), data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Options answers GET /system/admin/options (the user selector with
// dept/keyword/ids narrowing).
func Options(r *web.Request) *web.Response {
	page := queryInt(r, "page", 1)
	limit := queryInt(r, "limit", 20)
	keywords := r.URL.Query().Get("keywords")
	deptID := queryInt(r, "dept_id", 0)
	ids := r.URL.Query().Get("ids")

	items, total, err := svcsystem.AdminSelector(r.Context(), keywords, int64(deptID), ids, page, limit)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"items": items, "total": total})
}

// bodyOf decodes the JSON body into a map (BindInto rewinds, so this can
// repeat safely).
func bodyOf(r *web.Request) map[string]any {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return map[string]any{}
	}

	return body
}

func queryInt(r *web.Request, key string, fallback int) int {
	text := r.URL.Query().Get(key)
	if text == "" {
		return fallback
	}

	n, err := strconv.Atoi(text)
	if err != nil || n <= 0 {
		return fallback
	}

	return n
}

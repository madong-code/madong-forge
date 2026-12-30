package sysauth

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/web"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// RoleMenuIds answers GET /system/auth/role-menu-ids?role_id=. A missing
// role reads back as an empty list, like RoleService::getPermissionColumns.
func RoleMenuIds(r *web.Request) *web.Response {
	roleID := idQuery(r)
	if roleID == 0 {
		return envelope.SuccessMsg("ok", []any{})
	}

	ids, err := admin.RoleMenuIDs(r.Context(), roleID)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", ids)
}

// RoleScopeIds answers GET /system/auth/role-scope-ids?role_id=.
func RoleScopeIds(r *web.Request) *web.Response {
	roleID := idQuery(r)
	if roleID == 0 {
		return envelope.SuccessMsg("ok", []any{})
	}

	ids, err := admin.RoleScopeDeptIDs(r.Context(), roleID)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", ids)
}

// SaveRoleMenu answers POST /system/auth/save-role-menu with a
// {role_id, menu_id: [...]} body (the PHP data['menu_id'] key).
func SaveRoleMenu(r *web.Request) *web.Response {
	body := map[string]any{}
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	roleID, err := anyToInt64(body["role_id"])
	if err != nil {
		return envelope.Fail(admin.ErrRoleRequired)
	}

	menuIDs, err := anyToInt64Slice(body["menu_id"])
	if err != nil {
		return envelope.Fail(err)
	}

	if err := admin.SaveRoleMenu(r.Context(), roleID, menuIDs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("success", nil)
}

// UserListByRoleId answers GET /system/auth/user-list-by-role-id.
func UserListByRoleId(r *web.Request) *web.Response {
	return runRoleUserListing(r, admin.UsersByRole)
}

// UserListExcludeRoleId answers GET /system/auth/user-list-exclude-role-id.
func UserListExcludeRoleId(r *web.Request) *web.Response {
	return runRoleUserListing(r, admin.UsersExcludingRole)
}

// SaveUserRole answers POST /system/auth/save-user-role with an array of
// {admin_id, role_id} pairs. The body is a JSON array, so it decodes via
// JSONInto (BindInto's input map only carries object bodies).
func SaveUserRole(r *web.Request) *web.Response {
	pairs, err := decodeUserRolePairs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := admin.SaveUserRoles(r.Context(), pairs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("success", nil)
}

// RemoveUserRole answers POST /system/auth/remove-user-role; the body is a
// JSON array like save-user-role, decoded with decodeUserRolePairs.
func RemoveUserRole(r *web.Request) *web.Response {
	pairs, err := decodeUserRolePairs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := admin.RemoveUserRoles(r.Context(), pairs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", nil)
}

// decodeUserRolePairs decodes an array of {admin_id, role_id} pairs. Snowflake
// IDs arrive as strings from the frontend (numeric IDs are also accepted), so
// each field is decoded as a raw JSON value before parsing into int64.
func decodeUserRolePairs(r *web.Request) ([]models.AdminRole, error) {
	var rows []map[string]json.RawMessage
	if err := r.JSONInto(&rows); err != nil {
		return nil, err
	}

	pairs := make([]models.AdminRole, 0, len(rows))
	for _, row := range rows {
		adminID, err := rawIDToInt64(row["admin_id"])
		if err != nil {
			return nil, errors.New("参数错误")
		}
		roleID, err := rawIDToInt64(row["role_id"])
		if err != nil {
			return nil, errors.New("参数错误")
		}
		if adminID == 0 || roleID == 0 {
			return nil, errors.New("参数错误")
		}

		pairs = append(pairs, models.AdminRole{AdminID: adminID, RoleID: roleID})
	}

	return pairs, nil
}

func rawIDToInt64(raw json.RawMessage) (int64, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, errors.New("missing id")
	}
	if text[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return 0, err
		}
		text = strings.TrimSpace(value)
	}

	return strconv.ParseInt(text, 10, 64)
}

// runRoleUserListing shares the query plumbing of the two role user list
// endpoints: role_id plus the exact-match custom fields (filter_format=
// simple drops operator prefixes, so LIKE_ prefixed keys compare for
// equality too), then page/limit.
func runRoleUserListing(r *web.Request, listing func(ctx context.Context, roleID int64, filters map[string]string, page, limit int) (*admin.RoleUserPage, error)) *web.Response {
	query := r.URL.Query()

	roleID := idQuery(r)
	if roleID == 0 {
		return envelope.Fail(errors.New("Role ID is required."))
	}

	filters := map[string]string{}
	for _, field := range []string{"user_name", "real_name", "mobile_phone"} {
		value := query.Get(field)
		if value == "" {
			value = query.Get("LIKE_" + field)
		}

		if value != "" {
			filters[field] = value
		}
	}

	page := intQuery(query.Get("page"), 1)
	limit := intQuery(query.Get("limit"), 10)

	data, err := listing(r.Context(), roleID, filters, page, limit)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", data)
}

// idQuery parses an integer request identifier (role_id) from the query
// string; snowflake IDs arrive as decimal strings.
func idQuery(r *web.Request) int64 {
	return int64Query(r.URL.Query().Get("role_id"), 0)
}

func int64Query(raw string, fallback int64) int64 {
	if parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
		return parsed
	}

	return fallback
}

func intQuery(raw string, fallback int) int {
	if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
		return parsed
	}

	return fallback
}

// anyToInt64 converts a decoded JSON scalar into an int64.
func anyToInt64(value any) (int64, error) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), nil
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	case json.Number:
		return typed.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
	default:
		return 0, errors.New("参数错误")
	}
}

// anyToInt64Slice converts a decoded JSON array into int64s.
func anyToInt64Slice(value any) ([]int64, error) {
	items, ok := value.([]any)
	if !ok {
		if value == nil {
			return []int64{}, nil
		}

		one, err := anyToInt64(value)
		if err != nil {
			return nil, errors.New("参数错误")
		}

		return []int64{one}, nil
	}

	out := make([]int64, 0, len(items))
	for _, item := range items {
		one, err := anyToInt64(item)
		if err != nil {
			return nil, errors.New("参数错误")
		}

		out = append(out, one)
	}

	return out, nil
}

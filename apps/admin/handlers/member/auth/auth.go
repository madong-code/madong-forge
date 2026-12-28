// Package auth serves /member/auth/*.
//
// Endpoints and required permission codes (PHP MemberAuthController; no
// #[AllowAnonymous] on any action):
//
//	GET  /member/auth/perm-code                 -> member:auth:perm_code                 (PermCode)
//	GET  /member/auth/permissions               -> member:auth:permissions               (Permissions)
//	GET  /member/auth/tag-menu-ids              -> member:auth:role_menu_ids             (TagMenuIds)
//	GET  /member/auth/user-list-by-tag-id       -> member:auth:user_list_by_tab_id       (UserListByTagID)
//	GET  /member/auth/user-list-exclude-tag-id  -> member:auth:user_list_exclude_tag     (UserListExcludeTagID)
//	GET  /member/auth/{id}/tag-permissions      -> member:auth:tag_permissions           (PermissionsByTag)
//	POST /member/auth/remove-user-tag           -> member:auth:remove_user_tag           (RemoveUserTag)
//	POST /member/auth/save-tag-menu             -> member:auth:save_tag_menu             (SaveTagMenu)
//	POST /member/auth/save-user-tag             -> member:auth:save_user_tag             (SaveUserTag)
//
// Menu rows come from web_menu (app\model\web\Menu) via member_tag_permission;
// member-tag links live in member_tag_relation.
package auth

import (
	"errors"
	"go.laravel.com/web"
	"madong/apps/admin/handlers/member/shared"
	svcmember "madong/apps/admin/services/member"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"madong/core/foundation/query"
	"strconv"
	"strings"
)

// PermCode answers GET /member/auth/perm-code with the distinct non-empty
// menu codes granted by the member's enabled tags (getCodesByUserTags).
func PermCode(r *web.Request) *web.Response {
	memberID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("member_id")), 10, 64)
	if memberID == 0 {
		memberID, _ = shared.CurrentUserID(r)
	}

	codes, err := svcmember.CodesByMemberTags(r.Context(), memberID)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", codes)
}

// Permissions answers GET /member/auth/permissions with all enabled web_menu
// rows in the requested Crud format (default table_tree).
func Permissions(r *web.Request) *web.Response {
	rows, err := svcmember.Permissions(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return shared.FormatMenus(menuFormat(r, "table_tree"), rows, len(rows))
}

// PermissionsByTag answers GET /member/auth/{id}/tag-permissions: the menus
// granted by the member's enabled tags plus public (empty-code) menus, in
// the requested format (default tree).
func PermissionsByTag(r *web.Request) *web.Response {
	rows, err := svcmember.PermissionsByTag(r.Context(), crud.PathID(r))
	if err != nil {
		return envelope.Fail(err)
	}

	return shared.FormatMenus(menuFormat(r, "tree"), rows, len(rows))
}

// TagMenuIds answers GET /member/auth/tag-menu-ids?tag_id=: the enabled menus
// attached to the tag plus public (empty-code) menus.
func TagMenuIds(r *web.Request) *web.Response {
	tagID := queryOrBodyID(r, "tag_id")
	if tagID == 0 {
		return envelope.SuccessMsg("ok", []any{})
	}

	ids, err := svcmember.TagMenuIDs(r.Context(), tagID)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", ids)
}

// SaveTagMenuRelation answers POST /member/auth/save-tag-menu with
// {tag_id, menu_id: [...]} (MemberTagPermissionService::save).
func SaveTagMenuRelation(r *web.Request) *web.Response {
	ctx := r.Context()

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	tagID, _ := crud.ToID(body["tag_id"])
	if tagID == 0 {
		return envelope.FailMsg("参数错误缺少tag_id")
	}

	exists, err := shared.TagExists(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !exists {
		return envelope.FailMsg("会员标签不存在")
	}

	menuIDs, err := crud.ParseIDList(body["menu_id"])
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcmember.SaveTagMenuRelation(ctx, tagID, menuIDs); err != nil {
		return envelope.FailMsg(err.Error())
	}

	return envelope.SuccessMsg("success", nil)
}

// UserListByTagID answers GET /member/auth/user-list-by-tag-id: paginated
// members holding tag_id, with their tags preloaded.
func UserListByTagID(r *web.Request) *web.Response {
	tagID := queryOrBodyID(r, "tag_id")
	if tagID == 0 {
		return envelope.FailMsg("Tag ID is required.")
	}

	return memberListByTag(r, tagID, false)
}

// UserListExcludeTagID answers GET /member/auth/user-list-exclude-tag-id:
// paginated members excluding those holding tag_id.
func UserListExcludeTagID(r *web.Request) *web.Response {
	tagID := queryOrBodyID(r, "tag_id")

	return memberListByTag(r, tagID, true)
}

// SaveUserTag answers POST /member/auth/save-user-tag with an array (or a
// single object) of {member_id, tag_id} pairs.
func SaveUserTag(r *web.Request) *web.Response {
	pairs, err := decodePairs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcmember.SaveUserTag(r.Context(), pairs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("success", nil)
}

// RemoveUserTag answers POST /member/auth/remove-user-tag with an array (or a
// single object) of {member_id, tag_id} pairs.
func RemoveUserTag(r *web.Request) *web.Response {
	pairs, err := decodePairs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcmember.RemoveUserTag(r.Context(), pairs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", nil)
}

// --- internals ------------------------------------------------------------

func memberListByTag(r *web.Request, tagID int64, exclude bool) *web.Response {
	params := query.Parse(r, shared.MemberColumns)
	mobile := strings.TrimSpace(r.URL.Query().Get("mobile"))

	pointers, total, err := svcmember.MemberListByTag(r.Context(), tagID, exclude, params.Filters, mobile, params.Page, params.Limit)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"total": total, "items": pointers})
}

func menuFormat(r *web.Request, fallback string) string {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		return fallback
	}

	return format
}

func queryOrBodyID(r *web.Request, key string) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		var body map[string]any
		if err := r.BindInto(&body); err == nil {
			raw = crud.ToString(body[key])
		}
	}

	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}

	return id
}

func decodePairs(r *web.Request) ([]map[string]any, error) {
	var raw any
	if err := r.JSONInto(&raw); err != nil {
		return nil, err
	}

	switch typed := raw.(type) {
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			row, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("数据格式错误")
			}
			out = append(out, row)
		}

		return out, nil
	case map[string]any:
		return []map[string]any{typed}, nil
	default:
		return nil, errors.New("数据格式错误")
	}
}

// Package tag serves /member/tag/*, /member/all-with-permissions,
// /member/available-permissions and /member/{id}/permissions.
//
// Endpoints and required permission codes (PHP TagController; no
// #[AllowAnonymous] on any action):
//
//	GET    /member/tag                        -> member:tag:list              (Index)
//	POST   /member/tag                        -> member:tag:create            (Store)
//	DELETE /member/tag                        -> member:tag:delete            (BatchDelete)
//	GET    /member/tag/{id}                   -> member:tag:read              (Show)
//	PUT    /member/tag/{id}                   -> member:tag:update            (Update)
//	DELETE /member/tag/{id}                   -> member:tag:delete            (Destroy)
//	GET    /member/tag/{id}/menu-ids          -> member:tag:show_permissions  (GetTagMenuIds)
//	GET    /member/tag/{tagId}/members        -> member:tag:member_list       (GetTagMembers)
//	GET    /member/tag/{tagId}/excluded-members -> member:tag:member_list     (GetExcludedMembers)
//	POST   /member/tag/batch-assign           -> member:tag:assign_members    (BatchAssign)
//	GET    /member/all-with-permissions       -> member:tag:all               (GetAllWithPermissions)
//	GET    /member/available-permissions      -> member:tag:all               (GetAvailablePermissions)
//	GET    /member/{id}/permissions           -> member:tag:show_permissions  (GetPermissions)
//	PUT    /member/{id}/permissions           -> member:tag:assign_permissions (AssignPermissions)
//
// Tag permissions reference web_menu (app\model\web\Menu) through
// member_tag_permission, and tag membership through member_tag_relation.
package tag

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/member/shared"
	"madong/apps/admin/services/member"
	svcmember "madong/apps/admin/services/member"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// Index answers GET /member/tag with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcmember.TagOptions)
}

// Show answers GET /member/tag/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcmember.TagOptions)
}

// Store answers POST /member/tag with a snowflake primary key.
func Store(r *web.Request) *web.Response {
	id, res := shared.InsertSnowflake(r, svcmember.TagOptions.Table, svcmember.TagOptions.Columns)
	if res != nil {
		return res
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /member/tag/{id}.
func Update(r *web.Request) *web.Response {
	return crud.Update(r, svcmember.TagWriteOptions)
}

// Destroy answers DELETE /member/tag/{id} (hard delete: no SoftDeletes).
func Destroy(r *web.Request) *web.Response {
	return shared.HardDelete(r, svcmember.TagOptions.Table)
}

// BatchDelete answers DELETE /member/tag.
func BatchDelete(r *web.Request) *web.Response {
	return shared.HardDelete(r, svcmember.TagOptions.Table)
}

// GetTagMembers answers GET /member/tag/{tagId}/members.
func GetTagMembers(r *web.Request) *web.Response {
	return tagMembers(r, false)
}

// GetExcludedMembers answers GET /member/tag/{tagId}/excluded-members.
func GetExcludedMembers(r *web.Request) *web.Response {
	return tagMembers(r, true)
}

func tagMembers(r *web.Request, exclude bool) *web.Response {
	ctx := r.Context()
	tagID := shared.IDFromPath(r, "tagId")
	values := r.URL.Query()

	search := member.MemberSearch{
		Username:     strings.TrimSpace(values.Get("username")),
		Nickname:     strings.TrimSpace(values.Get("nickname")),
		LikeUsername: strings.TrimSpace(values.Get("LIKE_username")),
		LikeNickname: strings.TrimSpace(values.Get("LIKE_nickname")),
	}
	if search.Username == "" {
		search.Username = search.LikeUsername
	}
	if search.Nickname == "" {
		search.Nickname = search.LikeNickname
	}

	page, limit := pageParams(r)
	pointers, total, err := svcmember.TagMemberList(ctx, tagID, exclude, search, page, limit)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"total": total, "list": pointers})
}

// BatchAssign answers POST /member/tag/batch-assign with action=assign|remove.
func BatchAssign(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	tagID, _ := crud.ToID(body["tag_id"])
	memberIDs, err := crud.ParseIDList(body["member_ids"])
	if err != nil {
		return envelope.Fail(err)
	}

	if len(memberIDs) == 0 {
		return envelope.FailMsg("请选择会员")
	}
	if tagID == 0 {
		return envelope.FailMsg("请选择标签")
	}

	action := strings.ToLower(crud.ToString(body["action"]))
	if action == "" {
		action = "assign"
	}
	if action != "assign" && action != "remove" {
		return envelope.SuccessMsg("操作成功", nil)
	}

	if err := svcmember.BatchAssign(r.Context(), tagID, memberIDs, action); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("操作成功", nil)
}

// GetTagMenuIds answers GET /member/tag/{id}/menu-ids.
func GetTagMenuIds(r *web.Request) *web.Response {
	ctx := r.Context()
	tagID := crud.PathID(r)

	exists, err := shared.TagExists(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !exists {
		return envelope.FailMsg("标签不存在")
	}

	ids, err := shared.LoadTagMenuIDs(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", ids)
}

// GetPermissions answers GET /member/{id}/permissions: the tag's authorized
// web_menu rows ordered by sort.
func GetPermissions(r *web.Request) *web.Response {
	ctx := r.Context()
	tagID := crud.PathID(r)

	exists, err := shared.TagExists(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !exists {
		return envelope.FailMsg("标签不存在")
	}

	ids, err := shared.LoadTagMenuIDs(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}

	menus, err := shared.LoadWebMenus(ctx, ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", menus)
}

// AssignPermissions answers PUT /member/{id}/permissions, validating every
// menu_id against web_menu before syncing member_tag_permission.
func AssignPermissions(r *web.Request) *web.Response {
	ctx := r.Context()
	tagID := crud.PathID(r)

	exists, err := shared.TagExists(ctx, tagID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !exists {
		return envelope.FailMsg("标签不存在")
	}

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	menuIDs, err := crud.ParseIDList(body["menu_ids"])
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcmember.AssignPermissions(ctx, tagID, menuIDs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("权限分配成功", nil)
}

// GetAllWithPermissions answers GET /member/all-with-permissions.
func GetAllWithPermissions(r *web.Request) *web.Response {
	out, err := svcmember.GetAllWithPermissions(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", out)
}

// GetAvailablePermissions answers GET /member/available-permissions: enabled
// web_menu rows carrying a non-empty code.
func GetAvailablePermissions(r *web.Request) *web.Response {
	out, err := svcmember.GetAvailablePermissions(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", out)
}

// --- internals ------------------------------------------------------------

func pageParams(r *web.Request) (int, int) {
	page := queryInt(r.URL.Query().Get("page"), 1)
	limit := queryInt(r.URL.Query().Get("limit"), 10)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}

	return page, limit
}

func queryInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return fallback
	}

	return value
}

// Package user serves /member/user/*.
//
// Endpoints and required permission codes (PHP MemberController; no
// #[AllowAnonymous] on any action):
//
//	GET    /member/user                        -> member:user:list            (Index)
//	POST   /member/user                        -> member:user:create          (Store)
//	DELETE /member/user                        -> member:user:delete          (BatchDelete)
//	GET    /member/user/{id}                   -> member:user:read            (Show)
//	PUT    /member/user/{id}                   -> member:user:update          (Update)
//	DELETE /member/user/{id}                   -> member:user:delete          (Destroy)
//	PUT    /member/user/{id}/adjust-points     -> member:user:adjust_points   (AdjustPoints)
//	PUT    /member/user/{id}/assign-tags       -> member:user:assign_tags     (AssignTags)
//	PUT    /member/user/{id}/reset-password    -> member:user:reset_password  (ResetPassword)
package user

import (
	"errors"
	"go.laravel.com/web"
	svcmember "madong/apps/admin/services/member"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /member/user with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcmember.MemberOptions)
}

// Show answers GET /member/user/{id} with the level and tags relations.
func Show(r *web.Request) *web.Response {
	row, err := svcmember.UserShow(r.Context(), crud.PathID(r))
	if err != nil {
		if errors.Is(err, svcmember.ErrRecordNotFound) {
			return envelope.FailMsg("数据未找到")
		}

		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", row)
}

// Store answers POST /member/user with a snowflake primary key and bcrypt
// password (the PHP Crud::insertInput hook).
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcmember.MemberWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if crud.IsBlank(data["username"]) {
		return envelope.FailMsg("用户名不能为空")
	}
	if crud.IsBlank(data["password"]) {
		return envelope.FailMsg("密码不能为空")
	}

	id, err := svcmember.UserStore(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /member/user/{id}.
func Update(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, svcmember.MemberWriteOptions)
	if err != nil {
		return envelope.Fail(err)
	}

	if err := svcmember.UserUpdate(r.Context(), crud.PathID(r), data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy answers DELETE /member/user/{id}.
func Destroy(r *web.Request) *web.Response {
	return crud.Destroy(r, svcmember.MemberWriteOptions)
}

// BatchDelete answers DELETE /member/user.
func BatchDelete(r *web.Request) *web.Response {
	return crud.Destroy(r, svcmember.MemberWriteOptions)
}

// ResetPassword answers PUT /member/user/{id}/reset-password.
func ResetPassword(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	text := crud.ToString(body["password"])
	if text == "" {
		return envelope.FailMsg("密码不能为空")
	}

	if err := svcmember.ResetPassword(r.Context(), crud.PathID(r), text); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("密码重置成功", nil)
}

// AssignTags answers PUT /member/user/{id}/assign-tags: sync replaces the
// member's complete tag set like $member->tags()->sync($tags).
func AssignTags(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	tagIDs, err := crud.ParseIDList(body["tags"])
	if err != nil {
		return envelope.Fail(err)
	}
	if len(tagIDs) == 0 {
		return envelope.FailMsg("标签不能为空")
	}

	if err := svcmember.AssignTags(r.Context(), crud.PathID(r), tagIDs); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("标签分配成功", nil)
}

// AdjustPoints answers PUT /member/user/{id}/adjust-points: a signed delta
// that updates member.points, appends a points log, and recomputes level.
func AdjustPoints(r *web.Request) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	raw, ok := body["points"]
	if !ok || crud.IsBlank(raw) {
		return envelope.FailMsg("积分数量不能为空")
	}

	delta, err := strconv.ParseInt(crud.ToString(raw), 10, 64)
	if err != nil {
		return envelope.FailMsg("积分必须为整数")
	}

	if err := svcmember.Adjust(r.Context(), crud.PathID(r), delta, ""); err != nil {
		return envelope.FailMsg("调整积分失败: " + err.Error())
	}

	return envelope.SuccessMsg("积分调整成功", nil)
}

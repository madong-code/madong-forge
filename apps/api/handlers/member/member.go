// Package member serves the front-end /api/member/* endpoints.
package member

import (
	"go.laravel.com/web"
	"madong/apps/api/handlers"
	svcmember "madong/apps/api/services/member"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
)

func respond(msg string, data any, err error) *web.Response {
	if err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg(msg, data)
}

func id(r *web.Request) string { return jwt.UserID(r.Context()) }

// GetProfile answers GET /api/member/user-info.
func GetProfile(r *web.Request) *web.Response {
	data, err := svcmember.Profile(r.Context(), id(r))
	return respond("ok", data, err)
}

// Update answers PUT /api/member/user/update.
func Update(r *web.Request) *web.Response {
	if err := svcmember.UpdateInfo(r.Context(), id(r), handlers.Input(r)); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("保存成功", nil)
}

// BindPhone answers PUT /api/member/user/bind-phone.
func BindPhone(r *web.Request) *web.Response {
	in := handlers.Input(r)
	if err := svcmember.BindPhone(r.Context(), id(r), handlers.Str(in, "phone"), handlers.Str(in, "verify_code")); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("绑定成功", map[string]any{"code": 200, "msg": "绑定成功"})
}

// ChangePassword answers PUT /api/member/user/change-password.
func ChangePassword(r *web.Request) *web.Response {
	in := handlers.Input(r)
	if err := svcmember.ChangePassword(r.Context(), id(r), handlers.Str(in, "old_password"), handlers.Str(in, "new_password")); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("修改成功", nil)
}

// UpdateEmail answers PUT /api/member/user/update-email.
func UpdateEmail(r *web.Request) *web.Response {
	in := handlers.Input(r)
	if err := svcmember.UpdateEmail(r.Context(), id(r), handlers.Str(in, "email"), handlers.Str(in, "verify_code")); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("修改成功", nil)
}

// AddressList answers GET /api/member/user/address/list.
func AddressList(r *web.Request) *web.Response {
	data, err := svcmember.AddressList(r.Context(), id(r))
	return respond("获取成功", data, err)
}

// CreateAddress answers POST /api/member/user/address/create.
func CreateAddress(r *web.Request) *web.Response {
	data, err := svcmember.CreateAddress(r.Context(), id(r), handlers.Input(r))
	return respond("创建成功", data, err)
}

// UpdateAddress answers PUT /api/member/user/address/update/{id}.
func UpdateAddress(r *web.Request) *web.Response {
	if err := svcmember.UpdateAddress(r.Context(), id(r), r.PathValue("id"), handlers.Input(r)); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("更新成功", []any{})
}

// DeleteAddress answers DELETE /api/member/user/address/delete/{id}.
func DeleteAddress(r *web.Request) *web.Response {
	if err := svcmember.DeleteAddress(r.Context(), id(r), r.PathValue("id")); err != nil {
		return handlers.DecodeError(err)
	}
	return envelope.SuccessMsg("删除成功", []any{})
}

// BalanceRecords answers both /api/member/balance/* endpoints.
func BalanceRecords(r *web.Request) *web.Response {
	data, err := svcmember.BalanceRecords(r.Context(), id(r), handlers.Input(r))
	return respond("获取成功", data, err)
}

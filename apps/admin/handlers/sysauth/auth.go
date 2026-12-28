// Package sysauth serves /system/auth/*: user info, the menu tree in three
// output formats, permission codes, token refresh, and the role-menu and
// admin-role management endpoints.
package sysauth

import (
	"errors"
	"go.laravel.com/web"
	"madong/apps/admin/services"
	svcadmin "madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"strconv"
)

// UserInfo answers GET /system/auth/user-info with the cached payload plus
// is_platform_super; failures answer HTTP 401 like the PHP controller.
func UserInfo(r *web.Request) *web.Response {
	ctx := r.Context()

	uid, ok := currentAdminID(r)
	if !ok {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	payload, err := svcadmin.AdminPayload(ctx, uid)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	payload["is_platform_super"] = isPlatformSuper(jwt.FromContext(ctx))

	return envelope.SuccessMsg("ok", payload)
}

// UserMenus answers GET /system/auth/user-menus?format=: the role menus
// rendered as vben (the default), art, or tree. Unknown formats read back
// as an empty list, matching the PHP listener's default branch.
func UserMenus(r *web.Request) *web.Response {
	ctx := r.Context()

	admin, err := currentUserAdmin(r)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	menus, err := svcadmin.GetMenusByUserRoles(ctx, admin, true)
	if err != nil {
		return envelope.Fail(err)
	}

	// vben is the default output format (MenuFormattingListener).
	return envelope.SuccessMsg("ok", formatMenus(orDefault(r.URL.Query().Get("format"), "vben"), menus))
}

// UserPermissions answers GET /system/auth/user-permissions with the same
// collection; the PHP controller's format default ('default') renders the
// tree shape.
func UserPermissions(r *web.Request) *web.Response {
	ctx := r.Context()

	admin, err := currentUserAdmin(r)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	menus, err := svcadmin.GetMenusByUserRoles(ctx, admin, true)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", formatMenus(orDefault(r.URL.Query().Get("format"), "default"), menus))
}

// PermCode answers GET /system/auth/perm-code with the granted codes.
func PermCode(r *web.Request) *web.Response {
	ctx := r.Context()

	admin, err := currentUserAdmin(r)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	return envelope.SuccessMsg("ok", svcadmin.GetCodesByUserRoles(ctx, admin))
}

// RefreshToken answers GET|POST /system/auth/refresh-token. The token comes
// from the Authorization header first (PHP parity), then from refresh_token
// on the query string or body; failures answer HTTP 401 with the fixed
// message so the front-end falls back to a full re-login.
func RefreshToken(r *web.Request) *web.Response {
	token := r.BearerToken()
	if token == "" {
		token = r.URL.Query().Get("refresh_token")
	}

	if token == "" && r.Method != "GET" && r.Method != "HEAD" {
		var body map[string]any
		if err := r.BindInto(&body); err == nil {
			if value, ok := body["refresh_token"].(string); ok {
				token = value
			}
		}
	}

	pair, err := services.From(r.Context()).JWT.Refresh(r.Context(), token)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, "登录凭证失效")
	}

	return envelope.SuccessMsg("ok", map[string]any{
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"expires_in":    pair.ExpiresIn,
		"expires_at":    pair.ExpiresTime,
	})
}

// formatMenus dispatches on the format parameter exactly like
// MenuFormattingListener: vben → vben tree, art → art tree,
// tree/default → raw tree, anything else → empty list.
func formatMenus(format string, menus []models.Menu) []map[string]any {
	switch format {
	case "vben":
		return svcadmin.FormatMenusVben(menus)
	case "art":
		return svcadmin.FormatMenusArt(menus)
	case "tree", "default":
		return svcadmin.FormatMenusTree(menus)
	default:
		return []map[string]any{}
	}
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// currentUserAdmin loads the sys_admin row behind the verified claims.
func currentUserAdmin(r *web.Request) (*models.Admin, error) {
	uid, ok := currentAdminID(r)
	if !ok {
		return nil, errors.New("用户凭证失效请重新登录")
	}

	return svcadmin.FindAdminByID(r.Context(), uid)
}

// currentAdminID parses the verified user ID out of the claims.
func currentAdminID(r *web.Request) (int64, bool) {
	uid, err := strconv.ParseInt(jwt.UserID(r.Context()), 10, 64)
	if err != nil || uid == 0 {
		return 0, false
	}

	return uid, true
}

// isPlatformSuper mirrors CurrentUser::isPlatformSuper: the token payload's
// admin_types must carry both 'platform' and 'root'.
func isPlatformSuper(claims *jwt.Claims) bool {
	if claims == nil {
		return false
	}

	types, _ := claims.Extra["admin_types"].([]any)
	has := func(code string) bool {
		for _, item := range types {
			switch value := item.(type) {
			case string:
				if value == code {
					return true
				}
			case map[string]any:
				if typed, _ := value["code"].(string); typed == code {
					return true
				}
			}
		}

		return false
	}

	return has("platform") && has("root")
}

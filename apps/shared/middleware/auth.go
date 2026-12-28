// Package middleware defines the route-level middleware the admin API
// attaches: JWT authentication, the RBAC permission check (the Go port of
// casbin), and the operate log.
package middleware

import (
	"go.laravel.com/web"
	"madong/apps/admin/services"
	svcadmin "madong/apps/admin/services/admin"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
	"slices"
	"strconv"
	"strings"
)

// JWTAuth verifies the Bearer token (or the ?token= URL parameter, which
// EventSource streams use) and stores the claims on the request context.
type JWTAuth struct{}

// Handle runs the authentication check.
func (JWTAuth) Handle(r *web.Request, next web.Next) *web.Response {
	token := r.BearerToken()
	if token == "" {
		token = strings.TrimPrefix(r.URL.Query().Get("token"), "Bearer ")
	}

	if token == "" {
		return envelope.FailCode(envelope.CodeUnauthorized, "请先登录")
	}

	claims, err := services.From(r.Context()).JWT.Verify(r.Context(), token)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	return next(r.WithContext(jwt.WithClaims(r.Context(), claims)))
}

// Permission guards routes that require one or more permission codes.
// The Go port replaces casbin: super admins pass; everyone else is checked
// against their role's permission-code set (sys_role_menu →
// sys_menu.code, cached for five minutes in svcadmin.PermissionCodes).
type Permission struct {
	Codes []string
	// Any keeps the check as an OR over codes (the PHP default); when
	// false every code must match.
	Any bool
}

// Handle runs the permission check.
func (p Permission) Handle(r *web.Request, next web.Next) *web.Response {
	ctx := r.Context()

	uid := jwt.UserID(ctx)
	if uid == "" {
		return envelope.FailCode(envelope.CodeUnauthorized, "请先登录")
	}

	if len(p.Codes) == 0 {
		return next(r)
	}

	adminID, err := strconv.ParseInt(uid, 10, 64)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	admin, err := svcadmin.FindAdminByID(ctx, adminID)
	if err != nil {
		return envelope.FailCode(envelope.CodeUnauthorized, err.Error())
	}

	if admin.IsSuper == 1 {
		return next(r)
	}

	granted := svcadmin.PermissionCodes(ctx, adminID)

	match := func(code string) bool { return slices.Contains(granted, code) }
	passed := match(p.Codes[0])
	if p.Any {
		for _, code := range p.Codes[1:] {
			passed = passed || match(code)
		}
	} else {
		for _, code := range p.Codes[1:] {
			passed = passed && match(code)
		}
	}

	if !passed {
		return envelope.FailCode(envelope.CodeForbidden, "无权限访问")
	}

	return next(r)
}

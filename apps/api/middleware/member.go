// Package middleware holds the front-end /api/* request guards.
package middleware

import (
	"strings"

	"go.laravel.com/web"
	adminservices "madong/apps/admin/services"
	"madong/core/foundation/envelope"
	"madong/core/foundation/jwt"
)

// MemberJWT verifies the member access token (client=api) from the
// Authorization header or ?token= query parameter. When Anon is true
// (PHP #[AllowAnonymous(requireToken: false)]) a missing token is allowed,
// while a present token is still verified and attached to the context.
type MemberJWT struct {
	Anon bool
}

// Handle implements web.Middleware.
func (m MemberJWT) Handle(r *web.Request, next web.Next) *web.Response {
	token := r.BearerToken()
	if token == "" {
		token = strings.TrimPrefix(r.URL.Query().Get("token"), "Bearer ")
	}

	if token == "" {
		if m.Anon {
			return next(r)
		}
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	claims, err := adminservices.From(r.Context()).JWT.Verify(r.Context(), token)
	if err != nil || claims.Client != jwt.ClientAPI {
		if m.Anon {
			return next(r)
		}
		return envelope.FailCode(envelope.CodeUnauthorized, "用户凭证失效请重新登录")
	}

	return next(r.WithContext(jwt.WithClaims(r.Context(), claims)))
}

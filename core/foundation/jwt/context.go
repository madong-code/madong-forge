package jwt

import "context"

// claimsKey carries the verified access-token claims down to handlers.
type claimsKey struct{}

// WithClaims stores verified claims on the request context.
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsKey{}, claims)
}

// FromContext returns the verified claims of the current request, or nil
// before JWTAuth runs.
func FromContext(ctx context.Context) *Claims {
	claims, _ := ctx.Value(claimsKey{}).(*Claims)

	return claims
}

// UserID returns the current user's snowflake ID as a string, or "".
func UserID(ctx context.Context) string {
	if claims := FromContext(ctx); claims != nil {
		return claims.ID
	}

	return ""
}

// ClientType returns the token's client, or "".
func ClientType(ctx context.Context) string {
	if claims := FromContext(ctx); claims != nil {
		return claims.Client
	}

	return ""
}

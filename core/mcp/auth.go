package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"madong/config"
)

var (
	ErrUnauthorized  = errors.New("MCP authentication required")
	ErrInvalidAPIKey = errors.New("invalid MCP API key")
	ErrInvalidToken  = errors.New("invalid MCP bearer token")
	ErrForbidden     = errors.New("MCP permission denied")
)

// User is the identity attached to an MCP request context.
type User struct {
	ID          int64
	Name        string
	Permissions []string
}

type userContextKey struct{}

func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userContextKey{}).(User)
	return u, ok
}

// APIKeyVerifier resolves an X-Mcp-Api-Key value to an identity.
type APIKeyVerifier func(key string) (User, bool)

// JWTVerifier resolves an Authorization: Bearer token to an identity.
type JWTVerifier func(ctx context.Context, token string) (User, error)

// Authorizer checks whether the current context's user may access a tool.
type Authorizer func(ctx context.Context, permission string) error

// HasPermission reports whether user satisfies permission. "*" grants all,
// empty permission is available to everyone (including anonymous callers).
func HasPermission(user User, permission string) bool {
	if permission == "" {
		return true
	}
	for _, p := range user.Permissions {
		if p == "*" || p == permission {
			return true
		}
	}
	return false
}

// DefaultAuthorizer enforces visibility == executability using the user stored
// in the context. "login" requires a non-anonymous identity.
func DefaultAuthorizer() Authorizer {
	return func(ctx context.Context, permission string) error {
		user, _ := UserFrom(ctx)
		if permission == "login" {
			if user.Name == "" || user.Name == "anonymous" {
				return fmt.Errorf("%w: login required", ErrForbidden)
			}
			return nil
		}
		if !HasPermission(user, permission) {
			return fmt.Errorf("%w: %s", ErrForbidden, permission)
		}
		return nil
	}
}

// ConfiguredAPIKeyVerifier reads configured API keys and their permissions.
func ConfiguredAPIKeyVerifier(cfg config.MCPConfig) APIKeyVerifier {
	return func(key string) (User, bool) {
		identity, ok := cfg.Auth.APIKeys[key]
		if !ok {
			return User{}, false
		}
		name := identity.Name
		if name == "" {
			name = "api-key"
		}
		return User{Name: name, Permissions: identity.Permissions}, true
	}
}

// Authenticate implements the dual-channel auth order: X-Mcp-Api-Key takes
// precedence over Bearer JWT; unauthenticated requests are allowed only when
// cfg.AllowAnonymous() is true (and can then see anonymous tools only).
func Authenticate(r *http.Request, cfg config.MCPConfig, keys APIKeyVerifier, jwt JWTVerifier) (User, error) {
	if cfg.APIKeyEnabled() && keys != nil {
		if key := strings.TrimSpace(r.Header.Get("X-Mcp-Api-Key")); key != "" {
			user, ok := keys(key)
			if !ok {
				return User{}, ErrInvalidAPIKey
			}
			return user, nil
		}
	}

	if cfg.JWTEnabled() && jwt != nil {
		token := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(token), "bearer ") {
			token = strings.TrimSpace(token[7:])
		} else {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
			if strings.HasPrefix(strings.ToLower(token), "bearer ") {
				token = strings.TrimSpace(token[7:])
			}
		}
		if token != "" {
			user, err := jwt(r.Context(), token)
			if err != nil {
				return User{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
			}
			return user, nil
		}
	}

	if cfg.AllowAnonymous() {
		return User{Name: "anonymous"}, nil
	}
	return User{}, ErrUnauthorized
}

// AuthenticateStdio resolves STDIO credentials from environment variables,
// since STDIO transport has no HTTP headers.
func AuthenticateStdio(ctx context.Context, cfg config.MCPConfig, keys APIKeyVerifier, jwt JWTVerifier) (User, error) {
	if key := strings.TrimSpace(os.Getenv("MADONG_MCP_API_KEY")); key != "" && cfg.APIKeyEnabled() && keys != nil {
		if user, ok := keys(key); ok {
			return user, nil
		}
		return User{}, ErrInvalidAPIKey
	}
	if token := strings.TrimSpace(os.Getenv("MADONG_MCP_JWT")); token != "" && cfg.JWTEnabled() && jwt != nil {
		user, err := jwt(ctx, token)
		if err != nil {
			return User{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
		}
		return user, nil
	}
	if cfg.AllowAnonymous() {
		return User{Name: "anonymous"}, nil
	}
	return User{}, ErrUnauthorized
}

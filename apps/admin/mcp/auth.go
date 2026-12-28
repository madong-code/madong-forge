// Package mcp wires the madong admin application to core/mcp: it registers the
// built-in tools, injects JWT/RBAC identity resolution, and exposes the HTTP
// and STDIO transports.
package mcp

import (
	"context"
	"errors"
	"strconv"

	"go.laravel.com/config"
	"madong/apps/admin/services"
	svcadmin "madong/apps/admin/services/admin"
	"madong/core/foundation/jwt"
	coremcp "madong/core/mcp"
)

// JWTVerifier resolves a Bearer JWT to an MCP user with the admin's permission
// codes (super admins receive "*", matching apps/shared/middleware/auth.go).
func JWTVerifier() coremcp.JWTVerifier {
	return func(ctx context.Context, token string) (coremcp.User, error) {
		svc, err := appServices(ctx)
		if err != nil {
			return coremcp.User{}, err
		}
		claims, err := svc.JWT.Verify(ctx, token)
		if err != nil {
			return coremcp.User{}, err
		}
		id, err := strconv.ParseInt(jwt.UserID(jwt.WithClaims(ctx, claims)), 10, 64)
		if err != nil {
			return coremcp.User{}, errors.New("invalid JWT subject")
		}
		admin, err := svcadmin.FindAdminByID(ctx, id)
		if err != nil {
			return coremcp.User{}, err
		}
		if admin.IsSuper == 1 {
			return coremcp.User{ID: id, Name: admin.UserName, Permissions: []string{"*"}}, nil
		}
		return coremcp.User{ID: id, Name: admin.UserName, Permissions: svcadmin.PermissionCodes(ctx, id)}, nil
	}
}

func appServices(ctx context.Context) (*services.Services, error) {
	if svc := safeServices(ctx); svc != nil {
		return svc, nil
	}
	// STDIO commands may run without the HTTP application scope; build a
	// standalone service instance from the project .env instead.
	built := services.New(config.ReadEnv("."), nil)
	return &built, nil
}

func safeServices(ctx context.Context) (svc *services.Services) {
	defer func() {
		if recover() != nil {
			svc = nil
		}
	}()
	return services.From(ctx)
}

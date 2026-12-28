// Package shared holds current-user helpers for the /adminapi entry application.
// mirroring PHP app/adminapi/CurrentUser.php.
package shared

import (
	"context"
	"go.laravel.com/web"
	"madong/apps/shared/models"
	"madong/core/foundation/jwt"
	"strconv"
)

// CurrentUser returns the authenticated model bound to the request context.
func CurrentUser(ctx context.Context) *models.User {
	return models.CurrentUser(ctx)
}

// CurrentUserID parses the verified admin id from the JWT claims stored on ctx.
func CurrentUserID(ctx context.Context) (int64, bool) {
	uid, err := strconv.ParseInt(jwt.UserID(ctx), 10, 64)
	if err != nil || uid == 0 {
		return 0, false
	}
	return uid, true
}

// RequestUserID is the web.Request convenience wrapper around CurrentUserID.
func RequestUserID(r *web.Request) (int64, bool) {
	return CurrentUserID(r.Context())
}

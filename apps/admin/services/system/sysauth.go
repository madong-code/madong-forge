// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"madong/apps/admin/services"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
)

// ErrRoleRequired mirrors the PHP role-menu save validation copy.
var ErrRoleRequired = admin.ErrRoleRequired

// RoleUserPage is the paginated role-user listing payload.
type RoleUserPage = admin.RoleUserPage

// UserInfoPayload builds the cached /system/auth/user-info payload plus the
// is_platform_super flag.
func UserInfoPayload(ctx context.Context, uid int64, platformSuper bool) (map[string]any, error) {
	payload, err := admin.AdminPayload(ctx, uid)
	if err != nil {
		return nil, err
	}

	payload["is_platform_super"] = platformSuper

	return payload, nil
}

// CurrentAdmin loads the sys_admin row behind the verified claims.
func CurrentAdmin(ctx context.Context, uid int64) (*models.Admin, error) {
	return admin.FindAdminByID(ctx, uid)
}

// AdminMenus resolves the menus granted to the given admin.
func AdminMenus(ctx context.Context, a *models.Admin) ([]models.Menu, error) {
	return admin.GetMenusByUserRoles(ctx, a, true)
}

// FormatMenus dispatches on the format parameter exactly like
// MenuFormattingListener: vben → vben tree, art → art tree,
// tree/default → raw tree, anything else → empty list.
func FormatMenus(format string, menus []models.Menu) []map[string]any {
	switch format {
	case "vben":
		return admin.FormatMenusVben(menus)
	case "art":
		return admin.FormatMenusArt(menus)
	case "tree", "default":
		return admin.FormatMenusTree(menus)
	default:
		return []map[string]any{}
	}
}

// AdminPermCodes returns the permission codes granted to the admin.
func AdminPermCodes(ctx context.Context, a *models.Admin) []string {
	return admin.GetCodesByUserRoles(ctx, a)
}

// RefreshAuthToken refreshes a JWT pair, returning the response data map.
func RefreshAuthToken(ctx context.Context, token string) (map[string]any, error) {
	pair, err := services.From(ctx).JWT.Refresh(ctx, token)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"access_token":  pair.AccessToken,
		"refresh_token": pair.RefreshToken,
		"expires_in":    pair.ExpiresIn,
		"expires_at":    pair.ExpiresTime,
	}, nil
}

// RoleMenuIDs lists the menu ids assigned to roleID.
func RoleMenuIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return admin.RoleMenuIDs(ctx, roleID)
}

// RoleScopeDeptIDs lists the custom scope dept ids assigned to roleID.
func RoleScopeDeptIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return admin.RoleScopeDeptIDs(ctx, roleID)
}

// SaveRoleMenu replaces the role's menu assignments.
func SaveRoleMenu(ctx context.Context, roleID int64, menuIDs []int64) error {
	return admin.SaveRoleMenu(ctx, roleID, menuIDs)
}

// UsersByRole lists admins assigned to roleID.
func UsersByRole(ctx context.Context, roleID int64, filters map[string]string, page, limit int) (*RoleUserPage, error) {
	return admin.UsersByRole(ctx, roleID, filters, page, limit)
}

// UsersExcludingRole lists admins not assigned to roleID.
func UsersExcludingRole(ctx context.Context, roleID int64, filters map[string]string, page, limit int) (*RoleUserPage, error) {
	return admin.UsersExcludingRole(ctx, roleID, filters, page, limit)
}

// SaveUserRoles creates the admin-role assignments.
func SaveUserRoles(ctx context.Context, pairs []models.AdminRole) error {
	return admin.SaveUserRoles(ctx, pairs)
}

// RemoveUserRoles removes the admin-role assignments.
func RemoveUserRoles(ctx context.Context, pairs []models.AdminRole) error {
	return admin.RemoveUserRoles(ctx, pairs)
}

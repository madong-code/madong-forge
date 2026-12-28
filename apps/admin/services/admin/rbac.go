package admin

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/apps/shared/models"
)

// RBAC logic shared by /system/auth/*: menu-permission queries, the
// role-menu pivot sync, and the admin-role assignments. This replaces the
// PHP casbin policies: is_super passes everything, everyone else resolves
// their permission codes through sys_role_menu → sys_menu.code.

var ErrRoleRequired = errors.New("参数错误缺少role_id")

// AdminRoleIDs lists the role IDs linked to an admin.
func AdminRoleIDs(ctx context.Context, adminID int64) ([]int64, error) {
	return db.Table("sys_admin_role").
		WhereEq("admin_id", adminID).
		Pluck[int64](ctx, "role_id")
}

// GetMenusByUserRoles mirrors AuthService::getMenusByUserRoles: super admins
// read every menu row (disabled included); regular users resolve their
// role_menu menu IDs (enabled only). includeButtons widens the type filter
// to include buttons (3) and interfaces (4).
func GetMenusByUserRoles(ctx context.Context, admin *models.Admin, includeButtons bool) ([]models.Menu, error) {
	if admin == nil {
		return []models.Menu{}, nil
	}

	types := []int64{1, 2}
	if includeButtons {
		types = []int64{1, 2, 3, 4}
	}

	if admin.IsSuper == 1 {
		return db.Table("sys_menu").
			WhereIn("type", types).
			OrderBy("sort").
			Get[models.Menu](ctx)
	}

	roleIDs, err := AdminRoleIDs(ctx, admin.ID)
	if err != nil {
		return []models.Menu{}, nil
	}

	if len(roleIDs) == 0 {
		return []models.Menu{}, nil
	}

	menuIDs, err := db.Table("sys_role_menu").
		WhereIn("role_id", roleIDs).
		Pluck[int64](ctx, "menu_id")
	if err != nil {
		return []models.Menu{}, nil
	}

	if len(menuIDs) == 0 {
		return []models.Menu{}, nil
	}

	// whereIn id + enabled=1 + type filter, ordered by sort (the PHP
	// chunked query behaves the same).
	return db.Table("sys_menu").
		WhereIn("id", menuIDs).
		WhereEq("enabled", 1).
		WhereIn("type", types).
		OrderBy("sort").
		Get[models.Menu](ctx)
}

// GetCodesByUserRoles mirrors AuthService::getCodesByUserRoles: super admins
// get ['*'], regular users get the enabled non-empty menu codes behind their
// roles.
func GetCodesByUserRoles(ctx context.Context, admin *models.Admin) []string {
	if admin == nil {
		return []string{}
	}

	if admin.IsSuper == 1 {
		return []string{"*"}
	}

	roleIDs, err := AdminRoleIDs(ctx, admin.ID)
	if err != nil || len(roleIDs) == 0 {
		return []string{}
	}

	menuIDs, err := db.Table("sys_role_menu").
		WhereIn("role_id", roleIDs).
		Pluck[int64](ctx, "menu_id")
	if err != nil || len(menuIDs) == 0 {
		return []string{}
	}

	codes, err := db.Table("sys_menu").
		WhereIn("id", menuIDs).
		WhereEq("enabled", 1).
		WhereNotNull("code").
		WhereNe("code", "").
		Pluck[string](ctx, "code")
	if err != nil {
		return []string{}
	}

	return dedupe(codes)
}

// RoleMenuIDs returns the menu IDs a role points at (role-menu-ids endpoint).
func RoleMenuIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return db.Table("sys_role_menu").
		WhereEq("role_id", roleID).
		Pluck[int64](ctx, "menu_id")
}

// RoleScopeDeptIDs returns the custom data-scope dept IDs of a role.
func RoleScopeDeptIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return db.Table("sys_role_scope_dept").
		WhereEq("role_id", roleID).
		Pluck[int64](ctx, "dept_id")
}

// SaveRoleMenu syncs the role-menu pivot in a transaction and clears the
// user-info cache of every admin holding the role (RoleMenuService::save).
func SaveRoleMenu(ctx context.Context, roleID int64, menuIDs []int64) error {
	if roleID == 0 {
		return ErrRoleRequired
	}

	exists, err := db.Table("sys_role").WhereEq("id", roleID).Exists(ctx)
	if err != nil {
		return err
	}

	if !exists {
		return errors.New("角色不存在")
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("sys_role_menu").WhereEq("role_id", roleID).Delete(ctx); err != nil {
			return err
		}

		if len(menuIDs) == 0 {
			return nil
		}

		rows := make([]db.Values, 0, len(menuIDs))
		for _, menuID := range menuIDs {
			rows = append(rows, db.Values{"role_id": roleID, "menu_id": menuID})
		}

		err := db.Table("sys_role_menu").Insert(ctx, rows...)

		return err
	})
	if err != nil {
		return err
	}

	clearAdminCachesByRole(ctx, roleID)

	return nil
}

// ClearAdminCachesByRole clears the user-info cache of every admin holding
// the role, the Go port of RoleService::clearUserPermissionCacheByRole.
func ClearAdminCachesByRole(ctx context.Context, roleID int64) error {
	clearAdminCachesByRole(ctx, roleID)

	return nil
}

// SaveAdminRolesDiff syncs one admin's roles by set difference, mirroring
// AdminRoleService::save: delete the pivot rows missing from the new list,
// insert the newly added ones, then clear the admin's user-info cache.
// Every failure surfaces wrapped as "角色授权失败：..." like the PHP catch.
func SaveAdminRolesDiff(ctx context.Context, adminID int64, roleIDs []int64) error {
	if adminID <= 0 {
		return errors.New("用户ID不能为空")
	}

	old, err := db.Table("sys_admin_role").
		WhereEq("admin_id", adminID).
		Pluck[int64](ctx, "role_id")
	if err != nil {
		return fmt.Errorf("角色授权失败：%s", err)
	}

	oldSet := make(map[int64]bool, len(old))
	for _, id := range old {
		oldSet[id] = true
	}

	newSet := make(map[int64]bool, len(roleIDs))
	for _, id := range roleIDs {
		newSet[id] = true
	}

	toDelete := make([]int64, 0, len(old))
	for _, id := range old {
		if !newSet[id] {
			toDelete = append(toDelete, id)
		}
	}

	toAdd := make([]int64, 0, len(roleIDs))
	for _, id := range roleIDs {
		if !oldSet[id] {
			toAdd = append(toAdd, id)
		}
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if len(toDelete) > 0 {
			if _, err := db.Table("sys_admin_role").
				WhereEq("admin_id", adminID).
				WhereIn("role_id", toDelete).
				Delete(ctx); err != nil {
				return err
			}
		}

		for _, roleID := range toAdd {
			if err := db.Table("sys_admin_role").Insert(ctx, db.Values{
				"admin_id": adminID,
				"role_id":  roleID,
			}); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("角色授权失败：%s", err)
	}

	ClearAdminCache(ctx, adminID)

	return nil
}

// SaveUserRoles bulk-inserts admin-role pairs (save-user-role endpoint).
func SaveUserRoles(ctx context.Context, pairs []models.AdminRole) error {
	if len(pairs) == 0 {
		return nil
	}

	rows := make([]db.Values, 0, len(pairs))
	for _, pair := range pairs {
		if pair.AdminID == 0 || pair.RoleID == 0 {
			continue
		}

		rows = append(rows, db.Values{"admin_id": pair.AdminID, "role_id": pair.RoleID})
	}

	if len(rows) == 0 {
		return nil
	}

	// saveAll inserts row-by-row; ignore duplicates like the pivot would.
	for _, row := range rows {
		if err := db.Table("sys_admin_role").Insert(ctx, row); err != nil {
			return err
		}
	}

	for _, pair := range pairs {
		if pair.AdminID != 0 {
			ClearAdminCache(ctx, pair.AdminID)
		}
	}

	return nil
}

// RemoveUserRoles deletes admin-role pairs one by one (remove-user-role).
func RemoveUserRoles(ctx context.Context, pairs []models.AdminRole) error {
	for _, pair := range pairs {
		if pair.AdminID == 0 || pair.RoleID == 0 {
			continue
		}

		if _, err := db.Table("sys_admin_role").
			WhereEq("admin_id", pair.AdminID).
			WhereEq("role_id", pair.RoleID).
			Delete(ctx); err != nil {
			return err
		}

		ClearAdminCache(ctx, pair.AdminID)
	}

	return nil
}

// RoleUserPage is the user-list-by-role-id answer.
type RoleUserPage struct {
	Total int64         `json:"total"`
	Items []roleUserRow `json:"items"`
}

// roleUserRow pairs an admin row with its roles relation (the PHP query
// preloads Admin::roles through sys_admin_role).
type roleUserRow struct {
	*models.Admin
	Roles []*models.Role `json:"roles"`
}

// UsersByRole lists enabled non-super admins holding a role, optionally
// filtered by exact-match name fields (filter_format=simple drops operator
// prefixes, so every custom field compares for equality), paginated.
func UsersByRole(ctx context.Context, roleID int64, nameFilters map[string]string, page, limit int) (*RoleUserPage, error) {
	if roleID == 0 {
		return nil, errors.New("Role ID is required.")
	}

	base := func() *db.Query {
		return db.Table("sys_admin").
			Join("sys_admin_role", "sys_admin_role.admin_id", "=", "sys_admin.id").
			WhereEq("sys_admin_role.role_id", roleID).
			WhereEq("sys_admin.enabled", 1).
			WhereEq("sys_admin.is_super", 0)
	}

	total, err := countAdminQuery(ctx, base, nameFilters, true)
	if err != nil {
		return nil, err
	}

	admins, err := listAdminQuery(ctx, base, nameFilters, page, limit, true)
	if err != nil {
		return nil, err
	}

	return &RoleUserPage{Total: total, Items: buildRoleUserRows(ctx, admins)}, nil
}

// UsersExcludingRole lists admins that do not hold the role.
func UsersExcludingRole(ctx context.Context, roleID int64, nameFilters map[string]string, page, limit int) (*RoleUserPage, error) {
	if roleID == 0 {
		return nil, errors.New("Role ID is required.")
	}

	excluded, err := db.Table("sys_admin_role").
		WhereEq("role_id", roleID).
		Pluck[int64](ctx, "admin_id")
	if err != nil {
		excluded = nil
	}

	base := func() *db.Query {
		// $where['enabled'] = 1 and $where['is_super'] = 0 in the PHP DAO.
		query := db.Table("sys_admin").WhereEq("enabled", 1).WhereEq("is_super", 0)
		if len(excluded) > 0 {
			query = query.WhereNotIn("id", excluded)
		}

		return query
	}

	total, err := countAdminQuery(ctx, base, nameFilters, false)
	if err != nil {
		return nil, err
	}

	admins, err := listAdminQuery(ctx, base, nameFilters, page, limit, false)
	if err != nil {
		return nil, err
	}

	return &RoleUserPage{Total: total, Items: buildRoleUserRows(ctx, admins)}, nil
}

// buildRoleUserRows attaches each admin's roles, mirroring the PHP
// with(['roles']) preload on the role user listings.
func buildRoleUserRows(ctx context.Context, admins []models.Admin) []roleUserRow {
	rolesByAdmin := rolesForAdmins(ctx, admins)

	rows := make([]roleUserRow, 0, len(admins))
	for i := range admins {
		rows = append(rows, roleUserRow{Admin: &admins[i], Roles: rolesByAdmin[admins[i].ID]})
	}

	return rows
}

// rolesForAdmins batch-loads the roles behind the admins via the pivot.
func rolesForAdmins(ctx context.Context, admins []models.Admin) map[int64][]*models.Role {
	out := make(map[int64][]*models.Role, len(admins))
	if len(admins) == 0 {
		return out
	}

	ids := make([]int64, 0, len(admins))
	for _, admin := range admins {
		ids = append(ids, admin.ID)
	}

	type link struct {
		AdminID int64 `db:"admin_id"`
		RoleID  int64 `db:"role_id"`
	}

	links, err := db.Table("sys_admin_role").WhereIn("admin_id", ids).Get[link](ctx)
	if err != nil || len(links) == 0 {
		return out
	}

	roleIDs := make([]int64, 0, len(links))
	for _, row := range links {
		roleIDs = append(roleIDs, row.RoleID)
	}

	roles, err := db.Table("sys_role").WhereIn("id", roleIDs).Get[models.Role](ctx)
	if err != nil {
		return out
	}

	roleMap := make(map[int64]*models.Role, len(roles))
	for i := range roles {
		roleMap[roles[i].ID] = &roles[i]
	}

	for _, row := range links {
		if role, ok := roleMap[row.RoleID]; ok {
			out[row.AdminID] = append(out[row.AdminID], role)
		}
	}

	return out
}

// countAdminQuery applies the exact-match name filters and counts the rows.
// The joined variant (role queries) prefixes the admin columns with the table.
func countAdminQuery(ctx context.Context, base func() *db.Query, nameFilters map[string]string, joined bool) (int64, error) {
	query := base()
	for column, value := range nameFilters {
		if value == "" {
			continue
		}

		if joined {
			column = "sys_admin." + column
		}

		query = query.WhereEq(column, value)
	}

	total, err := query.Count(ctx)

	return int64(total), err
}

// listAdminQuery runs the paged select for the role user listings.
func listAdminQuery(ctx context.Context, base func() *db.Query, nameFilters map[string]string, page, limit int, joined bool) ([]models.Admin, error) {
	query := base()
	for column, value := range nameFilters {
		if value == "" {
			continue
		}

		if joined {
			column = "sys_admin." + column
		}

		query = query.WhereEq(column, value)
	}

	if page > 0 && limit > 0 {
		query = query.ForPage(page, limit)
	}

	return query.Get[models.Admin](ctx)
}

func clearAdminCachesByRole(ctx context.Context, roleID int64) {
	adminIDs, err := db.Table("sys_admin_role").
		WhereEq("role_id", roleID).
		Pluck[int64](ctx, "admin_id")
	if err != nil {
		return
	}

	for _, adminID := range adminIDs {
		ClearAdminCache(ctx, adminID)
	}
}

func dedupe(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}

		seen[value] = true
		out = append(out, value)
	}

	return out
}

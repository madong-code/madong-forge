// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"time"
)

// RoleRow carries the created_date/updated_date appends the PHP Role model
// attaches to every serialization.
type RoleRow struct {
	models.Role
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *RoleRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// RoleOptions is the shared CRUD contract for /system/role.
var RoleOptions = crud.Options[RoleRow]{
	Table:      TableRole,
	Columns:    RoleColumns,
	ID:         func(row *RoleRow) int64 { return row.ID },
	Pid:        func(row *RoleRow) int64 { return row.Pid },
	Name:       func(row *RoleRow) string { return strPtr(row.Name) },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*RoleRow) ([]*RoleRow, error) {
		for _, row := range rows {
			row.fillDates()
		}

		return rows, nil
	},
}

// RoleWriteOptions is the write contract for /system/role.
var RoleWriteOptions = crud.WriteOptions{
	Table:   TableRole,
	Columns: RoleColumns,
	Keep:    []string{"permissions"},
}

// RoleUpdateWriteOptions keeps permissions and scopes for the update action.
var RoleUpdateWriteOptions = crud.WriteOptions{
	Table:   TableRole,
	Columns: RoleColumns,
	Keep:    []string{"permissions", "scopes"},
}

// RoleDataScopeWriteOptions keeps scopes for the data-scope action.
var RoleDataScopeWriteOptions = crud.WriteOptions{
	Table:   TableRole,
	Columns: RoleColumns,
	Keep:    []string{"scopes"},
}

// ScopeDeptRow renders one Dept of the scopes relation, appends and pivot
// included.
type ScopeDeptRow struct {
	models.Dept
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
	Pivot       map[string]string `db:"-" json:"pivot"`
}

// RoleDetail is the get($id, ['*'], ['scopes']) response shape.
type RoleDetail struct {
	RoleRow
	Scopes []ScopeDeptRow `db:"-" json:"scopes"`
}

// RoleShow loads one live role with its scopes relation.
func RoleShow(ctx context.Context, id int64) (*RoleDetail, error) {
	row, err := FindLiveRole(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}

	base := RoleRow{Role: row}
	base.fillDates()

	scopes, err := loadRoleScopes(ctx, base.ID)
	if err != nil {
		return nil, err
	}

	return &RoleDetail{RoleRow: base, Scopes: scopes}, nil
}

// RoleStore inserts one role with a snowflake id and syncs its permissions.
func RoleStore(ctx context.Context, data db.Values) (int64, error) {
	if len(data) == 0 {
		return 0, errors.New("插入失败")
	}

	permissions := data["permissions"]
	delete(data, "permissions")

	// sys_role carries snowflake primary keys, so the id is minted here.
	id := snowflake.Next()
	data["id"] = id

	if err := InsertRole(ctx, data); err != nil {
		return 0, err
	}

	if err := syncRolePermissions(ctx, id, permissions); err != nil {
		return 0, err
	}

	return id, nil
}

// RoleUpdate saves one live role and syncs its permissions; a missing role
// silently succeeds, exactly like the PHP RoleService::update early return.
func RoleUpdate(ctx context.Context, id int64, data db.Values) error {
	permissions := data["permissions"]
	delete(data, "permissions")
	// scopes ride along in the PHP inputFilter but only dataScope consumes.
	delete(data, "scopes")
	// the controller pins data['id'] to the route id, so the PK never moves.
	delete(data, "id")

	exists, err := ExistsLiveRole(ctx, id)
	if err != nil {
		return err
	}

	if !exists {
		return nil
	}

	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if err := UpdateRole(ctx, id, data); err != nil {
		return err
	}

	return syncRolePermissions(ctx, id, permissions)
}

// RoleBatchDelete walks the RoleService::destroy loop.
func RoleBatchDelete(ctx context.Context, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		exists, err := ExistsLiveRole(ctx, id)
		if err != nil {
			return nil, err
		}

		if !exists {
			continue
		}

		if err := admin.ClearAdminCachesByRole(ctx, id); err != nil {
			return nil, err
		}

		if err := SoftDeleteRole(ctx, id); err != nil {
			return nil, err
		}

		deleted = append(deleted, strconv.FormatInt(id, 10))
	}

	return deleted, nil
}

// RoleDataScope saves the role row, then syncs sys_role_scope_dept unless
// data_scope moved off the custom value (2), which clears the scope list.
func RoleDataScope(ctx context.Context, id int64, data db.Values) error {
	scopes, err := crud.ParseIDList(data["scopes"])
	if err != nil {
		return err
	}

	delete(data, "scopes")
	delete(data, "id")

	exists, err := ExistsLiveRole(ctx, id)
	if err != nil {
		return err
	}

	if !exists {
		return ErrRecordNotFound
	}

	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if err := UpdateRole(ctx, id, data); err != nil {
		return err
	}

	row, err := FindRoleByID(ctx, id)
	if err != nil {
		return err
	}

	if row.DataScope != 2 {
		scopes = []int64{}
	}

	return ReplaceRoleScopeDepts(ctx, id, scopes)
}

// RoleScopeDept returns the whole dept tree in the slim {name,value,id,pid}
// shape, ordered by created_at.
func RoleScopeDept(ctx context.Context) ([]map[string]any, error) {
	rows, err := FindRoleScopeDeptTreeNodes(ctx)
	if err != nil {
		return nil, err
	}

	tree := make([]crud.TreeRow, 0, len(rows))
	for _, row := range rows {
		pid := int64(0)
		if row.Pid != nil {
			pid = *row.Pid
		}

		tree = append(tree, crud.TreeRow{ID: row.ID, Pid: pid, Name: strPtr(row.Name)})
	}

	return crud.FormatTreeRows(tree), nil
}

// syncRolePermissions applies the PHP menus()->sync semantics: nil
// permissions skip the sync entirely, anything else replaces the pivot and
// clears the holding admins' caches.
func syncRolePermissions(ctx context.Context, roleID int64, permissions any) error {
	if permissions == nil {
		return nil
	}

	menuIDs, err := crud.ParseIDList(permissions)
	if err != nil {
		return err
	}

	old, err := PluckRoleMenuIDs(ctx, roleID)
	if err != nil {
		return err
	}

	oldSet := make(map[int64]bool, len(old))
	for _, id := range old {
		oldSet[id] = true
	}

	newSet := make(map[int64]bool, len(menuIDs))
	for _, id := range menuIDs {
		newSet[id] = true
	}

	toDelete := make([]int64, 0, len(old))
	for _, id := range old {
		if !newSet[id] {
			toDelete = append(toDelete, id)
		}
	}

	toAdd := make([]int64, 0, len(menuIDs))
	for _, id := range menuIDs {
		if !oldSet[id] {
			toAdd = append(toAdd, id)
		}
	}

	for _, id := range toDelete {
		if err := DeleteRoleMenu(ctx, roleID, id); err != nil {
			return err
		}
	}

	for _, id := range toAdd {
		if err := InsertRoleMenu(ctx, roleID, id); err != nil {
			return err
		}
	}

	return admin.ClearAdminCachesByRole(ctx, roleID)
}

// loadRoleScopes assembles the scopes relation (sys_role_scope_dept → sys_dept).
func loadRoleScopes(ctx context.Context, roleID int64) ([]ScopeDeptRow, error) {
	links, err := FindRoleScopeDeptLinks(ctx, roleID)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, 0, len(links))
	for _, row := range links {
		ids = append(ids, row.DeptID)
	}

	depts := map[int64]*models.Dept{}
	if len(ids) > 0 {
		found, err := FindDeptsByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}

		for i := range found {
			depts[found[i].ID] = &found[i]
		}
	}

	out := make([]ScopeDeptRow, 0, len(links))
	for _, row := range links {
		dept, ok := depts[row.DeptID]
		if !ok {
			continue
		}

		out = append(out, ScopeDeptRow{
			Dept:        *dept,
			CreatedDate: admin.PhpDate(dept.CreatedAt),
			UpdatedDate: admin.PhpDate(dept.UpdatedAt),
			Pivot:       map[string]string{"role_id": strconv.FormatInt(roleID, 10), "dept_id": strconv.FormatInt(dept.ID, 10)},
		})
	}

	return out, nil
}

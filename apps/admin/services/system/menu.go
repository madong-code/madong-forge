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

// MenuRow carries the created_date/updated_date appends the PHP Menu model
// attaches to every serialization.
type MenuRow struct {
	models.Menu
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *MenuRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts (id/pid/created_by/updated_by)
// on every serialization, seeded small ids included. The alias type strips
// the MarshalJSON method so StringifyJSON's json.Marshal cannot recurse.
func (row *MenuRow) MarshalJSON() ([]byte, error) {
	type alias MenuRow

	return crud.StringifyJSON(alias(*row), "id", "pid", "created_by", "updated_by")
}

// MenuOptions is the shared CRUD contract for /system/menu.
var MenuOptions = crud.Options[MenuRow]{
	Table:      TableMenu,
	Columns:    MenuColumns,
	ID:         func(row *MenuRow) int64 { return row.ID },
	Pid:        func(row *MenuRow) int64 { return row.Pid },
	Name:       func(row *MenuRow) string { return row.Title },
	SoftDelete: true,
	ForceOrder: "sort",
	Decorate: func(ctx context.Context, rows []*MenuRow) ([]*MenuRow, error) {
		for _, row := range rows {
			row.fillDates()
		}

		return rows, nil
	},
}

// MenuWriteOptions is the write contract for /system/menu.
var MenuWriteOptions = crud.WriteOptions{
	Table:   TableMenu,
	Columns: MenuColumns,
}

// MenuShow loads one live menu with its PHP date appends.
func MenuShow(ctx context.Context, id int64) (*MenuRow, error) {
	row, err := FindLiveMenu(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}

	result := &MenuRow{Menu: row}
	result.fillDates()

	return result, nil
}

// MenuStore inserts one menu with a snowflake id and created_by stamp.
func MenuStore(ctx context.Context, data db.Values, createdBy int64) (int64, error) {
	id := snowflake.Next()
	data["id"] = id
	// the Eloquent lifecycle stamps both timestamps on insert.
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = time.Now().Unix()
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	stampAdminCreatedBy(data, createdBy)

	if err := InsertMenu(ctx, data); err != nil {
		return 0, err
	}

	return id, nil
}

// MenuUpdate saves one live menu, clears the permission caches of admins
// holding roles attached to it, and returns the updated row.
func MenuUpdate(ctx context.Context, id int64, data db.Values, updatedBy int64) (*MenuRow, error) {
	// the controller pins the route id, so the body id never moves the PK.
	delete(data, "id")

	exists, err := ExistsLiveMenu(ctx, id)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, errors.New("菜单ID:" + strconv.FormatInt(id, 10) + "不存在")
	}

	// the Eloquent save hook stamps updated_by alongside updated_at.
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	if updatedBy > 0 {
		data["updated_by"] = updatedBy
	}

	if err := UpdateMenu(ctx, id, data); err != nil {
		return nil, err
	}

	if err := syncMenuPermissionCache(ctx, id); err != nil {
		return nil, err
	}

	row, err := FindLiveMenu(ctx, id)
	if err != nil {
		return nil, err
	}

	result := &MenuRow{Menu: row}
	result.fillDates()

	return result, nil
}

// MenuDestroy walks the MenuService::batchDelete loop: every id soft-deletes
// with its whole subtree, then the role-menu pivots drop. The trailing PHP
// cache-clear reads role ids from the already-deleted pivot rows and stays a
// no-op, so it is intentionally skipped here.
func MenuDestroy(ctx context.Context, ids []int64) ([]string, error) {
	deletedSet := make(map[int64]bool, len(ids))
	deleted := make([]string, 0, len(ids))

	for _, id := range ids {
		if deletedSet[id] {
			continue
		}

		exists, err := ExistsLiveMenu(ctx, id)
		if err != nil {
			return nil, err
		}

		if !exists {
			continue
		}

		subtree, err := admin.MenuChildIDs(ctx, id)
		if err != nil {
			return nil, err
		}

		// deleteWithAllChildren soft-deletes the id itself too.
		for _, menuID := range subtree {
			if deletedSet[menuID] {
				continue
			}

			if err := SoftDeleteMenu(ctx, menuID); err != nil {
				return nil, err
			}

			deletedSet[menuID] = true
			deleted = append(deleted, strconv.FormatInt(menuID, 10))
		}
	}

	if len(deletedSet) > 0 {
		menuIDs := make([]int64, 0, len(deletedSet))
		for id := range deletedSet {
			menuIDs = append(menuIDs, id)
		}

		if err := DeleteRoleMenuByMenuIDs(ctx, menuIDs); err != nil {
			return nil, err
		}
	}

	return deleted, nil
}

// MenuBatchStore inserts every menus entry with a fresh snowflake id and the
// current admin's created_by stamp.
func MenuBatchStore(ctx context.Context, menus []map[string]any, createdBy int64) error {
	now := time.Now().Unix()

	for _, item := range menus {
		data := crud.FilterMap(item, MenuColumns)
		if len(data) == 0 {
			continue
		}

		id := snowflake.Next()
		data["id"] = id
		if createdBy > 0 {
			data["created_by"] = createdBy
		}
		if _, ok := data["created_at"]; !ok {
			data["created_at"] = now
		}
		if _, ok := data["updated_at"]; !ok {
			data["updated_at"] = now
		}

		if err := InsertMenu(ctx, data); err != nil {
			return err
		}
	}

	return nil
}

// MenuAppList returns the fixed admin app plus one entry per plugin row.
func MenuAppList(ctx context.Context) ([]map[string]any, error) {
	rows, err := FindPlugins(ctx)
	if err != nil {
		return nil, errors.New("获取应用列表失败")
	}

	apps := []map[string]any{{"label": "系统应用", "value": "admin"}}
	for _, row := range rows {
		apps = append(apps, map[string]any{
			"label": strPtr(row.Title),
			"value": row.ID,
		})
	}

	return apps, nil
}

// syncMenuPermissionCache clears the user-info cache of every admin holding
// a role attached to this menu (MenuService::syncPermissionCacheAfterUpdate).
func syncMenuPermissionCache(ctx context.Context, menuID int64) error {
	roleIDs, err := PluckRoleIDsByMenu(ctx, menuID)
	if err != nil {
		return err
	}

	if len(roleIDs) == 0 {
		return nil
	}

	userIDs, err := PluckAdminIDsByRoles(ctx, roleIDs)
	if err != nil {
		return err
	}

	seen := make(map[int64]bool, len(userIDs))
	for _, uid := range userIDs {
		if seen[uid] {
			continue
		}

		seen[uid] = true
		admin.ClearAdminCache(ctx, uid)
	}

	return nil
}

// stampAdminCreatedBy writes the current admin id into created_by; the
// column stays null when the token carries no user claims.
func stampAdminCreatedBy(data db.Values, createdBy int64) {
	if raw, ok := data["created_by"]; ok && !crud.IsBlank(raw) {
		return
	}

	if createdBy > 0 {
		data["created_by"] = createdBy
	}
}

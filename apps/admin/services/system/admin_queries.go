// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/query"
	"madong/core/foundation/snowflake"
	"madong/core/recycle"
	"strconv"
	"strings"
	"time"
)

const (
	TableAdmin     = "sys_admin"
	TableAdminRole = "sys_admin_role"
	TableAdminDept = "sys_admin_dept"
	TableAdminPost = "sys_admin_post"
	TableAdminMain = "sys_admin_main"
)

// AdminColumns is the sys_admin fillable whitelist.
var AdminColumns = []string{
	"id", "user_name", "real_name", "nick_name", "password", "is_super",
	"mobile_phone", "email", "avatar", "signed", "dashboard", "dept_id",
	"enabled", "login_ip", "login_time", "backend_setting", "created_by",
	"updated_by", "created_at", "updated_at", "deleted_at", "sex", "remark",
	"birthday", "tel", "is_locked",
}

// AdminOptionRow is the trimmed option shape the selector reads.
type AdminOptionRow struct {
	ID          int64   `db:"id" json:"id"`
	UserName    string  `db:"user_name" json:"user_name"`
	RealName    *string `db:"real_name" json:"real_name"`
	NickName    *string `db:"nick_name" json:"nick_name"`
	MobilePhone *string `db:"mobile_phone" json:"mobile_phone"`
	Label       string  `db:"-" json:"label"`
}

// AdminDeptLink is one sys_admin_dept pivot row.
type AdminDeptLink struct {
	AdminID int64 `db:"admin_id"`
	DeptID  int64 `db:"dept_id"`
}

// AdminPostLink is one sys_admin_post pivot row.
type AdminPostLink struct {
	AdminID int64 `db:"admin_id"`
	PostID  int64 `db:"post_id"`
}

// AdminRoleLink is one sys_admin_role pivot row.
type AdminRoleLink struct {
	AdminID int64 `db:"admin_id"`
	RoleID  int64 `db:"role_id"`
}

// AdminNameRow is an id/name projection for the main dept/post names.
type AdminNameRow struct {
	ID   int64   `db:"id"`
	Name *string `db:"name"`
}

// InsertAdmin inserts one sys_admin row.
func InsertAdmin(ctx context.Context, values db.Values) error {
	return db.Table(TableAdmin).Insert(ctx, values)
}

// FindLiveAdmin returns one non-trashed admin by id, surfacing the raw
// missing-row error the caller expects.
func FindLiveAdmin(ctx context.Context, id int64) (models.Admin, error) {
	return db.Table(TableAdmin).WhereNull("deleted_at").Find[models.Admin](ctx, id)
}

// UpdateAdmin applies values to the admin with id without bumping updated_at.
func UpdateAdmin(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableAdmin).WhereEq("id", id).Update(ctx, values)
	return err
}

// CountSuperAdmins counts built-in super admins among ids.
func CountSuperAdmins(ctx context.Context, ids []int64) (int, error) {
	return db.Table(TableAdmin).WhereIn("id", ids).WhereEq("is_super", 1).Count(ctx)
}

// DeleteAdminRolesByAdminIDs removes the role pivot rows of the given admins.
func DeleteAdminRolesByAdminIDs(ctx context.Context, ids []int64) error {
	_, err := db.Table(TableAdminRole).WhereIn("admin_id", ids).Delete(ctx)
	return err
}

// DeleteAdminDeptsByAdminIDs removes the dept pivot rows of the given admins.
func DeleteAdminDeptsByAdminIDs(ctx context.Context, ids []int64) error {
	_, err := db.Table(TableAdminDept).WhereIn("admin_id", ids).Delete(ctx)
	return err
}

// ExistsLiveAdmin reports whether a non-trashed admin with id exists.
func ExistsLiveAdmin(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableAdmin).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

// SoftDeleteAdmin stamps deleted_at on the admin with id.
func SoftDeleteAdmin(ctx context.Context, id int64) error {
	_, err := recycle.Delete(ctx, TableAdmin, []int64{id}, true, recycle.MetaFromContext(ctx))
	return err
}

// UpdateAdminLocked sets is_locked across ids without bumping updated_at.
func UpdateAdminLocked(ctx context.Context, ids []int64, flag int64) error {
	_, err := db.Table(TableAdmin).WhereIn("id", ids).Update(ctx, db.Values{
		"is_locked": flag,
	})
	return err
}

// UpdateAdminPassword sets the password hash across ids.
func UpdateAdminPassword(ctx context.Context, ids []int64, hash string) error {
	_, err := db.Table(TableAdmin).WhereIn("id", ids).Update(ctx, db.Values{
		"password": hash,
	})
	return err
}

// FindAdminOptionPage returns one page of enabled admins plus the total count.
// deptAdminIDs is nil when the dept filter is absent; a non-nil (even empty)
// slice applies WhereIn("id", deptAdminIDs).
func FindAdminOptionPage(ctx context.Context, keywords string, deptAdminIDs, idList []int64, page, limit int) ([]AdminOptionRow, int, error) {
	q := db.Table(TableAdmin).WhereEq("enabled", 1).WhereNull("deleted_at")

	if strings.TrimSpace(keywords) != "" {
		needle := "%" + keywords + "%"
		q = q.WhereGroup(func(sub *db.Query) *db.Query {
			return sub.WhereLike("user_name", needle, false).
				OrWhereLike("real_name", needle, false).
				OrWhereLike("mobile_phone", needle, false)
		})
	}

	if deptAdminIDs != nil {
		q = q.WhereIn("id", deptAdminIDs)
	}

	if len(idList) > 0 {
		q = q.WhereIn("id", idList)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	items, err := q.OrderByDesc("id").ForPage(page, limit).Get[AdminOptionRow](ctx)
	if err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// PluckAdminIDsByDeptIDs returns the admin ids linked to any of deptIDs.
func PluckAdminIDsByDeptIDs(ctx context.Context, deptIDs []int64) ([]int64, error) {
	return db.Table(TableAdminDept).WhereIn("dept_id", deptIDs).Pluck[int64](ctx, "admin_id")
}

// FindAdminDeptLinks returns the dept pivot rows of the given admins.
func FindAdminDeptLinks(ctx context.Context, ids []int64) ([]AdminDeptLink, error) {
	return db.Table(TableAdminDept).WhereIn("admin_id", ids).Get[AdminDeptLink](ctx)
}

// FindAdminPostLinks returns the post pivot rows of the given admins.
func FindAdminPostLinks(ctx context.Context, ids []int64) ([]AdminPostLink, error) {
	return db.Table(TableAdminPost).WhereIn("admin_id", ids).Get[AdminPostLink](ctx)
}

// FindAdminRoleLinks returns the role pivot rows of the given admins.
func FindAdminRoleLinks(ctx context.Context, ids []int64) ([]AdminRoleLink, error) {
	return db.Table(TableAdminRole).WhereIn("admin_id", ids).Get[AdminRoleLink](ctx)
}

// FindPostsByIDs returns the live posts among ids.
func FindPostsByIDs(ctx context.Context, ids []int64) ([]models.Post, error) {
	return db.Table(TablePost).WhereIn("id", ids).WhereNull("deleted_at").Get[models.Post](ctx)
}

// FindRolesByIDs returns the live roles among ids.
func FindRolesByIDs(ctx context.Context, ids []int64) ([]models.Role, error) {
	return db.Table(TableRole).WhereIn("id", ids).WhereNull("deleted_at").Get[models.Role](ctx)
}

// FindAdminMainRows returns the sys_admin_main rows of the given admins.
func FindAdminMainRows(ctx context.Context, ids []int64) ([]models.AdminMain, error) {
	return db.Table(TableAdminMain).WhereIn("admin_id", ids).Get[models.AdminMain](ctx)
}

// FindAdminDeptNames reads id→name pairs from sys_dept without a soft-delete
// filter, preserving the PHP mainDept?->name ?? ” fallback.
func FindAdminDeptNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	return findAdminNames(ctx, TableDept, ids)
}

// FindAdminPostNames reads id→name pairs from sys_post without a soft-delete
// filter, preserving the PHP mainPost?->name ?? ” fallback.
func FindAdminPostNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	return findAdminNames(ctx, TablePost, ids)
}

func findAdminNames(ctx context.Context, table string, ids []int64) (map[int64]string, error) {
	names := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}

	found, err := db.Table(table).WhereIn("id", ids).Get[AdminNameRow](ctx)
	if err != nil {
		return names, err
	}

	for _, row := range found {
		if row.Name != nil {
			names[row.ID] = *row.Name
		}
	}

	return names, nil
}

// SyncAdminRelations replaces the three pivots and upserts sys_admin_main
// inside one transaction, the tail of AdminService::save/update.
func SyncAdminRelations(ctx context.Context, adminID int64, depts, posts, roles []int64, mainDeptID, mainPostID *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := syncAdminPivot(ctx, TableAdminDept, "admin_id", adminID, "dept_id", depts); err != nil {
			return err
		}

		if err := syncAdminPivot(ctx, TableAdminPost, "admin_id", adminID, "post_id", posts); err != nil {
			return err
		}

		if err := syncAdminPivot(ctx, TableAdminRole, "admin_id", adminID, "role_id", roles); err != nil {
			return err
		}

		return upsertAdminMain(ctx, adminID, mainDeptID, mainPostID)
	})
}

// syncAdminPivot replaces one owner's pivot rows by set difference, exactly
// what the Eloquent belongsToMany sync does.
func syncAdminPivot(ctx context.Context, table, ownerColumn string, ownerID int64, relatedColumn string, relatedIDs []int64) error {
	old, err := db.Table(table).WhereEq(ownerColumn, ownerID).Pluck[int64](ctx, relatedColumn)
	if err != nil {
		return err
	}

	oldSet := make(map[int64]bool, len(old))
	for _, id := range old {
		oldSet[id] = true
	}

	newSet := make(map[int64]bool, len(relatedIDs))
	for _, id := range relatedIDs {
		newSet[id] = true
	}

	toDelete := make([]int64, 0, len(old))
	for _, id := range old {
		if !newSet[id] {
			toDelete = append(toDelete, id)
		}
	}

	if len(toDelete) > 0 {
		if _, err := db.Table(table).
			WhereEq(ownerColumn, ownerID).
			WhereIn(relatedColumn, toDelete).
			Delete(ctx); err != nil {
			return err
		}
	}

	for _, id := range relatedIDs {
		if oldSet[id] {
			continue
		}

		if err := db.Table(table).Insert(ctx, db.Values{
			ownerColumn:   ownerID,
			relatedColumn: id,
		}); err != nil {
			return err
		}
	}

	return nil
}

// upsertAdminMain mirrors AdminMain::updateOrCreate(admin_id, ...).
func upsertAdminMain(ctx context.Context, adminID int64, mainDeptID, mainPostID *int64) error {
	exists, err := db.Table(TableAdminMain).WhereEq("admin_id", adminID).Exists(ctx)
	if err != nil {
		return err
	}

	now := time.Now().Unix()
	if exists {
		_, err := db.Table(TableAdminMain).WhereEq("admin_id", adminID).Update(ctx, db.Values{
			"main_dept_id": mainDeptID,
			"main_post_id": mainPostID,
			"updated_at":   now,
		})

		return err
	}

	return db.Table(TableAdminMain).Insert(ctx, db.Values{
		"id":           snowflake.Next(),
		"admin_id":     adminID,
		"main_dept_id": mainDeptID,
		"main_post_id": mainPostID,
		"created_at":   now,
		"updated_at":   now,
	})
}

// ApplyAdminDeptFilter consumes the dept_id filter and adds the pivot
// subquery (the PHP AdminDao::getList whereHas branch); other filters pass
// through untouched.
func ApplyAdminDeptFilter(q *db.Query, filters []query.Filter) (*db.Query, []query.Filter) {
	rest := make([]query.Filter, 0, len(filters))
	for _, filter := range filters {
		if filter.Field != "dept_id" {
			rest = append(rest, filter)
			continue
		}

		deptID, err := strconv.ParseInt(crud.ToString(filter.Value), 10, 64)
		if err != nil || deptID <= 0 {
			continue
		}

		q = q.WhereIn("id", db.Table(TableAdminDept).WhereEq("dept_id", deptID).Select("admin_id"))
	}

	return q, rest
}

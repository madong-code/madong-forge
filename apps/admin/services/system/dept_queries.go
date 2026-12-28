// Package system holds data-access for the core system tables.
package system

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/shared/models"
)

const (
	TableDept       = "sys_dept"
	TableDeptLeader = "sys_dept_leader"
)

// DeptColumns is the sys_dept fillable whitelist.
var DeptColumns = []string{
	"id", "pid", "level", "code", "name", "main_leader_id", "phone",
	"enabled", "sort", "created_by", "updated_by", "created_at",
	"updated_at", "deleted_at", "remark",
}

// DeptTreeNode is one row of the slim tree selector projection.
type DeptTreeNode struct {
	ID   int64   `db:"id"`
	Pid  *int64  `db:"pid"`
	Name *string `db:"name"`
	Code *string `db:"code"`
}

// FindDept returns one live department by id.
func FindDept(ctx context.Context, id int64) (models.Dept, error) {
	return db.Table(TableDept).WhereNull("deleted_at").Find[models.Dept](ctx, id)
}

// FindDeptsByIDs returns the live departments among ids.
func FindDeptsByIDs(ctx context.Context, ids []int64) ([]models.Dept, error) {
	return db.Table(TableDept).WhereIn("id", ids).WhereNull("deleted_at").Get[models.Dept](ctx)
}

// InsertDept inserts one department row.
func InsertDept(ctx context.Context, values db.Values) error {
	return db.Table(TableDept).Insert(ctx, values)
}

// UpdateDept applies values to the department with id.
func UpdateDept(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableDept).WhereEq("id", id).Update(ctx, values)
	return err
}

// ExistsLiveDept reports whether a non-trashed department exists.
func ExistsLiveDept(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableDept).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

// FindDeptTreeNodes returns the enabled, non-trashed rows in tree order.
func FindDeptTreeNodes(ctx context.Context) ([]DeptTreeNode, error) {
	return db.Table(TableDept).
		WhereEq("enabled", 1).
		WhereNull("deleted_at").
		OrderBy("sort").
		OrderBy("id").
		Select("id", "pid", "name", "code").
		Get[DeptTreeNode](ctx)
}

// SyncDeptLeaders replaces the dept's leader pivot, mirroring Eloquent sync.
func SyncDeptLeaders(ctx context.Context, deptID int64, leaderIDs []int64) error {
	if _, err := db.Table(TableDeptLeader).WhereEq("dept_id", deptID).Delete(ctx); err != nil {
		return err
	}

	for _, adminID := range leaderIDs {
		if err := db.Table(TableDeptLeader).Insert(ctx, db.Values{
			"dept_id":  deptID,
			"admin_id": adminID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// IsNotFoundError reports whether err is the query layer's missing-row error.
func IsNotFoundError(err error) bool {
	var missing *db.NotFoundError
	return errors.As(err, &missing)
}

// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// AdminWriteOptions keeps the five relation keys the PHP inputFilter passes
// through and AdminService::save splits out.
var AdminWriteOptions = crud.WriteOptions{
	Table:   TableAdmin,
	Columns: AdminColumns,
	Keep:    []string{"post_id_list", "role_id_list", "dept_id_list", "main_dept_id", "main_post_id"},
}

// AdminGrantRoleWriteOptions is the inputFilter contract of grant-role.
var AdminGrantRoleWriteOptions = crud.WriteOptions{
	Table:   TableAdmin,
	Columns: AdminColumns,
	Keep:    []string{"id", "role_id_list"},
}

// AdminRow renders one sys_admin row the way the PHP model serializes: the
// table columns, the created_date/updated_date appends, the main dept/post
// resolution from sys_admin_main, and the depts/posts/roles relations with
// their pivots. password/backend_setting stay hidden via the model tags.
type AdminRow struct {
	models.Admin
	CreatedDate  string              `db:"-" json:"created_date"`
	UpdatedDate  string              `db:"-" json:"updated_date"`
	RoleIDList   []string            `db:"-" json:"role_id_list"`
	PostIDList   []string            `db:"-" json:"post_id_list"`
	DeptIDList   []string            `db:"-" json:"dept_id_list"`
	MainDeptID   *string             `db:"-" json:"main_dept_id"`
	MainPostID   *string             `db:"-" json:"main_post_id"`
	MainDeptName string              `db:"-" json:"main_dept_name"`
	MainPostName string              `db:"-" json:"main_post_name"`
	Depts        []AdminDeptRelation `db:"-" json:"depts"`
	Posts        []AdminPostRelation `db:"-" json:"posts"`
	Roles        []AdminRoleRelation `db:"-" json:"roles"`
}

func (row *AdminRow) displayName() string {
	if row.RealName != nil && *row.RealName != "" {
		return *row.RealName
	}

	return row.UserName
}

// AdminDeptRelation renders one Dept of the depts relation.
type AdminDeptRelation struct {
	models.Dept
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
	Pivot       map[string]string `db:"-" json:"pivot"`
}

// AdminPostRelation renders one Post of the posts relation.
type AdminPostRelation struct {
	models.Post
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
	Pivot       map[string]string `db:"-" json:"pivot"`
}

// AdminRoleRelation renders one Role of the roles relation.
type AdminRoleRelation struct {
	models.Role
	CreatedDate string            `db:"-" json:"created_date"`
	UpdatedDate string            `db:"-" json:"updated_date"`
	Pivot       map[string]string `db:"-" json:"pivot"`
}

// AdminOptions is the shared CRUD contract for /system/admin.
var AdminOptions = crud.Options[AdminRow]{
	Table:      TableAdmin,
	Columns:    AdminColumns,
	ID:         func(row *AdminRow) int64 { return row.ID },
	Name:       func(row *AdminRow) string { return row.displayName() },
	SoftDelete: true,
	Decorate:   loadAdminRelations,
	PreQuery:   ApplyAdminDeptFilter,
}

// AdminStore inserts one admin and syncs its pivots.
func AdminStore(ctx context.Context, data db.Values) (int64, error) {
	roles, posts, depts, mainDeptID, mainPostID := splitAdminRelations(data)
	if len(data) == 0 {
		return 0, errors.New("插入失败")
	}

	// sys_admin carries snowflake primary keys, so the id is minted here.
	id := snowflake.Next()
	data["id"] = id

	if err := InsertAdmin(ctx, data); err != nil {
		return 0, err
	}

	if err := SyncAdminRelations(ctx, id, depts, posts, roles, mainDeptID, mainPostID); err != nil {
		return 0, err
	}

	return id, nil
}

// AdminUpdate saves one live admin and syncs its pivots, preserving the
// findOrFail driver error text for a missing row.
func AdminUpdate(ctx context.Context, id int64, data db.Values) error {
	roles, posts, depts, mainDeptID, mainPostID := splitAdminRelations(data)

	if _, err := FindLiveAdmin(ctx, id); err != nil {
		return err
	}

	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if err := UpdateAdmin(ctx, id, data); err != nil {
		return err
	}

	return SyncAdminRelations(ctx, id, depts, posts, roles, mainDeptID, mainPostID)
}

// AdminBatchDelete runs the AdminService::batchDelete pipeline inside a
// transaction.
func AdminBatchDelete(ctx context.Context, ids []int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		superCount, err := CountSuperAdmins(ctx, ids)
		if err != nil {
			return err
		}

		if superCount > 0 {
			return errors.New("系统内置用户不允许删除")
		}

		if len(ids) > 0 {
			// roles and depts detach; posts survive, like the PHP loop.
			if err := DeleteAdminRolesByAdminIDs(ctx, ids); err != nil {
				return err
			}

			if err := DeleteAdminDeptsByAdminIDs(ctx, ids); err != nil {
				return err
			}
		}

		deleted := 0
		for _, id := range ids {
			exists, err := ExistsLiveAdmin(ctx, id)
			if err != nil {
				return err
			}

			if !exists {
				continue
			}

			if err := SoftDeleteAdmin(ctx, id); err != nil {
				return err
			}

			deleted++
		}

		if deleted <= 0 {
			return errors.New("删除失败，未找到有效用户")
		}

		return nil
	})
}

// AdminLockToggle freezes or unfreezes the given admins; built-in super
// admins cannot be frozen.
func AdminLockToggle(ctx context.Context, ids []int64, locked bool) error {
	if locked {
		superCount, err := CountSuperAdmins(ctx, ids)
		if err != nil {
			return err
		}

		if superCount > 0 {
			return errors.New("系统内置用户，不允许冻结")
		}
	}

	flag := int64(0)
	if locked {
		flag = 1
	}

	// The PHP batchUpdate runs through the query builder: no timestamp bump.
	return UpdateAdminLocked(ctx, ids, flag)
}

// AdminChangePassword bcrypts the submitted password (defaulting to 123456)
// across the id list.
func AdminChangePassword(ctx context.Context, ids []int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return UpdateAdminPassword(ctx, ids, string(hash))
}

// AdminGrantRole mirrors AdminRoleService::save.
func AdminGrantRole(ctx context.Context, data db.Values) error {
	id, _ := crud.ToID(data["id"])

	roleIDs, err := crud.ParseIDList(data["role_id_list"])
	if err != nil {
		return err
	}

	return admin.SaveAdminRolesDiff(ctx, id, roleIDs)
}

// AdminSelector returns one page of enabled admin options with their display
// labels, mirroring the user selector's dept/keyword/ids narrowing.
func AdminSelector(ctx context.Context, keywords string, deptID int64, rawIDs string, page, limit int) ([]AdminOptionRow, int, error) {
	var deptAdminIDs *[]int64
	if deptID > 0 {
		childIDs, err := admin.DeptChildIDs(ctx, deptID)
		if err != nil {
			return nil, 0, err
		}

		adminIDs, err := PluckAdminIDsByDeptIDs(ctx, childIDs)
		if err != nil {
			return nil, 0, err
		}

		deptAdminIDs = &adminIDs
	}

	var idList []int64
	if strings.TrimSpace(rawIDs) != "" {
		idList, _ = crud.ParseIDList(rawIDs)
	}

	var deptIDs []int64
	if deptAdminIDs != nil {
		deptIDs = *deptAdminIDs
	}

	items, total, err := FindAdminOptionPage(ctx, keywords, deptIDs, idList, page, limit)
	if err != nil {
		return nil, 0, err
	}

	// label prefers the real name and falls back to the user name.
	for i := range items {
		label := ""
		if items[i].RealName != nil {
			label = *items[i].RealName
		}

		if label == "" {
			label = items[i].UserName
		}

		items[i].Label = label
	}

	return items, total, nil
}

// loadAdminRelations batch-fills every AdminRow relation: the three pivots,
// the related rows, the sys_admin_main pair, and the main dept/post names.
func loadAdminRelations(ctx context.Context, rows []*AdminRow) ([]*AdminRow, error) {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}

	if len(ids) == 0 {
		return rows, nil
	}

	deptLinks, err := FindAdminDeptLinks(ctx, ids)
	if err != nil {
		return nil, err
	}

	deptIDs := make([]int64, 0, len(deptLinks))
	for _, link := range deptLinks {
		deptIDs = append(deptIDs, link.DeptID)
	}

	postLinks, err := FindAdminPostLinks(ctx, ids)
	if err != nil {
		return nil, err
	}

	postIDs := make([]int64, 0, len(postLinks))
	for _, link := range postLinks {
		postIDs = append(postIDs, link.PostID)
	}

	roleLinks, err := FindAdminRoleLinks(ctx, ids)
	if err != nil {
		return nil, err
	}

	roleIDs := make([]int64, 0, len(roleLinks))
	for _, link := range roleLinks {
		roleIDs = append(roleIDs, link.RoleID)
	}

	deptRows := map[int64]*models.Dept{}
	if len(deptIDs) > 0 {
		found, err := FindDeptsByIDs(ctx, deptIDs)
		if err != nil {
			return nil, err
		}

		for i := range found {
			deptRows[found[i].ID] = &found[i]
		}
	}

	postRows := map[int64]*models.Post{}
	if len(postIDs) > 0 {
		found, err := FindPostsByIDs(ctx, postIDs)
		if err != nil {
			return nil, err
		}

		for i := range found {
			postRows[found[i].ID] = &found[i]
		}
	}

	roleRows := map[int64]*models.Role{}
	if len(roleIDs) > 0 {
		found, err := FindRolesByIDs(ctx, roleIDs)
		if err != nil {
			return nil, err
		}

		for i := range found {
			roleRows[found[i].ID] = &found[i]
		}
	}

	mains, err := FindAdminMainRows(ctx, ids)
	if err != nil {
		return nil, err
	}

	mainByAdmin := make(map[int64]*models.AdminMain, len(mains))
	mainDeptIDs := make([]int64, 0, len(mains))
	mainPostIDs := make([]int64, 0, len(mains))
	for i := range mains {
		mainByAdmin[mains[i].AdminID] = &mains[i]
		if mains[i].MainDeptID != nil {
			mainDeptIDs = append(mainDeptIDs, *mains[i].MainDeptID)
		}
		if mains[i].MainPostID != nil {
			mainPostIDs = append(mainPostIDs, *mains[i].MainPostID)
		}
	}

	mainDeptNames, _ := FindAdminDeptNames(ctx, mainDeptIDs)
	mainPostNames, _ := FindAdminPostNames(ctx, mainPostIDs)

	for _, row := range rows {
		row.CreatedDate = admin.PhpDate(row.CreatedAt)
		row.UpdatedDate = admin.PhpDate(row.UpdatedAt)

		for _, link := range deptLinks {
			if link.AdminID != row.ID {
				continue
			}

			dept, ok := deptRows[link.DeptID]
			if !ok {
				continue
			}

			row.Depts = append(row.Depts, AdminDeptRelation{
				Dept:        *dept,
				CreatedDate: admin.PhpDate(dept.CreatedAt),
				UpdatedDate: admin.PhpDate(dept.UpdatedAt),
				Pivot:       map[string]string{"admin_id": idStr(row.ID), "dept_id": idStr(dept.ID)},
			})
			row.DeptIDList = append(row.DeptIDList, idStr(dept.ID))
		}

		for _, link := range postLinks {
			if link.AdminID != row.ID {
				continue
			}

			post, ok := postRows[link.PostID]
			if !ok {
				continue
			}

			row.Posts = append(row.Posts, AdminPostRelation{
				Post:        *post,
				CreatedDate: admin.PhpDate(post.CreatedAt),
				UpdatedDate: admin.PhpDate(post.UpdatedAt),
				Pivot:       map[string]string{"admin_id": idStr(row.ID), "post_id": idStr(post.ID)},
			})
			row.PostIDList = append(row.PostIDList, idStr(post.ID))
		}

		for _, link := range roleLinks {
			if link.AdminID != row.ID {
				continue
			}

			role, ok := roleRows[link.RoleID]
			if !ok {
				continue
			}

			row.Roles = append(row.Roles, AdminRoleRelation{
				Role:        *role,
				CreatedDate: admin.PhpDate(role.CreatedAt),
				UpdatedDate: admin.PhpDate(role.UpdatedAt),
				Pivot:       map[string]string{"admin_id": idStr(row.ID), "role_id": idStr(role.ID)},
			})
			row.RoleIDList = append(row.RoleIDList, idStr(role.ID))
		}

		if main, ok := mainByAdmin[row.ID]; ok {
			if main.MainDeptID != nil {
				text := idStr(*main.MainDeptID)
				row.MainDeptID = &text
				row.MainDeptName = mainDeptNames[*main.MainDeptID]
			}

			if main.MainPostID != nil {
				text := idStr(*main.MainPostID)
				row.MainPostID = &text
				row.MainPostName = mainPostNames[*main.MainPostID]
			}
		}
	}

	return rows, nil
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

// splitAdminRelations pulls the five relation keys out of the write payload:
// the three ID lists (array or comma string) plus the optional main pair.
func splitAdminRelations(data db.Values) (roles, posts, depts []int64, mainDeptID, mainPostID *int64) {
	roles, _ = crud.ParseIDList(data["role_id_list"])
	posts, _ = crud.ParseIDList(data["post_id_list"])
	depts, _ = crud.ParseIDList(data["dept_id_list"])
	mainDeptID = optionalID(data["main_dept_id"])
	mainPostID = optionalID(data["main_post_id"])

	delete(data, "role_id_list")
	delete(data, "post_id_list")
	delete(data, "dept_id_list")
	delete(data, "main_dept_id")
	delete(data, "main_post_id")

	return roles, posts, depts, mainDeptID, mainPostID
}

func optionalID(raw any) *int64 {
	id, ok := crud.ToID(raw)
	if !ok {
		return nil
	}

	return &id
}

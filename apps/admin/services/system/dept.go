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

// ErrRecordNotFound marks a missing row that the controller renders as
// 数据未找到, keeping db.NotFoundError inside the data-access layer.
var ErrRecordNotFound = errors.New("数据未找到")

// DeptRow carries the created_date/updated_date appends the PHP Dept model
// attaches to every serialization.
type DeptRow struct {
	models.Dept
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *DeptRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts on every serialization.
func (row *DeptRow) MarshalJSON() ([]byte, error) {
	type alias DeptRow
	return crud.StringifyJSON(alias(*row), "id", "pid", "main_leader_id", "created_by", "updated_by")
}

// DeptOptions is the shared CRUD contract for /system/dept.
var DeptOptions = crud.Options[DeptRow]{
	Table:   TableDept,
	Columns: DeptColumns,
	ID:      func(row *DeptRow) int64 { return row.ID },
	Pid: func(row *DeptRow) int64 {
		if row.Pid == nil {
			return 0
		}
		return *row.Pid
	},
	Name:       func(row *DeptRow) string { return strPtr(row.Name) },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*DeptRow) ([]*DeptRow, error) {
		for _, row := range rows {
			row.fillDates()
		}
		return rows, nil
	},
}

// DeptWriteOptions is the write contract for /system/dept.
var DeptWriteOptions = crud.WriteOptions{
	Table:      TableDept,
	Columns:    DeptColumns,
	SoftDelete: true,
}

// DeptWriteOptionsKeep also keeps leader_id_list for the leader pivot sync.
var DeptWriteOptionsKeep = crud.WriteOptions{
	Table:   TableDept,
	Columns: DeptColumns,
	Keep:    []string{"leader_id_list"},
}

// DeptInsert mints a snowflake id, inserts the row and syncs non-empty leaders.
func DeptInsert(ctx context.Context, data db.Values, createdBy int64) (int64, error) {
	leaders := data["leader_id_list"]
	delete(data, "leader_id_list")

	id := snowflake.Next()
	data["id"] = id
	if createdBy > 0 && crud.IsBlank(data["created_by"]) {
		data["created_by"] = createdBy
	}

	if err := InsertDept(ctx, data); err != nil {
		return 0, err
	}

	leaderIDs, err := crud.ParseIDList(leaders)
	if err != nil {
		return 0, err
	}
	if len(leaderIDs) > 0 {
		if err := SyncDeptLeaders(ctx, id, leaderIDs); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// DeptUpdate saves the row and unconditionally resyncs the leader pivot; an
// empty leader list clears it (the PHP DeptService::update behavior).
func DeptUpdate(ctx context.Context, id int64, data db.Values) error {
	leaders := data["leader_id_list"]
	delete(data, "leader_id_list")
	delete(data, "id")

	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if err := UpdateDept(ctx, id, data); err != nil {
		return err
	}

	exists, err := ExistsLiveDept(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrRecordNotFound
	}

	leaderIDs, err := crud.ParseIDList(leaders)
	if err != nil {
		return err
	}
	return SyncDeptLeaders(ctx, id, leaderIDs)
}

// DeptTree returns the enabled department tree in the slim selector shape.
func DeptTree(ctx context.Context) ([]map[string]any, error) {
	rows, err := FindDeptTreeNodes(ctx)
	if err != nil {
		return nil, err
	}
	return buildDeptTree(rows, "0"), nil
}

// buildDeptTree nests rows under parentID, stringifying ids and dropping
// orphaned nodes (a null pid counts as "0").
func buildDeptTree(rows []DeptTreeNode, parentID string) []map[string]any {
	tree := make([]map[string]any, 0)
	for _, row := range rows {
		pid := "0"
		if row.Pid != nil {
			pid = strconv.FormatInt(*row.Pid, 10)
		}
		if pid != parentID {
			continue
		}

		item := map[string]any{
			"id":   strconv.FormatInt(row.ID, 10),
			"pid":  pid,
			"name": stringOrNil(row.Name),
			"code": strPtr(row.Code),
		}
		if children := buildDeptTree(rows, strconv.FormatInt(row.ID, 10)); len(children) > 0 {
			item["children"] = children
		}
		tree = append(tree, item)
	}
	return tree
}

func stringOrNil(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

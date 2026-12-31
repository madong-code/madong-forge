package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
)

// PostDept renders one Dept of the belongsTo relation (the PHP Post::dept).
type PostDept struct {
	models.Dept
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *PostDept) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts on every serialization.
func (row *PostDept) MarshalJSON() ([]byte, error) {
	type alias PostDept
	return crud.StringifyJSON(alias(*row), "id", "pid", "main_leader_id", "created_by", "updated_by")
}

// PostRow carries the created_date/updated_date appends plus the belongsTo
// dept relation the PHP Post model attaches to every serialization.
type PostRow struct {
	models.Post
	CreatedDate string    `db:"-" json:"created_date"`
	UpdatedDate string    `db:"-" json:"updated_date"`
	Dept        *PostDept `db:"-" json:"dept"`
}

func (row *PostRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts on every serialization.
func (row *PostRow) MarshalJSON() ([]byte, error) {
	type alias PostRow
	return crud.StringifyJSON(alias(*row), "id", "dept_id", "created_by", "updated_by")
}

// PostOptions is the shared CRUD contract for /system/post.
var PostOptions = crud.Options[PostRow]{
	Table:      TablePost,
	Columns:    PostColumns,
	ID:         func(row *PostRow) int64 { return row.ID },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*PostRow) ([]*PostRow, error) {
		ids := make([]int64, 0, len(rows))
		seen := make(map[int64]bool, len(rows))
		for _, row := range rows {
			row.fillDates()
			if row.DeptID != nil && !seen[*row.DeptID] {
				seen[*row.DeptID] = true
				ids = append(ids, *row.DeptID)
			}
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

		for _, row := range rows {
			if row.DeptID == nil {
				continue
			}
			dept, ok := depts[*row.DeptID]
			if !ok {
				continue
			}
			row.Dept = &PostDept{Dept: *dept}
			row.Dept.fillDates()
		}
		return rows, nil
	},
}

// PostWriteOptions is the write contract for /system/post.
var PostWriteOptions = crud.WriteOptions{
	Table:      TablePost,
	Columns:    PostColumns,
	SoftDelete: true,
}

// PostShow loads one live post and its belongsTo dept, ignoring a missing
// dept lookup like the PHP get($id, ['*'], ['dept']).
func PostShow(ctx context.Context, id int64) (*PostRow, error) {
	post, err := FindPost(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}

	row := &PostRow{Post: post}
	row.fillDates()
	if row.DeptID != nil {
		dept, err := FindDept(ctx, *row.DeptID)
		if err == nil {
			row.Dept = &PostDept{Dept: dept}
			row.Dept.fillDates()
		}
	}
	return row, nil
}

// PostInsert mints the snowflake id and stamps created_by before inserting.
func PostInsert(ctx context.Context, data db.Values, createdBy int64) (int64, error) {
	id := snowflake.Next()
	data["id"] = id
	if createdBy > 0 && crud.IsBlank(data["created_by"]) {
		data["created_by"] = createdBy
	}
	if err := InsertPost(ctx, data); err != nil {
		return 0, err
	}
	return id, nil
}

package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
)

// DictItemColumns is the sys_dict_item fillable whitelist.
var DictItemColumns = []string{
	"id", "dict_id", "label", "value", "code", "sort", "enabled", "color",
	"other_class", "created_by", "updated_by", "created_at", "updated_at",
	"remark", "deleted_at",
}

// DictItemRow carries the created_date/updated_date appends.
type DictItemRow struct {
	models.DictItem
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *DictItemRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON applies the PHP string casts on id/dict_id/created_by/updated_by.
func (row *DictItemRow) MarshalJSON() ([]byte, error) {
	type alias DictItemRow
	return crud.StringifyJSON(alias(*row), "id", "dict_id", "created_by", "updated_by")
}

// DictItemOptions is the shared CRUD contract for /system/dict-item.
var DictItemOptions = crud.Options[DictItemRow]{
	Table:      TableDictItem,
	Columns:    DictItemColumns,
	ID:         func(row *DictItemRow) int64 { return row.ID },
	Name:       func(row *DictItemRow) string { return strPtr(row.Label) },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*DictItemRow) ([]*DictItemRow, error) {
		for _, row := range rows {
			row.fillDates()
		}
		return rows, nil
	},
}

// DictItemInsert inserts one dictionary item with the PHP creating hook.
func DictItemInsert(ctx context.Context, data db.Values, createdBy int64) (int64, error) {
	return InsertSnowflake(ctx, TableDictItem, data, createdBy)
}

// Package system holds business logic for core system domains. It never
// touches web.Request/web.Response; controllers translate its results into
// the /adminapi response envelope.
package system

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/enum"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/enums"
	"madong/core/foundation/snowflake"
	"math"
	"strconv"
	"strings"
	"time"
)

// DictRow is the sys_dict serialization row with the PHP appended dates.
type DictRow struct {
	models.Dict
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *DictRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON applies the PHP string casts (id/created_by/updated_by).
func (row *DictRow) MarshalJSON() ([]byte, error) {
	type alias DictRow
	return crud.StringifyJSON(alias(*row), "id", "created_by", "updated_by")
}

// DictOptions is the shared CRUD contract for /system/dict.
var DictOptions = crud.Options[DictRow]{
	Table:      TableDict,
	Columns:    DictColumns,
	ID:         func(row *DictRow) int64 { return row.ID },
	Name:       func(row *DictRow) string { return strPtr(row.Name) },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*DictRow) ([]*DictRow, error) {
		for _, row := range rows {
			row.fillDates()
		}
		return rows, nil
	},
}

// DictInsert mints the snowflake id and timestamps before inserting.
func DictInsert(ctx context.Context, data db.Values) (int64, error) {
	id := snowflake.Next()
	data["id"] = id
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = time.Now().Unix()
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	if err := InsertDict(ctx, data); err != nil {
		return 0, err
	}
	return id, nil
}

// DictDestroy soft-deletes each existing dictionary and its items.
func DictDestroy(ctx context.Context, ids []int64) ([]string, error) {
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		exists, err := ExistsLiveDict(ctx, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if err := DeleteDictCascade(ctx, id); err != nil {
			return nil, err
		}
		deleted = append(deleted, strconv.FormatInt(id, 10))
	}
	return deleted, nil
}

// EnumOptions resolves a frontend dict_type against the typed enum registry,
// including legacy snake_case aliases and plugin-registered enums.
func EnumOptions(dictType string) []enum.Option {
	return enum.Lookup(dictType)
}

// RegistryCode maps frontend dictionary group codes to seeded registry codes.
func RegistryCode(dictType string) string {
	if dictType == "system.DictGroupCode" {
		return "sys_dict_group_code"
	}
	return dictType
}

// FindItemsByCode mirrors DictDao::findItemsByCode including the data_type
// value cast and fixed output keys.
func FindItemsByCode(ctx context.Context, code string) []map[string]any {
	if code == "" {
		return nil
	}
	dict, err := FindDictByCode(ctx, code)
	if err != nil {
		return nil
	}
	items, err := FindLiveDictItems(ctx, dict.ID)
	if err != nil {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"dict_id":      strconv.FormatInt(int64Ptr(item.DictID), 10),
			"code":         item.Code,
			"label":        item.Label,
			"value":        castItemValue(item, dict.DataType),
			"sort":         item.Sort,
			"is_default":   nil,
			"other_class":  item.OtherClass,
			"color":        item.Color,
			"created_date": admin.PhpDate(item.CreatedAt),
			"remark":       item.Remark,
		})
	}
	return out
}

// EnumListPage paginates the PHP EnumService definition catalog.
func EnumListPage(page, limit int, search, category string) map[string]any {
	if limit < 1 {
		limit = 1
	}
	matched := make([]enums.Definition, 0)
	for _, def := range enum.All() {
		if category != "" && def.Category != category {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(def.Name), search) {
			continue
		}
		matched = append(matched, def)
	}
	total := len(matched)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	items := make([]enums.Definition, 0, end-offset)
	for _, def := range matched[offset:end] {
		if len(def.Options) == 0 {
			def.Options = []enums.Option{}
		}
		def.Count = len(def.Options)
		items = append(items, def)
	}
	return map[string]any{
		"items":      items,
		"total":      total,
		"page":       page,
		"limit":      limit,
		"total_page": int64(math.Ceil(float64(total) / float64(limit))),
	}
}

func castItemValue(item models.DictItem, dataType int64) any {
	raw := strPtr(item.Value)
	if dataType == 2 {
		number, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			return int64(0)
		}
		return number
	}
	return raw
}

func strPtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func int64Ptr(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

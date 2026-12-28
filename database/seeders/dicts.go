package seeders

import (
	"context"
	"encoding/json"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
)

// seedDict 对应 dict/dict.json 的一个字典组。
type seedDict struct {
	GroupCode   *string        `json:"group_code"`
	Name        *string        `json:"name"`
	Code        *string        `json:"code"`
	Sort        *int64         `json:"sort"`
	DataType    *int64         `json:"data_type"`
	Description *string        `json:"description"`
	Enabled     *int64         `json:"enabled"`
	Items       []seedDictItem `json:"items"`
}

// seedDictItem 对应字典组下的一项。
type seedDictItem struct {
	Label   *string         `json:"label"`
	Value   json.RawMessage `json:"value"`
	Code    *string         `json:"code"`
	Sort    *int64          `json:"sort"`
	Enabled *int64          `json:"enabled"`
	Remark  *string         `json:"remark"`
}

// seedDicts 对齐原版 DictSeeder:resource/data/dict/dict.php → sys_dict + sys_dict_item,
// created_by/updated_by 固定 1,时间列留空(NULL)。
func seedDicts(ctx context.Context) error {
	if _, err := db.Table("sys_dict_item").Delete(ctx); err != nil {
		return err
	}
	if _, err := db.Table("sys_dict").Delete(ctx); err != nil {
		return err
	}

	var dicts []seedDict
	if err := decodeSeed("dict/dict.json", &dicts); err != nil {
		return err
	}

	dictRows := make([]db.Values, 0, len(dicts))
	itemRows := make([]db.Values, 0, 64)
	for _, dict := range dicts {
		dictID := snowflake.Next()
		dictRows = append(dictRows, db.Values{
			"id":          dictID,
			"group_code":  str(dict.GroupCode, ""),
			"name":        str(dict.Name, ""),
			"code":        str(dict.Code, ""),
			"sort":        num(dict.Sort, 0),
			"data_type":   num(dict.DataType, 0),
			"description": str(dict.Description, ""),
			"enabled":     num(dict.Enabled, 1),
			"created_by":  int64(1),
			"updated_by":  int64(1),
		})
		for _, item := range dict.Items {
			itemRows = append(itemRows, db.Values{
				"id":         snowflake.Next(),
				"dict_id":    dictID,
				"label":      str(item.Label, ""),
				"value":      scalarString(item.Value),
				"code":       str(item.Code, ""),
				"sort":       num(item.Sort, 0),
				"enabled":    num(item.Enabled, 1),
				"created_by": int64(1),
				"updated_by": int64(1),
				"remark":     str(item.Remark, ""),
			})
		}
	}

	if err := db.Table("sys_dict").Insert(ctx, dictRows...); err != nil {
		return err
	}
	if len(itemRows) == 0 {
		return nil
	}

	return db.Table("sys_dict_item").Insert(ctx, itemRows...)
}

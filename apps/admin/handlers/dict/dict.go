// Package dict serves /system/dict/*: the dictionary CRUD surface, the
// option lookup by type, and the enum registry list. Business logic lives in
// services/system and data access in services/system.
package dict

import (
	"go.laravel.com/web"
	svcsystem "madong/apps/admin/services/system"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// Index answers GET /system/dict with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcsystem.DictOptions)
}

// Show answers GET /system/dict/{id} (the PHP parent::show, which hides
// trashed rows).
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcsystem.DictOptions)
}

// Store answers POST /system/dict: snowflake primary key, created_by stamp
// and both timestamps like the PHP BaseModel creating hook.
func Store(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table:   svcsystem.DictOptions.Table,
		Columns: svcsystem.DictOptions.Columns,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}
	if _, ok := data["created_by"]; !ok {
		if uid, ok := shared.RequestUserID(r); ok {
			data["created_by"] = uid
		}
	}
	id, err := svcsystem.DictInsert(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /system/dict/{id}.
func Update(r *web.Request) *web.Response {
	return crud.Update(r, crud.WriteOptions{
		Table:   svcsystem.DictOptions.Table,
		Columns: svcsystem.DictOptions.Columns,
	})
}

// Destroy answers DELETE /system/dict and cascades soft deletes to items.
func Destroy(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}
	deleted, err := svcsystem.DictDestroy(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", deleted)
}

// GetByDictType answers GET /system/dict/options/by-type: generated enum
// registry first, then the sys_dict_item fallback.
func GetByDictType(r *web.Request) *web.Response {
	dictType := r.URL.Query().Get("dict_type")
	if options := svcsystem.EnumOptions(dictType); len(options) > 0 {
		return envelope.SuccessMsg("ok", options)
	}
	items := svcsystem.FindItemsByCode(r.Context(), svcsystem.RegistryCode(dictType))
	if len(items) == 0 {
		return envelope.SuccessMsg("ok", []any{})
	}
	return envelope.SuccessMsg("ok", items)
}

// EnumList answers GET /system/dict/enum/list with the PHP EnumService catalog.
func EnumList(r *web.Request) *web.Response {
	page := int(inputInt(r, "page", 1))
	limit := int(inputInt(r, "limit", 10))
	search := strings.ToLower(r.URL.Query().Get("search"))
	return envelope.SuccessMsg("ok", svcsystem.EnumListPage(
		page, limit, search, r.URL.Query().Get("category"),
	))
}

func inputInt(r *web.Request, key string, fallback int64) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return value
}

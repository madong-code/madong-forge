package message

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

var ManageOptions = crud.Options[content.DefinitionRow]{
	Table:   content.TableMessageDefinition,
	Columns: content.DefinitionColumns,
	ID:      func(row *content.DefinitionRow) int64 { return row.ID },
	Name:    func(row *content.DefinitionRow) string { return row.Name },
	// The front-end list/search/form speaks is_enabled while the table and
	// DefinitionColumns use enabled.
	Aliases:  map[string]string{"is_enabled": "enabled"},
	Decorate: decorateManageRows,
}

// decorateManageRows adds the front-end is_enabled mirror and resolves the
// category name for each row.
func decorateManageRows(ctx context.Context, rows []*content.DefinitionRow) ([]*content.DefinitionRow, error) {
	names := map[int64]string{}
	for _, row := range rows {
		row.IsEnabled = row.Enabled
		if row.CategoryID == 0 {
			continue
		}
		if name, cached := names[row.CategoryID]; cached {
			row.CategoryName = name
			continue
		}
		name := ""
		if category, err := content.FindCategory(ctx, row.CategoryID); err == nil {
			name = category.Name
		}
		names[row.CategoryID] = name
		row.CategoryName = name
	}
	return rows, nil
}

// ManageAliases is the write-side counterpart of ManageOptions.Aliases: a
// body is_enabled becomes enabled before inputFilter drops unknown keys.
func ManageAliases(data map[string]any) {
	if value, ok := data["is_enabled"]; ok {
		if _, hasEnabled := data["enabled"]; !hasEnabled {
			data["enabled"] = value
		}
		delete(data, "is_enabled")
	}
}

var errSystemDefinition = errors.New("系统内置消息不可删除")

var errManageCategoryNotFound = errors.New("所属分类不存在")

// ResolveCategoryID accepts the shared front-end's free-text category_id:
// a snowflake ID (number or numeric string), a category key, or a category
// name, and returns the numeric category ID.
func ResolveCategoryID(ctx context.Context, raw any) (int64, error) {
	if id, ok := content.ToInt64(raw); ok {
		return id, nil
	}
	text := strings.TrimSpace(crud.ToString(raw))
	if text == "" {
		return 0, errManageCategoryNotFound
	}
	if category, err := content.FindCategoryByKey(ctx, text); err != nil {
		return 0, err
	} else if category != nil {
		return category.ID, nil
	}
	if category, err := content.FindCategoryByName(ctx, text); err != nil {
		return 0, err
	} else if category != nil {
		return category.ID, nil
	}
	return 0, errManageCategoryNotFound
}

// ManageUpdate updates a user definition while resolving category_id and
// keeping created_at untouched.
func ManageUpdate(ctx context.Context, id int64, data map[string]any) error {
	ManageAliases(data)
	if raw, ok := data["category_id"]; ok {
		if crud.IsBlank(raw) {
			delete(data, "category_id")
		} else {
			categoryID, err := ResolveCategoryID(ctx, raw)
			if err != nil {
				return err
			}
			data["category_id"] = categoryID
		}
	}
	delete(data, "id")
	delete(data, "created_at")
	data["updated_at"] = time.Now().Unix()
	_, err := content.UpdateDefinition(ctx, id, db.Values(data))
	return err
}

// ManageStore inserts a user-created message definition with defaults.
func ManageStore(ctx context.Context, data map[string]any) (int64, error) {
	ManageAliases(data)
	categoryID, err := ResolveCategoryID(ctx, data["category_id"])
	if err != nil {
		return 0, err
	}
	data["category_id"] = categoryID
	id := snowflake.Next()
	data["id"] = id
	data["is_system"] = 0
	data["source"] = "user"
	if _, ok := data["default_on"]; !ok {
		data["default_on"] = 1
	}
	if _, ok := data["enabled"]; !ok {
		data["enabled"] = 1
	}
	now := time.Now().Unix()
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = now
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = now
	}
	if err := content.InsertDefinition(ctx, db.Values(data)); err != nil {
		return 0, err
	}
	return id, nil
}

// ManageDelete protects system definitions, clears pivot links, and deletes rows.
func ManageDelete(ctx context.Context, ids []int64) ([]string, error) {
	for _, id := range ids {
		exists, err := content.ExistsDefinition(ctx, id)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		row, err := content.FindDefinition(ctx, id)
		if err != nil {
			return nil, err
		}
		if row.IsSystem == 1 {
			return nil, errSystemDefinition
		}
	}

	if _, err := content.DeleteDefinitionTemplatesByDefinitions(ctx, ids); err != nil {
		return nil, err
	}

	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := content.DeleteDefinition(ctx, id); err != nil {
			return nil, err
		}
		deleted = append(deleted, strconv.FormatInt(id, 10))
	}
	return deleted, nil
}

// ManageTemplateList returns the definition's linked template IDs as strings.
func ManageTemplateList(ctx context.Context, id int64) ([]string, error) {
	rows, err := content.ListDefinitionTemplates(ctx, id)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, strconv.FormatInt(row.TemplateID, 10))
	}
	return ids, nil
}

// ManageTemplateSync replaces the definition's template links wholesale.
func ManageTemplateSync(ctx context.Context, id int64, templateIDs []int64) error {
	if _, err := content.DeleteDefinitionTemplatesByDefinition(ctx, id); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, tid := range templateIDs {
		values := db.Values{
			"definition_id": id, "template_id": tid,
			"created_at": now, "updated_at": now,
		}
		if err := content.InsertDefinitionTemplate(ctx, values); err != nil {
			return err
		}
	}
	return nil
}

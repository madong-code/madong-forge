package message

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"strconv"
	"time"
)

var ManageOptions = crud.Options[content.DefinitionRow]{
	Table:   content.TableMessageDefinition,
	Columns: content.DefinitionColumns,
	ID:      func(row *content.DefinitionRow) int64 { return row.ID },
	Name:    func(row *content.DefinitionRow) string { return row.Name },
}

var errSystemDefinition = errors.New("系统内置消息不可删除")

// ManageStore inserts a user-created message definition with defaults.
func ManageStore(ctx context.Context, data map[string]any) (int64, error) {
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

// Package message holds the business logic for /content/message/*.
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

var CategoryOptions = crud.Options[content.CategoryRow]{
	Table:   content.TableMessageCategory,
	Columns: content.CategoryColumns,
	ID:      func(row *content.CategoryRow) int64 { return row.ID },
	Name:    func(row *content.CategoryRow) string { return row.Name },
}

var (
	errCategoryNotFound    = errors.New("数据未找到")
	errSystemCategory      = errors.New("系统内置分类不可删除")
	errCategoryHasChildren = errors.New("该分类下有子分类，请先删除子分类")
	errCategoryHasDefs     = errors.New("该分类下有关联的消息定义，无法删除")
)

// CategoryStore computes level/path from the parent and inserts a user category.
func CategoryStore(ctx context.Context, data map[string]any, key, name string, pid int64) (int64, error) {
	level := int64(0)
	path := "0"
	if pid > 0 {
		parent, err := content.FindCategory(ctx, pid)
		if err == nil {
			level = parent.Level + 1
			if parent.Path != "" {
				path = parent.Path + "-" + strconv.FormatInt(pid, 10)
			} else {
				path = "0-" + strconv.FormatInt(pid, 10)
			}
		}
	}

	id := snowflake.Next()
	now := time.Now().Unix()
	values := db.Values{
		"id": id, "pid": pid, "key": key, "name": name,
		"level": level, "path": path, "is_system": 0, "source": "user",
		"created_at": now, "updated_at": now,
	}
	for _, col := range []string{"icon", "description", "sort", "is_show", "enabled"} {
		if value, ok := data[col]; ok {
			values[col] = value
		}
	}
	if err := content.InsertCategory(ctx, values); err != nil {
		return 0, err
	}
	return id, nil
}

// CategoryUpdate preserves the key of system categories and bumps updated_at.
func CategoryUpdate(ctx context.Context, id int64, data map[string]any) error {
	row, err := content.FindCategory(ctx, id)
	if err != nil {
		return errCategoryNotFound
	}
	if row.IsSystem == 1 {
		delete(data, "key")
	}
	data["updated_at"] = time.Now().Unix()
	delete(data, "id")
	delete(data, "created_at")
	_, err = content.UpdateCategory(ctx, id, db.Values(data))
	return err
}

// CategoryDelete guards system categories and categories with children/definitions.
func CategoryDelete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		row, err := content.FindCategory(ctx, id)
		if err != nil {
			return errCategoryNotFound
		}
		if row.IsSystem == 1 {
			return errSystemCategory
		}

		children, err := content.CountCategoryChildren(ctx, id)
		if err != nil {
			return err
		}
		if children > 0 {
			return errCategoryHasChildren
		}

		defs, err := content.CountDefinitionsByCategory(ctx, id)
		if err != nil {
			return err
		}
		if defs > 0 {
			return errCategoryHasDefs
		}

		if _, err := content.DeleteCategory(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// CategoryAll returns root categories with their enabled definitions attached.
func CategoryAll(ctx context.Context) ([]map[string]any, error) {
	rows, err := content.ListRootEnabledCategories(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		item := categoryMap(&rows[i])
		item["definitions"] = DefinitionsByCategory(ctx, rows[i].ID)
		out = append(out, item)
	}
	return out, nil
}

// DefinitionsByCategory adapts the compatibility definitions/modules endpoint.
func DefinitionsByCategory(ctx context.Context, categoryID int64) []map[string]any {
	rows, err := content.ListEnabledDefinitions(ctx, categoryID)
	if err != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, definitionMap(&rows[i]))
	}
	return out
}

func categoryMap(row *content.CategoryRow) map[string]any {
	return map[string]any{
		"id": row.ID, "pid": row.Pid, "key": row.Key, "name": row.Name,
		"icon": row.Icon, "description": row.Description, "sort": row.Sort,
		"level": row.Level, "path": row.Path, "is_show": row.IsShow,
		"is_system": row.IsSystem, "source": row.Source, "enabled": row.Enabled,
		"created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
	}
}

func definitionMap(row *content.DefinitionRow) map[string]any {
	return map[string]any{
		"id": row.ID, "category_id": row.CategoryID, "key": row.Key,
		"name": row.Name, "description": row.Description,
		"default_on": row.DefaultOn, "nav_type": row.NavType,
		"nav_value": row.NavValue, "sort": row.Sort,
		"is_system": row.IsSystem, "source": row.Source,
		"enabled": row.Enabled, "created_at": row.CreatedAt,
		"updated_at": row.UpdatedAt,
	}
}

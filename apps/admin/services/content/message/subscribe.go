package message

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"strings"
)

// SubscribeMine returns definitions grouped with their category, preferred
// template content, and the user's opt-out flag.
func SubscribeMine(ctx context.Context, uid int64, page, limit int, keyword string) (map[string]any, error) {
	optOutRows, err := content.ListUserSubscribeOptOuts(ctx, uid)
	if err != nil {
		return nil, err
	}
	optOut := make(map[int64]bool, len(optOutRows))
	for _, row := range optOutRows {
		optOut[row.DefinitionID] = true
	}

	rows, total, err := content.PageSubscribeDefinitions(ctx, keyword, page, limit)
	if err != nil {
		return nil, err
	}

	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		contentTemplate := preferredTemplateContent(ctx, row.ID)
		items = append(items, map[string]any{
			"definition_id":    row.ID,
			"module_id":        row.ID,
			"module_key":       row.Key,
			"module_name":      row.Name,
			"description":      svccontent.ValStr(row.Description),
			"content_template": contentTemplate,
			"category_id":      row.CategoryID,
			"category_key":     row.CategoryKey,
			"category_name":    row.CategoryName,
			"is_subscribed":    !optOut[row.ID],
		})
	}
	return map[string]any{"items": items, "total": total}, nil
}

func preferredTemplateContent(ctx context.Context, definitionID int64) string {
	rows, err := content.ListPreferredTemplates(ctx, definitionID)
	if err != nil || len(rows) == 0 {
		return ""
	}
	for _, row := range rows {
		if row.Type == "system" {
			return svccontent.ValStr(row.ContentTemplate)
		}
	}
	return svccontent.ValStr(rows[0].ContentTemplate)
}

// SubscribeBatchSet applies opt-out settings: true removes the opt-out row,
// false creates one.
func SubscribeBatchSet(ctx context.Context, uid int64, settings []any) error {
	if len(settings) == 0 {
		return nil
	}
	now := svccontent.Now()
	for _, raw := range settings {
		setting, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		defID, ok := contentID(setting, "definition_id", "module_id")
		if !ok {
			continue
		}
		subscribed := true
		if value, exists := setting["is_subscribed"]; exists {
			subscribed = contentBool(value)
		}
		if subscribed {
			if _, err := content.DeleteSubscribe(ctx, uid, defID); err != nil {
				return err
			}
		} else {
			exists, err := content.ExistsSubscribe(ctx, uid, defID)
			if err != nil {
				return err
			}
			if !exists {
				values := db.Values{
					"user_id": uid, "definition_id": defID,
					"created_at": now, "updated_at": now,
				}
				if err := content.InsertSubscribe(ctx, values); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func contentID(values map[string]any, keys ...string) (int64, bool) {
	for _, key := range keys {
		if raw, ok := values[key]; ok {
			if id, valid := svccontent.ToInt64(raw); valid {
				return id, true
			}
		}
	}
	return 0, false
}

func contentBool(raw any) bool {
	switch typed := raw.(type) {
	case bool:
		return typed
	case string:
		return typed == "1" || strings.EqualFold(typed, "true")
	default:
		if id, ok := svccontent.ToInt64(raw); ok {
			return id != 0
		}
	}
	return false
}

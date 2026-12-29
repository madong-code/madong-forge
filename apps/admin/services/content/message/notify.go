package message

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"sort"
)

var errNotifyNotFound = errors.New("数据未找到")

func notifyMap(row *content.NotifyRow) map[string]any {
	return map[string]any{
		"id": row.ID, "definition_id": row.DefinitionID, "category_id": row.CategoryID,
		"title": row.Title, "content": row.Content, "sender_id": row.SenderID,
		"receiver_id": row.ReceiverID, "status": row.Status, "priority": row.Priority,
		"channel": row.Channel, "related_id": row.RelatedID, "related_type": row.RelatedType,
		"action_url": row.ActionURL, "action_params": row.ActionParams,
		"extra_data": row.ExtraData, "message_uuid": row.MessageUUID,
		"read_at": row.ReadAt, "created_at": svccontent.ISOTime(row.CreatedAt),
		"updated_at":   svccontent.ISOTime(row.UpdatedAt),
		"expired_at":   row.ExpiredAt,
		"created_date": svccontent.DateText(svccontent.DerefInt(row.CreatedAt)),
		"updated_date": svccontent.DateText(svccontent.DerefInt(row.UpdatedAt)),
	}
}

func attachNotifyRelations(ctx context.Context, items []map[string]any) {
	catCache := map[int64]string{}
	defCache := map[int64]map[string]any{}
	senderCache := map[int64]map[string]any{}

	for _, item := range items {
		item["category_name"] = ""
		item["definition_name"] = nil
		item["module_name"] = nil
		item["sender"] = nil

		if catID, ok := item["category_id"].(*int64); ok && catID != nil {
			if name, cached := catCache[*catID]; cached {
				item["category_name"] = name
			} else {
				name := ""
				if cat, err := content.FindCategory(ctx, *catID); err == nil {
					name = cat.Name
				}
				catCache[*catID] = name
				item["category_name"] = name
			}
		}

		if defID, ok := item["definition_id"].(*int64); ok && defID != nil {
			nav, cached := defCache[*defID]
			if !cached {
				nav = nil
				if def, err := content.FindDefinition(ctx, *defID); err == nil {
					nav = map[string]any{
						"nav_type": def.NavType, "nav_value": def.NavValue, "name": def.Name,
					}
				}
				defCache[*defID] = nav
			}
			if nav != nil {
				url, _ := item["action_url"].(*string)
				if (url == nil || *url == "") && nav["nav_value"] != nil {
					item["action_url"] = nav["nav_value"]
				}
				item["definition_name"] = nav["name"]
				item["module_name"] = nav["name"]
			}
		}

		if senderID, ok := item["sender_id"].(*int64); ok && senderID != nil {
			sender, cached := senderCache[*senderID]
			if !cached {
				sender = nil
				if admin, err := content.FindSender(ctx, *senderID); err == nil {
					sender = map[string]any{
						"id": admin.ID, "real_name": admin.RealName,
						"user_name": admin.UserName, "dept_id": admin.DeptID,
					}
				}
				senderCache[*senderID] = sender
			}
			item["sender"] = sender
		}
	}
}

// NotifyIndex lists the current user's messages with relations attached.
func NotifyIndex(ctx context.Context, f content.NotifyFilter) (map[string]any, error) {
	rows, total, err := content.PageNotify(ctx, f)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for i := range rows {
		items = append(items, notifyMap(&rows[i]))
	}
	attachNotifyRelations(ctx, items)
	return map[string]any{"list": items, "total": total}, nil
}

// NotifyShow returns one message owned by the receiver.
func NotifyShow(ctx context.Context, id, uid int64) (map[string]any, error) {
	row, err := content.FindNotifyForReceiver(ctx, id, uid)
	if err != nil {
		return nil, errNotifyNotFound
	}
	item := notifyMap(row)
	attachNotifyRelations(ctx, []map[string]any{item})
	return item, nil
}

// NotifyMarkRead marks one owned message read.
func NotifyMarkRead(ctx context.Context, id, uid int64) error {
	exists, err := content.ExistsNotifyForReceiver(ctx, id, uid)
	if err != nil {
		return err
	}
	if !exists {
		return errNotifyNotFound
	}
	_, err = content.UpdateNotify(ctx, id, uid, db.Values{
		"status": "read", "read_at": svccontent.Now(), "updated_at": svccontent.Now(),
	})
	return err
}

// NotifyBatchRead marks the receiver's listed unread messages read.
func NotifyBatchRead(ctx context.Context, uid int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := content.UpdateUnreadNotifyByIDs(ctx, uid, ids, db.Values{
		"status": "read", "read_at": svccontent.Now(), "updated_at": svccontent.Now(),
	})
	return err
}

// NotifyReadAll marks all of the receiver's unread messages read.
func NotifyReadAll(ctx context.Context, uid int64) error {
	_, err := content.UpdateUnreadNotifyForReceiver(ctx, uid, db.Values{
		"status": "read", "read_at": svccontent.Now(), "updated_at": svccontent.Now(),
	})
	return err
}

// NotifyDestroy deletes one message owned by the receiver.
func NotifyDestroy(ctx context.Context, id, uid int64) error {
	_, err := content.DeleteNotify(ctx, id, uid)
	return err
}

// NotifyBatchDelete deletes the receiver's listed messages.
func NotifyBatchDelete(ctx context.Context, uid int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := content.DeleteNotifyByIDs(ctx, uid, ids)
	return err
}

// NotifyUnreadCount returns the total unread count plus a per-category breakdown.
func NotifyUnreadCount(ctx context.Context, uid int64) (map[string]any, error) {
	total, err := content.CountUnreadNotify(ctx, uid)
	if err != nil {
		return nil, err
	}
	rows, err := content.ListUnreadNotifyCategoryCounts(ctx, uid)
	if err != nil {
		return nil, err
	}
	categories := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		key, name := "", ""
		if cat, err := content.FindCategory(ctx, row.CategoryID); err == nil {
			key, name = cat.Key, cat.Name
		}
		categories = append(categories, map[string]any{
			"category_id": row.CategoryID, "key": key, "name": name, "count": row.Cnt,
		})
	}
	sort.Slice(categories, func(i, j int) bool {
		return categories[i]["category_id"].(int64) < categories[j]["category_id"].(int64)
	})
	return map[string]any{"total": total, "categories": categories}, nil
}

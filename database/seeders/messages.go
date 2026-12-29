package seeders

import (
	"context"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"time"
)

// seedMessageCategory 对应 message/category.json 的一个顶级分类及其定义/模板。
// 文件由原版 resource/data/message/category.php 转换而来。
type seedMessageCategory struct {
	Key         string                  `json:"key"`
	Name        string                  `json:"name"`
	Icon        *string                 `json:"icon"`
	Description *string                 `json:"description"`
	Sort        *int64                  `json:"sort"`
	Definitions []seedMessageDefinition `json:"definitions"`
}

type seedMessageDefinition struct {
	Key         string                `json:"key"`
	Name        string                `json:"name"`
	Description *string               `json:"description"`
	DefaultOn   *bool                 `json:"default_on"`
	NavType     *string               `json:"nav_type"`
	NavValue    *string               `json:"nav_value"`
	Sort        *int64                `json:"sort"`
	Templates   []seedMessageTemplate `json:"templates"`
}

type seedMessageTemplate struct {
	Type            string  `json:"type"`
	Key             *string `json:"key"`
	TemplateID      *string `json:"template_id"`
	Title           *string `json:"title"`
	ContentTemplate *string `json:"content_template"`
	PayloadTemplate *string `json:"payload_template"`
	ButtonTemplate  *string `json:"button_template"`
	URL             *string `json:"url"`
	UniURL          *string `json:"uni_url"`
	WebhookURL      *string `json:"webhook_url"`
	Image           *string `json:"image"`
	Enabled         *int64  `json:"enabled"`
	PushRule        *int64  `json:"push_rule"`
	Minute          *int64  `json:"minute"`
}

// seedMessageCategoryRow 是分类幂等查找的投影。
type seedMessageCategoryRow struct {
	ID     int64  `db:"id"`
	Source string `db:"source"`
}

// seedMessageDefinitionRow 是定义幂等查找的投影。
type seedMessageDefinitionRow struct {
	ID int64 `db:"id"`
}

// seedMessageTemplateRow 是模板幂等查找的投影。
type seedMessageTemplateRow struct {
	ID         int64 `db:"id"`
	IsModified int64 `db:"is_modified"`
}

// seedMessages 对齐原版 MessageDataSync(MODE_SYNC)：导入框架消息分类/定义/
// 模板（source=system，is_system=1）。幂等键：分类 key（source=system）、定义
// (category_id, key)、模板 (source, type, key)；后台已修改（is_modified=1）的
// 种子模板保留原样，后台自建（source=user）数据不受影响，也不删除孤儿数据。
func seedMessages(ctx context.Context) error {
	var categories []seedMessageCategory
	if err := decodeSeed("message/category.json", &categories); err != nil {
		return err
	}

	now := time.Now().Unix()

	for _, cat := range categories {
		if cat.Key == "" {
			continue
		}

		catID, err := upsertSeedMessageCategory(ctx, cat, now)
		if err != nil {
			return err
		}
		if catID == 0 {
			continue
		}

		for _, def := range cat.Definitions {
			if def.Key == "" {
				continue
			}
			defID, err := upsertSeedMessageDefinition(ctx, catID, def, now)
			if err != nil {
				return err
			}

			for _, tpl := range def.Templates {
				tplKey := str(tpl.Key, "")
				if tplKey == "" {
					tplKey = str(tpl.TemplateID, "")
				}
				if tplKey == "" {
					continue
				}
				tplID, err := upsertSeedMessageTemplate(ctx, tpl, tplKey, now)
				if err != nil {
					return err
				}
				if err := linkSeedDefinitionTemplate(ctx, defID, tplID, now); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// upsertSeedMessageCategory 返回分类 id；该 key 已被非 system 来源占用时返回 0
// （不覆盖后台自建数据）。
func upsertSeedMessageCategory(ctx context.Context, cat seedMessageCategory, now int64) (int64, error) {
	fields := db.Values{
		"name":        cat.Name,
		"icon":        cat.Icon,
		"description": cat.Description,
		"sort":        num(cat.Sort, 0),
	}

	var existing seedMessageCategoryRow
	err := db.Table("sys_message_category").WhereEq("key", cat.Key).FirstInto(ctx, &existing)
	if err == nil {
		if existing.Source != "system" {
			return 0, nil
		}
		fields["updated_at"] = now
		if _, err := db.Table("sys_message_category").
			WhereEq("id", existing.ID).Update(ctx, fields); err != nil {
			return 0, err
		}
		return existing.ID, nil
	}
	if !db.IsNotFound(err) {
		return 0, err
	}

	id := snowflake.Next()
	fields["id"] = id
	fields["pid"] = int64(0)
	fields["key"] = cat.Key
	fields["level"] = int64(0)
	fields["path"] = "0"
	fields["is_show"] = int64(1)
	fields["is_system"] = int64(1)
	fields["source"] = "system"
	fields["enabled"] = int64(1)
	fields["created_at"] = now
	fields["updated_at"] = now
	if err := db.Table("sys_message_category").Insert(ctx, fields); err != nil {
		return 0, err
	}
	return id, nil
}

func upsertSeedMessageDefinition(ctx context.Context, catID int64, def seedMessageDefinition, now int64) (int64, error) {
	defaultOn := int64(1)
	if def.DefaultOn != nil && !*def.DefaultOn {
		defaultOn = 0
	}
	fields := db.Values{
		"name":        def.Name,
		"description": def.Description,
		"default_on":  defaultOn,
		"nav_type":    def.NavType,
		"nav_value":   def.NavValue,
		"sort":        num(def.Sort, 0),
	}

	var existing seedMessageDefinitionRow
	err := db.Table("sys_message_definition").
		WhereEq("category_id", catID).WhereEq("key", def.Key).
		FirstInto(ctx, &existing)
	if err == nil {
		fields["updated_at"] = now
		if _, err := db.Table("sys_message_definition").
			WhereEq("id", existing.ID).Update(ctx, fields); err != nil {
			return 0, err
		}
		return existing.ID, nil
	}
	if !db.IsNotFound(err) {
		return 0, err
	}

	id := snowflake.Next()
	fields["id"] = id
	fields["category_id"] = catID
	fields["key"] = def.Key
	fields["is_system"] = int64(1)
	fields["source"] = "system"
	fields["enabled"] = int64(1)
	fields["created_at"] = now
	fields["updated_at"] = now
	if err := db.Table("sys_message_definition").Insert(ctx, fields); err != nil {
		return 0, err
	}
	return id, nil
}

// upsertSeedMessageTemplate 返回模板 id；后台已修改过的种子模板保持原样。
func upsertSeedMessageTemplate(ctx context.Context, tpl seedMessageTemplate, key string, now int64) (int64, error) {
	tplType := tpl.Type
	if tplType == "" {
		tplType = "system"
	}

	fields := db.Values{}
	if tpl.TemplateID != nil {
		fields["template_id"] = *tpl.TemplateID
	}
	if tpl.Title != nil {
		fields["title"] = *tpl.Title
	}
	if tpl.ContentTemplate != nil {
		fields["content_template"] = *tpl.ContentTemplate
	}
	if tpl.PayloadTemplate != nil {
		fields["payload_template"] = *tpl.PayloadTemplate
	}
	if tpl.ButtonTemplate != nil {
		fields["button_template"] = *tpl.ButtonTemplate
	}
	if tpl.URL != nil {
		fields["url"] = *tpl.URL
	}
	if tpl.UniURL != nil {
		fields["uni_url"] = *tpl.UniURL
	}
	if tpl.WebhookURL != nil {
		fields["webhook_url"] = *tpl.WebhookURL
	}
	if tpl.Image != nil {
		fields["image"] = *tpl.Image
	}
	if tpl.Enabled != nil {
		fields["enabled"] = *tpl.Enabled
	}
	if tpl.PushRule != nil {
		fields["push_rule"] = *tpl.PushRule
	}
	if tpl.Minute != nil {
		fields["minute"] = *tpl.Minute
	}

	var existing seedMessageTemplateRow
	err := db.Table("sys_message_template").
		WhereEq("source", "system").WhereEq("type", tplType).WhereEq("key", key).
		FirstInto(ctx, &existing)
	if err == nil {
		if existing.IsModified == 1 {
			return existing.ID, nil
		}
		fields["updated_at"] = now
		if _, err := db.Table("sys_message_template").
			WhereEq("id", existing.ID).Update(ctx, fields); err != nil {
			return 0, err
		}
		return existing.ID, nil
	}
	if !db.IsNotFound(err) {
		return 0, err
	}

	id := snowflake.Next()
	if fields["enabled"] == nil {
		fields["enabled"] = int64(1)
	}
	fields["id"] = id
	fields["type"] = tplType
	fields["key"] = key
	fields["is_system"] = int64(1)
	fields["source"] = "system"
	fields["is_modified"] = int64(0)
	fields["created_at"] = now
	fields["updated_at"] = now
	if err := db.Table("sys_message_template").Insert(ctx, fields); err != nil {
		return 0, err
	}
	return id, nil
}

func linkSeedDefinitionTemplate(ctx context.Context, definitionID, templateID, now int64) error {
	exists, err := db.Table("sys_message_definition_template").
		WhereEq("definition_id", definitionID).WhereEq("template_id", templateID).
		Exists(ctx)
	if err != nil || exists {
		return err
	}
	return db.Table("sys_message_definition_template").Insert(ctx, db.Values{
		"definition_id": definitionID,
		"template_id":   templateID,
		"created_at":    now,
		"updated_at":    now,
	})
}

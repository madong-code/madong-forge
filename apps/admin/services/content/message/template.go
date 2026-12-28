package message

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/core/crud"
	"madong/core/foundation/query"
	"madong/core/foundation/snowflake"
	"strings"
	"time"
)

var TemplateOptions = crud.Options[content.TemplateRow]{
	Table:   content.TableMessageTemplate,
	Columns: content.TemplateColumns,
	ID:      func(row *content.TemplateRow) int64 { return row.ID },
}

var seedSnapshotFields = []string{
	"type", "key", "template_id", "title", "content_template", "payload_template",
	"button_template", "url", "uni_url", "webhook_url", "image", "enabled",
	"push_rule", "minute",
}

var seedRestoreFields = []string{
	"template_id", "title", "content_template", "payload_template",
	"button_template", "url", "uni_url", "webhook_url", "image", "enabled",
	"push_rule", "minute",
}

var (
	errTemplateNotFound       = errors.New("模板不存在")
	errTemplateKeyRequired    = errors.New("模板标识不能为空")
	errDuplicateTemplate      = errors.New("同一来源下已存在相同模板标识，请更换模板 code")
	errTemplateRestoreSeed    = errors.New("仅框架/插件种子模板支持恢复默认")
	errTemplateNoSnapshot     = errors.New("当前模板没有可恢复的默认快照")
	errTemplateBrokenSnapshot = errors.New("模板默认快照已损坏，无法恢复")
	errTemplateSeedProtected  = errors.New("框架/插件种子模板不可删除，仅后台自建模板可删除。")
	errTemplateLinked         = errors.New("该模板已被消息定义关联，无法删除。请先解除关联后再操作。")
)

// TemplateIndex paginates templates joined through a definition when defID > 0.
func TemplateIndex(ctx context.Context, defID int64, params query.Params) ([]content.TemplateRow, int, error) {
	filters := make([]query.Filter, 0, len(params.Filters))
	for _, filter := range params.Filters {
		filter.Field = "t." + filter.Field
		filters = append(filters, filter)
	}
	return content.PageTemplatesByDefinition(
		ctx, defID, filters, params.SortField, params.SortOrder, params.Page, params.Limit,
	)
}

// TemplateStore inserts a user-created template and optionally links a definition.
func TemplateStore(ctx context.Context, data map[string]any) (int64, error) {
	templateType := crud.ToString(data["type"])
	if templateType == "" {
		templateType = "system"
		data["type"] = templateType
	}
	if crud.IsBlank(data["key"]) {
		return 0, errTemplateKeyRequired
	}

	if raw, ok := data["payload_template"]; ok {
		data["payload_template"] = normalizePayload(raw)
	}
	if templateType != "sms" {
		data["template_id"] = nil
	}
	if err := assertTemplateUnique(ctx, crud.ToString(data["key"]), templateType, "user", 0); err != nil {
		return 0, err
	}

	definitionID, _ := crud.ToID(data["definition_id"])
	delete(data, "definition_id")
	delete(data, "id")

	id := snowflake.Next()
	now := time.Now().Unix()
	data["id"] = id
	data["source"] = "user"
	data["is_system"] = 0
	data["is_modified"] = 0
	data["modified_by"] = nil
	data["seed_snapshot"] = nil
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = now
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = now
	}

	if err := content.InsertTemplate(ctx, db.Values(data)); err != nil {
		return 0, err
	}

	if definitionID > 0 && !definitionTemplateExists(ctx, definitionID, id) {
		values := db.Values{
			"definition_id": definitionID, "template_id": id,
			"created_at": now, "updated_at": now,
		}
		if err := content.InsertDefinitionTemplate(ctx, values); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// TemplateUpdate keeps seed templates' key/type immutable and records a snapshot.
func TemplateUpdate(ctx context.Context, id int64, data map[string]any, operatorID int64) error {
	row, err := content.FindTemplate(ctx, id)
	if err != nil {
		return errTemplateNotFound
	}
	for _, protected := range []string{"id", "source", "is_system", "is_modified", "modified_by", "seed_snapshot"} {
		delete(data, protected)
	}
	if raw, ok := data["payload_template"]; ok {
		data["payload_template"] = normalizePayload(raw)
	}

	source := row.Source
	if source == "" {
		source = "user"
	}
	if source == "user" {
		key := crud.ToString(data["key"])
		if row.Key != nil && key == "" {
			key = *row.Key
		}
		if key == "" {
			return errTemplateKeyRequired
		}
		data["key"] = key
		templateType := crud.ToString(data["type"])
		if templateType == "" {
			templateType = row.Type
		}
		if err := assertTemplateUnique(ctx, key, templateType, "user", id); err != nil {
			return err
		}
		if templateType != "sms" {
			data["template_id"] = nil
		}
	} else {
		delete(data, "key")
		delete(data, "type")
		if row.Type != "sms" {
			data["template_id"] = nil
		}
		if row.IsModified == 0 && (row.SeedSnapshot == nil || *row.SeedSnapshot == "") {
			snapshot := map[string]any{}
			for _, field := range seedSnapshotFields {
				snapshot[field] = templateField(row, field)
			}
			data["seed_snapshot"] = svccontent.JSONText(snapshot)
		}
		data["is_modified"] = 1
		data["modified_by"] = operatorID
	}

	allowed := map[string]bool{}
	for _, field := range seedSnapshotFields {
		allowed[field] = true
	}
	for key := range data {
		if !allowed[key] && key != "is_modified" && key != "modified_by" && key != "seed_snapshot" {
			delete(data, key)
		}
	}
	data["updated_at"] = svccontent.Now()
	_, err = content.UpdateTemplate(ctx, id, db.Values(data))
	return err
}

// TemplateChangeStatus updates a template's enabled flag.
func TemplateChangeStatus(ctx context.Context, id int64, enabled any) error {
	_, err := content.UpdateTemplate(ctx, id, db.Values{
		"enabled": enabled, "updated_at": svccontent.Now(),
	})
	return err
}

// TemplateRestore restores a seed template from its saved snapshot.
func TemplateRestore(ctx context.Context, id int64) error {
	row, err := content.FindTemplate(ctx, id)
	if err != nil {
		return errTemplateNotFound
	}
	if row.Source == "user" {
		return errTemplateRestoreSeed
	}
	if row.SeedSnapshot == nil || *row.SeedSnapshot == "" {
		return errTemplateNoSnapshot
	}
	snapshot := svccontent.DecodeObject(*row.SeedSnapshot)
	if snapshot == nil {
		return errTemplateBrokenSnapshot
	}

	values := db.Values{
		"is_modified": 0, "modified_by": nil, "seed_snapshot": nil,
		"updated_at": svccontent.Now(),
	}
	for _, field := range seedRestoreFields {
		if value, ok := snapshot[field]; ok {
			values[field] = value
		}
	}
	_, err = content.UpdateTemplate(ctx, id, values)
	return err
}

// TemplateDelete guards seed templates and linked templates before deleting.
func TemplateDelete(ctx context.Context, ids []int64) error {
	rows, err := content.ListTemplatesByIDs(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Source == "" || row.Source != "user" {
			return errTemplateSeedProtected
		}
	}
	linked, err := content.CountDefinitionTemplatesByTemplate(ctx, ids)
	if err != nil {
		return err
	}
	if linked > 0 {
		return errTemplateLinked
	}
	_, err = content.DeleteTemplates(ctx, ids)
	return err
}

// TemplateRegistered returns the registered framework/plugin/custom catalog.
func TemplateRegistered(ctx context.Context) ([]map[string]any, error) {
	rows, err := content.ListRegisteredTemplates(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		source := row.Source
		if source == "" {
			source = "system"
		}
		key := svccontent.ValStr(row.Key)
		title := svccontent.ValStr(row.Title)
		if title == "" {
			title = key
		}
		value := source + "|" + row.Type + "|" + key
		items = append(items, map[string]any{
			"source": source, "type": row.Type, "key": key,
			"title": title, "origin": source, "managed": row.IsSystem == 1,
			"value": value, "label": source + " / " + row.Type + " / " + title,
		})
	}
	return items, nil
}

// TemplatePreview renders a template preview from inline input or the database.
func TemplatePreview(ctx context.Context, body map[string]any) (map[string]any, error) {
	channel := strings.TrimSpace(crud.ToString(body["type"]))
	if channel == "" {
		channel = "system"
	}
	switch channel {
	case "system", "sms", "email", "webhook":
	default:
		return nil, errors.New("不支持的消息模板类型: " + channel)
	}

	mode := strings.TrimSpace(crud.ToString(body["mode"]))
	if mode == "" {
		mode = "database"
	}
	switch mode {
	case "database", "inline", "custom":
	default:
		return nil, errors.New("不支持的模板模式: " + mode)
	}

	vars := map[string]any{
		"code": "123456", "nickname": "演示用户", "site_name": "madong.tech",
		"order_no": "DEMO202612020001", "amount": "99.00",
		"event": "order.paid", "url": "https://madong.tech",
	}
	if raw, ok := body["vars"]; ok {
		var custom map[string]any
		switch typed := raw.(type) {
		case string:
			if err := json.Unmarshal([]byte(typed), &custom); err != nil {
				return nil, errors.New("预览变量不是合法 JSON")
			}
		case map[string]any:
			custom = typed
		}
		for key, value := range custom {
			vars[key] = value
		}
	}

	var row *content.TemplateRow
	if mode == "inline" {
		contentTemplate := crud.ToString(body["inline_template"])
		if contentTemplate == "" {
			contentTemplate = crud.ToString(body["content_template"])
		}
		if strings.TrimSpace(contentTemplate) == "" {
			return nil, errors.New("HTML 字符串模板内容不能为空")
		}
		title := crud.ToString(body["title"])
		if title == "" {
			title = "inline"
		}
		payload := crud.ToString(body["payload_template"])
		url := crud.ToString(body["url"])
		if url == "" {
			url = crud.ToString(body["webhook_url"])
		}
		row = &content.TemplateRow{
			Type: channel, Title: &title, ContentTemplate: &contentTemplate,
			PayloadTemplate: &payload, URL: &url,
		}
	} else {
		key := strings.TrimSpace(crud.ToString(body["key"]))
		if key == "" {
			return nil, errTemplateKeyRequired
		}
		source := strings.TrimSpace(crud.ToString(body["source"]))
		if source == "" && mode == "database" {
			source = "user"
		}
		found, err := content.FindTemplateForPreview(ctx, key, channel, source)
		if err != nil {
			return nil, errors.New("模板未命中，请检查类型、来源和模板标识")
		}
		row = found
	}

	return map[string]any{
		"mode": mode, "channel": channel, "rendered": renderTemplate(channel, row, vars),
	}, nil
}

func renderTemplate(channel string, row *content.TemplateRow, vars map[string]any) map[string]any {
	replacer := templateReplacer(vars)
	render := func(text *string) any {
		if text == nil {
			return nil
		}
		return replacer.Replace(*text)
	}

	switch channel {
	case "system":
		return map[string]any{
			"title": render(row.Title), "content": render(row.ContentTemplate),
			"button_template": render(row.ButtonTemplate),
			"url":             render(row.URL), "uni_url": render(row.UniURL),
		}
	case "email":
		return map[string]any{"subject": render(row.Title), "content": render(row.ContentTemplate)}
	case "sms":
		templateID := svccontent.ValStr(row.TemplateID)
		if templateID == "" {
			templateID = svccontent.ValStr(row.Key)
		}
		return map[string]any{"template_id": templateID, "data": vars, "gateway": nil}
	default:
		var payload any = map[string]any{}
		if raw := svccontent.ValStr(row.PayloadTemplate); raw != "" {
			decoded := svccontent.DecodeObject(raw)
			if decoded != nil {
				object := map[string]any{}
				for key, value := range decoded {
					if text, ok := value.(string); ok {
						object[key] = replacer.Replace(text)
					} else {
						object[key] = value
					}
				}
				payload = object
			} else {
				payload = replacer.Replace(raw)
			}
		} else {
			object := map[string]any{}
			for key, value := range vars {
				object[key] = value
			}
			payload = object
		}
		return map[string]any{"url": render(row.URL), "payload": payload}
	}
}

func templateReplacer(vars map[string]any) *strings.Replacer {
	pairs := make([]string, 0, len(vars)*2)
	for key, value := range vars {
		pairs = append(pairs, "{"+key+"}", crud.ToString(value))
	}
	return strings.NewReplacer(pairs...)
}

func templateField(row *content.TemplateRow, field string) any {
	switch field {
	case "type":
		return row.Type
	case "key":
		return row.Key
	case "template_id":
		return row.TemplateID
	case "title":
		return row.Title
	case "content_template":
		return row.ContentTemplate
	case "payload_template":
		return row.PayloadTemplate
	case "button_template":
		return row.ButtonTemplate
	case "url":
		return row.URL
	case "uni_url":
		return row.UniURL
	case "webhook_url":
		return row.WebhookURL
	case "image":
		return row.Image
	case "enabled":
		return row.Enabled
	case "push_rule":
		return row.PushRule
	case "minute":
		return row.Minute
	default:
		return nil
	}
}

func normalizePayload(raw any) any {
	if raw == nil {
		return nil
	}
	switch typed := raw.(type) {
	case map[string]any, []any:
		return svccontent.JSONText(typed)
	case string:
		return typed
	default:
		return nil
	}
}

func assertTemplateUnique(ctx context.Context, key, templateType, source string, excludeID int64) error {
	exists, err := content.ExistsTemplate(ctx, key, templateType, source, excludeID)
	if err != nil {
		return err
	}
	if exists {
		return errDuplicateTemplate
	}
	return nil
}

func definitionTemplateExists(ctx context.Context, definitionID, templateID int64) bool {
	exists, err := content.DefinitionTemplateExists(ctx, definitionID, templateID)
	return err == nil && exists
}

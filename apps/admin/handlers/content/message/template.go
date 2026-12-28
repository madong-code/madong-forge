package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcmsg "madong/apps/admin/services/content/message"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"madong/core/foundation/query"
	"strconv"
)

// TemplateIndex answers GET /content/message/template. When definition_id is
// supplied, templates are joined through sys_message_definition_template.
func TemplateIndex(r *web.Request) *web.Response {
	defID := content.ParamInt(r, "EQ_definition_id", 0)
	if defID == 0 {
		return crud.Index(r, svcmsg.TemplateOptions)
	}
	params := query.Parse(r, svcmsg.TemplateOptions.Columns)
	rows, total, err := svcmsg.TemplateIndex(r.Context(), defID, params)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"items": rows, "total": total})
}

// TemplateShow answers GET /content/message/template/{id}.
func TemplateShow(r *web.Request) *web.Response {
	return crud.Show(r, svcmsg.TemplateOptions)
}

// TemplateStore answers POST /content/message/template: backend-created
// templates are always source=user and can optionally link a definition.
func TemplateStore(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.TemplateOptions.Table, Columns: svcmsg.TemplateOptions.Columns,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	id, err := svcmsg.TemplateStore(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// TemplateUpdate answers PUT /content/message/template/{id}: seed templates
// keep their key/type immutable and record a snapshot on first edit.
func TemplateUpdate(r *web.Request) *web.Response {
	id := content.PathID(r)
	if id == 0 {
		return envelope.FailMsg("模板不存在")
	}
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.TemplateOptions.Table, Columns: svcmsg.TemplateOptions.Columns,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	if err := svcmsg.TemplateUpdate(r.Context(), id, data, content.UserID(r)); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// TemplateChangeStatus answers PUT /content/message/template/{id}/enabled.
func TemplateChangeStatus(r *web.Request) *web.Response {
	id := content.PathID(r)
	if id == 0 {
		if parsed, ok := crud.ToID(content.Body(r)["id"]); ok {
			id = parsed
		}
	}
	body := content.Body(r)
	if id == 0 {
		return envelope.FailMsg("参数异常缺少主键或启用状态")
	}
	enabled, hasEnabled := body["enabled"]
	if !hasEnabled {
		return envelope.FailMsg("参数异常缺少主键或启用状态")
	}
	if err := svcmsg.TemplateChangeStatus(r.Context(), id, enabled); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// TemplateRestore answers POST /content/message/template/{id}/restore.
func TemplateRestore(r *web.Request) *web.Response {
	id := content.PathID(r)
	if id == 0 {
		return envelope.FailMsg("模板ID不能为空")
	}
	if err := svcmsg.TemplateRestore(r.Context(), id); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// TemplateDestroy and TemplateBatchDelete answer DELETE /content/message/template/{id}
// and DELETE /content/message/template.
func TemplateDestroy(r *web.Request) *web.Response     { return templateDelete(r) }
func TemplateBatchDelete(r *web.Request) *web.Response { return templateDelete(r) }

func templateDelete(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}
	if err := svcmsg.TemplateDelete(r.Context(), ids); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// TemplateRegistered answers GET /content/message/template/registered: the
// registered framework/plugin/custom template catalog excluding user rows.
func TemplateRegistered(r *web.Request) *web.Response {
	items, err := svcmsg.TemplateRegistered(r.Context())
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", items)
}

// TemplatePreview answers POST /content/message/template/preview.
func TemplatePreview(r *web.Request) *web.Response {
	out, err := svcmsg.TemplatePreview(r.Context(), content.Body(r))
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", out)
}

package message

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/content"
	svcmsg "madong/apps/admin/services/content/message"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /content/message/manage.
func ManageIndex(r *web.Request) *web.Response {
	return crud.Index(r, svcmsg.ManageOptions)
}

// Show answers GET /content/message/manage/{id}.
func ManageShow(r *web.Request) *web.Response {
	return crud.Show(r, svcmsg.ManageOptions)
}

// Store answers POST /content/message/manage.
func ManageStore(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.ManageOptions.Table, Columns: svcmsg.ManageOptions.Columns,
		Aliases: svcmsg.ManageOptions.Aliases,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	if crud.IsBlank(data["category_id"]) || crud.IsBlank(data["key"]) || crud.IsBlank(data["name"]) {
		return envelope.FailMsg("分类、标识和名称不能为空")
	}
	id, err := svcmsg.ManageStore(r.Context(), data)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /content/message/manage/{id}.
func ManageUpdate(r *web.Request) *web.Response {
	data, err := crud.InputFilter(r, crud.WriteOptions{
		Table: svcmsg.ManageOptions.Table, Columns: svcmsg.ManageOptions.Columns,
		Aliases: svcmsg.ManageOptions.Aliases,
	})
	if err != nil {
		return envelope.Fail(err)
	}
	id := content.PathID(r)
	if id == 0 {
		if parsed, ok := crud.ToID(data["id"]); ok {
			id = parsed
		}
	}
	if id == 0 {
		return envelope.FailMsg("参数异常缺少主键")
	}
	if err := svcmsg.ManageUpdate(r.Context(), id, data); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", []any{})
}

// Destroy and BatchDelete answer DELETE /content/message/manage/{id} and
// DELETE /content/message/manage: system definitions are protected and pivot
// links are cleared before removing the definition.
func ManageDestroy(r *web.Request) *web.Response     { return manageDelete(r) }
func ManageBatchDelete(r *web.Request) *web.Response { return manageDelete(r) }

func manageDelete(r *web.Request) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}
	deleted, err := svcmsg.ManageDelete(r.Context(), ids)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", deleted)
}

// ManageTemplateList answers GET /content/message/manage/{id}/templates.
func ManageTemplateList(r *web.Request) *web.Response {
	ids, err := svcmsg.ManageTemplateList(r.Context(), content.PathID(r))
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", ids)
}

// ManageTemplateSync answers POST /content/message/manage/{id}/templates:
// replaces the definition's template links wholesale.
func ManageTemplateSync(r *web.Request) *web.Response {
	templateIDs := content.BodyIDs(r, "template_ids", "ids", "data")
	if err := svcmsg.ManageTemplateSync(r.Context(), content.PathID(r), templateIDs); err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", nil)
}

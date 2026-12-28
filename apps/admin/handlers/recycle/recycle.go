// Package recycle serves /system/recycle/*: the recycle-bin listing, detail,
// hard deletes, and restore (single and batch). Restore replays the captured
// row into its original table after validating the table name, then drops the
// recycle-bin entry, mirroring RecycleBinService::restoreRecycleBin.
package recycle

import (
	"go.laravel.com/web"
	svcrecycle "madong/apps/admin/services/recycle"
	"madong/core/crud"
	"madong/core/foundation/envelope"
)

// Permissions (from PHP RecycleBinController):
// GET /system/recycle        system:recycle:list
// GET /system/recycle/{id}   system:recycle:read
// DELETE /system/recycle     system:recycle:delete
// DELETE /system/recycle/{id} system:recycle:delete
// PUT /system/recycle/{id}/restore system:recycle:recover
// PUT /system/recycle/restore      system:recycle:recover

// Index answers GET /system/recycle.
func Index(r *web.Request) *web.Response { return crud.Index(r, svcrecycle.Options) }

// Show answers GET /system/recycle/{id}.
func Show(r *web.Request) *web.Response { return crud.Show(r, svcrecycle.Options) }

// Destroy answers DELETE /system/recycle/{id} and DELETE /system/recycle
// (hard delete: sys_recycle_bin has no soft-delete column).
func Destroy(r *web.Request) *web.Response {
	ctx := r.Context()
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted, err := svcrecycle.Destroy(ctx, ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// Restore answers PUT /system/recycle/{id}/restore.
func Restore(r *web.Request) *web.Response {
	id := crud.PathID(r)
	if id == 0 {
		id, _ = crud.ToID(crud.BodyValue(r, "id"))
	}
	if id == 0 {
		return envelope.FailMsg("回收站记录不存在")
	}

	if err := svcrecycle.RestoreOne(r.Context(), id); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", nil)
}

// BatchRestore answers PUT /system/recycle/restore.
func BatchRestore(r *web.Request) *web.Response {
	ids, err := crud.ParseIDList(crud.BodyValue(r, "ids"))
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("请选择要恢复的回收站记录")
	}

	for _, id := range ids {
		if err := svcrecycle.RestoreOne(r.Context(), id); err != nil {
			return envelope.Fail(err)
		}
	}

	return envelope.SuccessMsg("ok", nil)
}

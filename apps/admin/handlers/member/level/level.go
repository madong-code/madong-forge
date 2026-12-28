// Package level serves /member/level/*.
//
// Endpoints and required permission codes (PHP LevelController; no
// #[AllowAnonymous] on any action):
//
//	GET    /member/level      -> member:level:list    (Index)
//	POST   /member/level      -> member:level:create  (Store)
//	DELETE /member/level      -> member:level:delete  (BatchDelete)
//	GET    /member/level/{id} -> member:level:read    (Show)
//	PUT    /member/level/{id} -> member:level:update  (Update)
//	DELETE /member/level/{id} -> member:level:delete  (Destroy)
//
// member_level has no deleted_at column, so deletes are hard deletes like the
// PHP MemberLevel model (no SoftDeletes trait).
package level

import (
	"go.laravel.com/web"
	"madong/apps/admin/handlers/member/shared"
	svcmember "madong/apps/admin/services/member"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
)

// Index answers GET /member/level with the four list formats.
func Index(r *web.Request) *web.Response {
	return crud.Index(r, svcmember.LevelOptions)
}

// Show answers GET /member/level/{id}.
func Show(r *web.Request) *web.Response {
	return crud.Show(r, svcmember.LevelOptions)
}

// Store answers POST /member/level with a snowflake primary key.
func Store(r *web.Request) *web.Response {
	id, res := shared.InsertSnowflake(r, svcmember.LevelOptions.Table, svcmember.LevelOptions.Columns)
	if res != nil {
		return res
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT /member/level/{id}.
func Update(r *web.Request) *web.Response {
	return crud.Update(r, svcmember.LevelWriteOptions)
}

// Destroy answers DELETE /member/level/{id}.
func Destroy(r *web.Request) *web.Response {
	return shared.HardDelete(r, svcmember.LevelOptions.Table)
}

// BatchDelete answers DELETE /member/level.
func BatchDelete(r *web.Request) *web.Response {
	return shared.HardDelete(r, svcmember.LevelOptions.Table)
}

// Package opscommon holds the small helpers shared by the ops handlers:
// current-admin stamps and hard-delete destroy semantics. The PHP ops models
// do not use SoftDeletes, so unlike crud.Destroy their destroy actions remove
// rows outright and return the deleted id collection.
package opscommon

import (
	"context"
	"go.laravel.com/web"
	svcops "madong/apps/admin/services/ops"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"madong/core/recycle"
)

// CurrentUserID parses the verified user id from the JWT claims.
func CurrentUserID(r *web.Request) (int64, bool) {
	return shared.RequestUserID(r)
}

// StampCreatedBy fills created_by from the token unless the body already
// provided a value.
func StampCreatedBy(r *web.Request, data crud.Values) {
	uid, ok := CurrentUserID(r)
	svcops.StampCreatedBy(uid, ok, data)
}

// StampUpdatedBy fills updated_by from the token unless the body already
// provided a value.
func StampUpdatedBy(r *web.Request, data crud.Values) {
	uid, ok := CurrentUserID(r)
	svcops.StampUpdatedBy(uid, ok, data)
}

// HardDestroy answers DELETE baseUrl and DELETE baseUrl/{id} for tables
// without a SoftDeletes trait. Missing ids are skipped and the remaining ids
// are returned as strings, mirroring the PHP Crud::destroy loop.
func HardDestroy(r *web.Request, table string) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted, err := svcops.HardDestroy(r.Context(), table, ids, recycle.MetaFromRequest(r))
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// Exists checks whether a row with the given id is present.
func Exists(ctx context.Context, table string, id int64) (bool, error) {
	return svcops.Exists(ctx, table, id)
}

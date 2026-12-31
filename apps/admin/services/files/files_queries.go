// Package files holds data access for sys_upload and the admin password lookup
// used by destructive file operations.
package files

import (
	"context"
	"go.laravel.com/db"
	"madong/apps/shared/models"
	"madong/core/recycle"
)

const TableUpload = "sys_upload"

// FindByID returns the upload row with id, or found=false when missing.
func FindByID(ctx context.Context, id any) (*models.Upload, bool, error) {
	row, err := db.Table(TableUpload).Find[models.Upload](ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// FindByHash returns the first upload row with the given hash, or found=false.
func FindByHash(ctx context.Context, hash string) (*models.Upload, bool, error) {
	row, err := db.Table(TableUpload).WhereEq("hash", hash).First[models.Upload](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// FindDedupe returns the row matching hash+platform+space+source, or found=false.
func FindDedupe(ctx context.Context, hash, platform, space, source string) (*models.Upload, bool, error) {
	row, err := db.Table(TableUpload).
		WhereEq("hash", hash).
		WhereEq("platform", platform).
		WhereEq("space", space).
		WhereEq("source", source).
		First[models.Upload](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &row, true, nil
}

// Insert adds one upload row.
func Insert(ctx context.Context, values db.Values) error {
	return db.Table(TableUpload).Insert(ctx, values)
}

// UpdateByID refreshes an existing upload row in place (used when a dedupe
// hit turns out to have lost its physical/remote object).
func UpdateByID(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableUpload).WhereEq("id", id).Update(ctx, values)
	return err
}

// ListByIDs returns the upload rows with the given ids.
func ListByIDs(ctx context.Context, ids []int64) ([]models.Upload, error) {
	return db.Table(TableUpload).WhereIn("id", ids).Get[models.Upload](ctx)
}

// DeleteByID captures a recycle snapshot and hard-deletes one upload row.
func DeleteByID(ctx context.Context, id int64) error {
	_, err := recycle.Delete(ctx, TableUpload, []int64{id}, false, recycle.MetaFromContext(ctx))
	return err
}

// FindAdminPassword returns the bcrypt password hash of a live admin.
func FindAdminPassword(ctx context.Context, uid int64) (string, error) {
	return db.SelectOne[string](ctx,
		"select password from sys_admin where id = ? and deleted_at is null", uid)
}

// FindEnabledConfigContent returns the content of the first enabled config row
// with code, or nil when missing or when content is null.
func FindEnabledConfigContent(ctx context.Context, code string) (*string, error) {
	row, err := db.Table("sys_config").
		WhereNull("deleted_at").
		WhereEq("code", code).
		WhereEq("enabled", 1).
		First[models.Config](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return row.Content, nil
}

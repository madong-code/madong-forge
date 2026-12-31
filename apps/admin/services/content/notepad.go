package content

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/core/recycle"
)

const (
	TableNotepadFolder   = "sys_notepad_folder"
	TableNotepadDocument = "sys_notepad_document"
)

type FolderRow struct {
	ID        int64   `db:"id" json:"id"`
	Pid       int64   `db:"pid" json:"pid"`
	UserID    int64   `db:"user_id" json:"user_id"`
	Name      string  `db:"name" json:"name"`
	Icon      *string `db:"icon" json:"icon"`
	Sort      int64   `db:"sort" json:"sort"`
	DocCount  int64   `db:"doc_count" json:"doc_count"`
	CreatedAt *int64  `db:"created_at" json:"created_at"`
	UpdatedAt *int64  `db:"updated_at" json:"updated_at"`
}

type DocumentRow struct {
	ID          int64   `db:"id" json:"id"`
	FolderID    int64   `db:"folder_id" json:"folder_id"`
	UserID      int64   `db:"user_id" json:"user_id"`
	Title       string  `db:"title" json:"title"`
	Content     *string `db:"content" json:"content"`
	ContentHTML *string `db:"content_html" json:"content_html"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
}

func ListUserFolders(ctx context.Context, uid int64) ([]FolderRow, error) {
	return db.Table(TableNotepadFolder).WhereEq("user_id", uid).
		OrderBy("sort").OrderBy("id").Get[FolderRow](ctx)
}

func MaxFolderSort(ctx context.Context, uid int64) (int64, bool) {
	maxSort, err := db.Table(TableNotepadFolder).WhereEq("user_id", uid).Max[int64](ctx, "sort")
	if err != nil {
		return 0, false
	}
	return maxSort, true
}

func InsertFolder(ctx context.Context, values db.Values) error {
	return db.Table(TableNotepadFolder).Insert(ctx, values)
}

func ExistsFolder(ctx context.Context, id, uid int64) (bool, error) {
	return db.Table(TableNotepadFolder).WhereEq("id", id).WhereEq("user_id", uid).Exists(ctx)
}

func UpdateFolder(ctx context.Context, id, uid int64, values db.Values) (int64, error) {
	return db.Table(TableNotepadFolder).WhereEq("id", id).WhereEq("user_id", uid).Update(ctx, values)
}

func ListChildFolders(ctx context.Context, uid, pid int64) ([]FolderRow, error) {
	return db.Table(TableNotepadFolder).WhereEq("pid", pid).WhereEq("user_id", uid).
		Get[FolderRow](ctx)
}

func DeleteFolders(ctx context.Context, uid int64, ids []int64) (int64, error) {
	owned, err := db.Table(TableNotepadFolder).WhereEq("user_id", uid).WhereIn("id", ids).Pluck[int64](ctx, "id")
	if err != nil {
		return 0, err
	}
	meta := recycle.MetaFromContext(ctx)
	if err := recycle.Capture(ctx, TableNotepadFolder, owned, meta); err != nil {
		return 0, err
	}
	return db.Table(TableNotepadFolder).WhereEq("user_id", uid).WhereIn("id", ids).Delete(ctx)
}

func DeleteDocumentsInFolders(ctx context.Context, uid int64, ids []int64) (int64, error) {
	return db.Table(TableNotepadDocument).WhereEq("user_id", uid).WhereIn("folder_id", ids).Delete(ctx)
}

func ListUserDocuments(ctx context.Context, uid, folderID int64, hasFolder bool, keyword string) ([]DocumentRow, error) {
	q := db.Table(TableNotepadDocument).WhereEq("user_id", uid)
	if hasFolder {
		q = q.WhereEq("folder_id", folderID)
	}
	if keyword != "" {
		pattern := "%" + keyword + "%"
		q = q.WhereGroup(func(sub *db.Query) *db.Query {
			return sub.WhereLike("title", pattern, false).OrWhereLike("content", pattern, false)
		})
	}
	return q.OrderByDesc("updated_at").Get[DocumentRow](ctx)
}

// FindOwnedDocument returns nil without error when the row is absent,
// converting the query layer's NotFoundError inside the data-access layer.
func FindOwnedDocument(ctx context.Context, uid, id int64) (*DocumentRow, error) {
	if uid == 0 || id == 0 {
		return nil, nil
	}
	row, err := db.Table(TableNotepadDocument).WhereEq("id", id).WhereEq("user_id", uid).
		First[DocumentRow](ctx)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

func InsertDocument(ctx context.Context, values db.Values) error {
	return db.Table(TableNotepadDocument).Insert(ctx, values)
}

func UpdateDocument(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableNotepadDocument).WhereEq("id", id).Update(ctx, values)
}

func DeleteDocument(ctx context.Context, id int64) (int64, error) {
	if err := recycle.Capture(ctx, TableNotepadDocument, []int64{id}, recycle.MetaFromContext(ctx)); err != nil {
		return 0, err
	}
	return db.Table(TableNotepadDocument).WhereEq("id", id).Delete(ctx)
}

func IncrementFolderDocCount(ctx context.Context, folderID, uid int64) (int64, error) {
	return db.Table(TableNotepadFolder).WhereEq("id", folderID).
		WhereEq("user_id", uid).Increment(ctx, "doc_count", 1)
}

func DecrementFolderDocCount(ctx context.Context, folderID, uid int64, onlyPositive bool) (int64, error) {
	q := db.Table(TableNotepadFolder).WhereEq("id", folderID).WhereEq("user_id", uid)
	if onlyPositive {
		q = q.WhereGt("doc_count", 0)
	}
	return q.Decrement(ctx, "doc_count", 1)
}

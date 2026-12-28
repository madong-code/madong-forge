package notepad

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/core/foundation/snowflake"
	"strings"
)

// ErrDocumentNotFound signals a missing or unowned document.
var ErrDocumentNotFound = errors.New("文档不存在")

// DocumentIndex lists the user's documents, optionally filtered by folder and keyword.
func DocumentIndex(ctx context.Context, uid int64, folderID, keyword string) ([]content.DocumentRow, error) {
	var id int64
	hasFolder := false
	if folderID != "" && folderID != "recent" {
		if parsed, ok := toInt64(folderID); ok {
			id, hasFolder = parsed, true
		}
	}
	return content.ListUserDocuments(ctx, uid, id, hasFolder, strings.TrimSpace(keyword))
}

// DocumentShow returns one owned document.
func DocumentShow(ctx context.Context, uid, id int64) (*content.DocumentRow, error) {
	doc, err := content.FindOwnedDocument(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocumentNotFound
	}
	return doc, nil
}

// DocumentStore inserts a document and increments the owning folder's doc_count.
func DocumentStore(ctx context.Context, uid, folderID int64, body map[string]any) (*content.DocumentRow, error) {
	title := strings.TrimSpace(ContentParamString(body, "title"))
	if title == "" {
		title = "未命名文档"
	}
	contentText := ContentParamString(body, "content")
	contentHTML := body["content_html"]
	if contentHTML != nil && contentHTML == "" {
		contentHTML = nil
	}

	now := svccontent.Now()
	doc := content.DocumentRow{
		ID: snowflake.Next(), FolderID: folderID, UserID: uid,
		Title: title, CreatedAt: &now, UpdatedAt: &now,
	}
	if contentText != "" {
		doc.Content = &contentText
	}
	if html, ok := contentHTML.(string); ok {
		doc.ContentHTML = &html
	}

	if err := content.InsertDocument(ctx, db.Values{
		"id": doc.ID, "folder_id": doc.FolderID, "user_id": doc.UserID,
		"title": doc.Title, "content": doc.Content, "content_html": doc.ContentHTML,
		"created_at": now, "updated_at": now,
	}); err != nil {
		return nil, err
	}
	if _, err := content.IncrementFolderDocCount(ctx, folderID, uid); err != nil {
		return nil, err
	}
	return &doc, nil
}

// DocumentUpdate updates an owned document and keeps folder doc_count in sync.
func DocumentUpdate(ctx context.Context, uid, id int64, body map[string]any) (*content.DocumentRow, error) {
	doc, err := content.FindOwnedDocument(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, ErrDocumentNotFound
	}

	values := db.Values{"updated_at": svccontent.Now()}
	if _, ok := body["title"]; ok {
		values["title"] = strings.TrimSpace(ContentParamString(body, "title"))
	}
	if raw, ok := body["content"]; ok {
		values["content"] = raw
	}
	if raw, ok := body["content_html"]; ok {
		values["content_html"] = raw
	}
	if newFolder, ok := BodyInt(body, "folder_id"); ok && newFolder != doc.FolderID {
		values["folder_id"] = newFolder
		if _, err := content.DecrementFolderDocCount(ctx, doc.FolderID, uid, false); err != nil {
			return nil, err
		}
		if _, err := content.IncrementFolderDocCount(ctx, newFolder, uid); err != nil {
			return nil, err
		}
	}

	if _, err := content.UpdateDocument(ctx, doc.ID, values); err != nil {
		return nil, err
	}
	return content.FindOwnedDocument(ctx, uid, doc.ID)
}

// DocumentMove moves a document to another folder and adjusts both doc_counts.
func DocumentMove(ctx context.Context, uid, id, newFolder int64) error {
	doc, err := content.FindOwnedDocument(ctx, uid, id)
	if err != nil {
		return err
	}
	if doc == nil {
		return ErrDocumentNotFound
	}
	now := svccontent.Now()
	if _, err := content.UpdateDocument(ctx, doc.ID, db.Values{
		"folder_id": newFolder, "updated_at": now,
	}); err != nil {
		return err
	}
	if _, err := content.DecrementFolderDocCount(ctx, doc.FolderID, uid, false); err != nil {
		return err
	}
	_, err = content.IncrementFolderDocCount(ctx, newFolder, uid)
	return err
}

// DocumentDelete removes an owned document and decrements its folder's doc_count.
func DocumentDelete(ctx context.Context, uid, id int64) error {
	doc, err := content.FindOwnedDocument(ctx, uid, id)
	if err != nil {
		return err
	}
	if doc == nil {
		return ErrDocumentNotFound
	}
	if _, err := content.DeleteDocument(ctx, doc.ID); err != nil {
		return err
	}
	_, err = content.DecrementFolderDocCount(ctx, doc.FolderID, uid, true)
	return err
}

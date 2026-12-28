package notepad

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/core/foundation/snowflake"
	"sort"
	"strconv"
	"strings"
)

// ErrFolderNotFound signals a missing or unowned folder.
var ErrFolderNotFound = errors.New("文件夹不存在")

// FolderTree returns the user's folder tree rooted at pid=0, sorted by sort.
func FolderTree(ctx context.Context, uid int64) ([]map[string]any, error) {
	rows, err := content.ListUserFolders(ctx, uid)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := folderMap(&row)
		item["doc_count"] = int(row.DocCount)
		items = append(items, item)
	}
	return buildFolderTree(items, "0"), nil
}

func buildFolderTree(items []map[string]any, pid string) []map[string]any {
	tree := make([]map[string]any, 0)
	for _, item := range items {
		if strconv.FormatInt(item["pid"].(int64), 10) != pid {
			continue
		}
		node := map[string]any{}
		for key, value := range item {
			node[key] = value
		}
		children := buildFolderTree(items, strconv.FormatInt(item["id"].(int64), 10))
		if len(children) > 0 {
			node["children"] = children
		}
		tree = append(tree, node)
	}
	sort.Slice(tree, func(i, j int) bool {
		return tree[i]["sort"].(int64) < tree[j]["sort"].(int64)
	})
	return tree
}

// FolderIndex returns the user's flat folder list.
func FolderIndex(ctx context.Context, uid int64) ([]content.FolderRow, error) {
	return content.ListUserFolders(ctx, uid)
}

// FolderStore inserts a folder, assigning the next sort value when omitted.
func FolderStore(ctx context.Context, uid int64, body map[string]any) (*content.FolderRow, error) {
	name := strings.TrimSpace(ContentParamString(body, "name"))
	pid, _ := BodyInt(body, "pid")
	sortValue, _ := BodyInt(body, "sort")
	if sortValue == 0 {
		if maxSort, ok := content.MaxFolderSort(ctx, uid); ok {
			sortValue = maxSort + 1
		} else {
			sortValue = 1
		}
	}

	now := svccontent.Now()
	folder := content.FolderRow{
		ID: snowflake.Next(), Pid: pid, UserID: uid, Name: name,
		Sort: sortValue, DocCount: 0, CreatedAt: &now, UpdatedAt: &now,
	}
	if icon, ok := body["icon"].(string); ok && icon != "" {
		folder.Icon = &icon
	}
	if err := content.InsertFolder(ctx, db.Values{
		"id": folder.ID, "pid": folder.Pid, "user_id": folder.UserID,
		"name": folder.Name, "icon": folder.Icon, "sort": folder.Sort,
		"doc_count": 0, "created_at": now, "updated_at": now,
	}); err != nil {
		return nil, err
	}
	return &folder, nil
}

// FolderUpdate updates an owned folder's editable fields.
func FolderUpdate(ctx context.Context, uid, id int64, body map[string]any) error {
	exists, err := content.ExistsFolder(ctx, id, uid)
	if err != nil {
		return err
	}
	if !exists {
		return ErrFolderNotFound
	}

	values := db.Values{"updated_at": svccontent.Now()}
	if _, ok := body["name"]; ok {
		values["name"] = strings.TrimSpace(ContentParamString(body, "name"))
	}
	if _, ok := body["icon"]; ok {
		values["icon"] = body["icon"]
	}
	if sortValue, ok := BodyInt(body, "sort"); ok {
		values["sort"] = sortValue
	}
	_, err = content.UpdateFolder(ctx, id, uid, values)
	return err
}

// FolderDelete cascades to all descendant folders and their documents.
func FolderDelete(ctx context.Context, uid, id int64) error {
	exists, err := content.ExistsFolder(ctx, id, uid)
	if err != nil {
		return err
	}
	if !exists {
		return ErrFolderNotFound
	}

	ids, err := collectFolderIDs(ctx, uid, id)
	if err != nil {
		return err
	}
	ids = append(ids, id)

	if _, err := content.DeleteDocumentsInFolders(ctx, uid, ids); err != nil {
		return err
	}
	_, err = content.DeleteFolders(ctx, uid, ids)
	return err
}

func collectFolderIDs(ctx context.Context, uid, pid int64) ([]int64, error) {
	rows, err := content.ListChildFolders(ctx, uid, pid)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		children, err := collectFolderIDs(ctx, uid, row.ID)
		if err != nil {
			return nil, err
		}
		ids = append(ids, children...)
	}
	return ids, nil
}

func folderMap(row *content.FolderRow) map[string]any {
	return map[string]any{
		"id": row.ID, "pid": row.Pid, "user_id": row.UserID, "name": row.Name,
		"icon": row.Icon, "sort": row.Sort, "doc_count": row.DocCount,
		"created_at": row.CreatedAt, "updated_at": row.UpdatedAt,
	}
}

// Package shared holds the row types, column whitelists, and response
// helpers used by the five handler packages under member. Business logic and
// data access live in services/member and services/member; the exported
// helpers here remain as compatibility wrappers for existing callers.
package shared

import (
	"context"
	"go.laravel.com/web"
	"madong/apps/admin/services/member"
	svcmember "madong/apps/admin/services/member"
	"madong/apps/shared"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"strconv"
	"strings"
)

// Column whitelists mirror the PHP model $fillable arrays.
var (
	MemberColumns = member.MemberColumns
	LevelColumns  = member.LevelColumns
	TagColumns    = member.TagColumns
	PointsColumns = member.PointsColumns
)

// Row types are aliases of the member DAO rows so service and controller
// packages share the same serialization behavior.
type (
	LevelRow   = member.LevelRow
	TagRow     = member.TagRow
	MemberRow  = member.MemberRow
	WebMenuRow = member.WebMenuRow
)

// IDFromPath parses a named integer route parameter (id or tagId).
func IDFromPath(r *web.Request, name string) int64 {
	raw := r.PathValue(name)
	if raw == "" || raw == "0" {
		return 0
	}

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}

	return id
}

// CurrentUserID parses the verified admin id out of the JWT claims.
func CurrentUserID(r *web.Request) (int64, bool) {
	return shared.RequestUserID(r)
}

// InsertSnowflake filters the request body against columns, mints a snowflake
// id, and inserts one row (the PHP BaseModel creating hook).
func InsertSnowflake(r *web.Request, table string, columns []string) (int64, *web.Response) {
	data, err := crud.InputFilter(r, crud.WriteOptions{Table: table, Columns: columns})
	if err != nil {
		return 0, envelope.Fail(err)
	}

	if len(data) == 0 {
		return 0, envelope.FailMsg("插入失败")
	}

	id, err := svcmember.InsertSnowflake(r.Context(), table, data)
	if err != nil {
		return 0, envelope.Fail(err)
	}

	return id, nil
}

// HardDelete walks the PHP Crud::destroy loop for tables without SoftDeletes
// (member_level, member_tag, member_points).
func HardDelete(r *web.Request, table string) *web.Response {
	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted, err := svcmember.HardDelete(r.Context(), table, ids)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", deleted)
}

// EnabledText mirrors EnabledStatus::label.
func EnabledText(value int64) string { return svcmember.EnabledText(value) }

// YesNoText mirrors YesNoStatus::label.
func YesNoText(value int64) string { return svcmember.YesNoText(value) }

// GenderText mirrors Sex::label.
func GenderText(value int64) string { return svcmember.GenderText(value) }

// MenuTypeText mirrors MenuType::label.
func MenuTypeText(value int64) string { return svcmember.MenuTypeText(value) }

// MenuTargetText mirrors MenuTarget::label.
func MenuTargetText(value int64) string { return svcmember.MenuTargetText(value) }

// MenuCategoryText mirrors MenuCategory::label.
func MenuCategoryText(value int64) string { return svcmember.MenuCategoryText(value) }

// DecorateMembers fills the appends, level, and tags relations on each row.
func DecorateMembers(ctx context.Context, rows []*MemberRow) ([]*MemberRow, error) {
	return svcmember.DecorateMembers(ctx, rows)
}

// SyncPivot replaces the right-hand IDs of one pivot row set.
func SyncPivot(ctx context.Context, table, leftColumn, rightColumn string, leftID int64, rightIDs []int64) error {
	return svcmember.SyncPivot(ctx, table, leftColumn, rightColumn, leftID, rightIDs)
}

// LoadTagMenuIDs returns the menu IDs behind a tag's permissions relation.
func LoadTagMenuIDs(ctx context.Context, tagID int64) ([]int64, error) {
	return svcmember.LoadTagMenuIDs(ctx, tagID)
}

// LoadWebMenus reads web_menu rows for the given IDs in sort order.
func LoadWebMenus(ctx context.Context, ids []int64) ([]WebMenuRow, error) {
	return svcmember.LoadWebMenus(ctx, ids)
}

// VisibleMenus implements MemberAuthService::getMenusByIds.
func VisibleMenus(ctx context.Context, ids []int64, includeEmptyCode bool) ([]WebMenuRow, error) {
	return svcmember.VisibleMenus(ctx, ids, includeEmptyCode)
}

// CodesByMemberTags implements MemberAuthService::getCodesByUserTags.
func CodesByMemberTags(ctx context.Context, memberID int64) ([]string, error) {
	return svcmember.CodesByMemberTags(ctx, memberID)
}

// FormatMenus renders web_menu rows in one of the PHP Crud list formats.
func FormatMenus(format string, rows []WebMenuRow, total int) *web.Response {
	switch strings.ToLower(format) {
	case "select":
		options := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			options = append(options, map[string]any{
				"label": row.Name,
				"value": strconv.FormatInt(row.ID, 10),
			})
		}

		return envelope.SuccessMsg("ok", options)
	case "tree":
		list := make([]crud.TreeRow, 0, len(rows))
		for _, row := range rows {
			list = append(list, crud.TreeRow{ID: row.ID, Pid: row.Pid, Name: row.Name})
		}

		return envelope.SuccessMsg("ok", crud.FormatTreeRows(list))
	case "table_tree":
		nodes := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			nodes = append(nodes, row.Map())
		}

		return envelope.SuccessMsg("ok", FormatTableTreeRows(nodes))
	default:
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			items = append(items, row.Map())
		}

		return envelope.SuccessMsg("ok", map[string]any{"items": items, "total": total})
	}
}

// FormatTableTreeRows nests full menu maps by their string id/pid fields,
// keeping children present as empty arrays on leaves like PHP Tree::getTree.
func FormatTableTreeRows(nodes []map[string]any) []map[string]any {
	buckets := make(map[string][]map[string]any, len(nodes))
	seen := make(map[string]bool, len(nodes))
	ids := make([]string, 0, len(nodes))
	pids := make([]string, 0, len(nodes))

	for _, node := range nodes {
		id := crud.ToString(node["id"])
		pid := crud.ToString(node["pid"])
		if pid == "" {
			pid = "0"
		}
		ids = append(ids, id)
		pids = append(pids, pid)
		seen[id] = true
		buckets[pid] = append(buckets[pid], node)
	}

	roots := make([]map[string]any, 0, len(nodes))
	for i, node := range nodes {
		children := buckets[ids[i]]
		if children == nil {
			children = []map[string]any{}
		}
		node["children"] = children

		if pids[i] == "0" || !seen[pids[i]] {
			roots = append(roots, node)
		}
	}

	return roots
}

// TagExists checks a member_tag row before pivot operations.
func TagExists(ctx context.Context, tagID int64) (bool, error) {
	return svcmember.TagExists(ctx, tagID)
}

// MemberExists checks a non-deleted member row before tag/points operations.
func MemberExists(ctx context.Context, memberID int64) (bool, error) {
	return svcmember.MemberExists(ctx, memberID)
}

// ParsePair decodes one int64 field from a decoded JSON map.
func ParsePair(item map[string]any, key string) (int64, error) {
	return svcmember.ParsePair(item, key)
}

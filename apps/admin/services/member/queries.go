package member

import (
	"context"
	"errors"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/query"
	"madong/core/recycle"
)

// Table names used by the member domain.
const (
	TableMember            = "member"
	TableMemberLevel       = "member_level"
	TableMemberTag         = "member_tag"
	TableMemberPoints      = "member_points"
	TableMemberTagRelation = "member_tag_relation"
	TableMemberTagPerm     = "member_tag_permission"
	TableWebMenu           = "web_menu"
)

// ErrNotFound is returned when a single-row lookup finds no record.
var ErrNotFound = errors.New("record not found")

func translate(err error) error {
	var missing *db.NotFoundError
	if errors.As(err, &missing) {
		return ErrNotFound
	}

	return err
}

// Insert inserts one row into table.
func Insert(ctx context.Context, table string, values db.Values) error {
	return db.Table(table).Insert(ctx, values)
}

// ExistsByID reports whether a row with the given primary key exists.
func ExistsByID(ctx context.Context, table string, id int64) (bool, error) {
	return db.Table(table).WhereEq("id", id).Exists(ctx)
}

// DeleteByID captures a recycle snapshot and hard-deletes one row by id.
func DeleteByID(ctx context.Context, table string, id int64) error {
	_, err := recycle.Delete(ctx, table, []int64{id}, false, recycle.MetaFromContext(ctx))
	return err
}

// UpdateByID updates one row by primary key.
func UpdateByID(ctx context.Context, table string, id int64, values db.Values) error {
	_, err := db.Table(table).WhereEq("id", id).Update(ctx, values)
	return err
}

// FindMember returns one non-trashed member row.
func FindMember(ctx context.Context, id int64) (*MemberRow, error) {
	row, err := db.Table(TableMember).WhereNull("deleted_at").Find[MemberRow](ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// ExistsLiveMember reports whether a non-trashed member row exists.
func ExistsLiveMember(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableMember).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
}

// UpdateLiveMember updates one non-trashed member row.
func UpdateLiveMember(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table(TableMember).WhereNull("deleted_at").WhereEq("id", id).Update(ctx, values)
	return err
}

// FindLiveMembersByIDs returns non-trashed member rows for the given ids.
func FindLiveMembersByIDs(ctx context.Context, ids []int64) ([]MemberRow, error) {
	if len(ids) == 0 {
		return []MemberRow{}, nil
	}

	return db.Table(TableMember).WhereNull("deleted_at").WhereIn("id", ids).Get[MemberRow](ctx)
}

// FindPoints returns one member_points row.
func FindPoints(ctx context.Context, id int64) (*PointsRow, error) {
	row, err := db.Table(TableMemberPoints).Find[PointsRow](ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// FindLevelsByIDs returns member_level rows for the given ids.
func FindLevelsByIDs(ctx context.Context, ids []int64) ([]LevelRow, error) {
	if len(ids) == 0 {
		return []LevelRow{}, nil
	}

	return db.Table(TableMemberLevel).WhereIn("id", ids).Get[LevelRow](ctx)
}

// FindLevelForPoints picks the enabled level whose [min_points, max_points]
// contains newPoints (max_points 0 means no upper bound), highest level first.
func FindLevelForPoints(ctx context.Context, newPoints int64) (*LevelRow, error) {
	row, err := db.Table(TableMemberLevel).
		WhereEq("enabled", 1).
		WhereLe("min_points", newPoints).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereGe("max_points", newPoints).OrWhereEq("max_points", 0)
		}).
		OrderByDesc("level").
		First[LevelRow](ctx)
	if err != nil {
		return nil, translate(err)
	}
	return &row, nil
}

// FindEnabledTags returns all enabled member_tag rows in sort order.
func FindEnabledTags(ctx context.Context) ([]TagRow, error) {
	return db.Table(TableMemberTag).WhereEq("enabled", 1).OrderBy("sort").Get[TagRow](ctx)
}

// FindTagsByIDs returns member_tag rows for the given ids in sort order.
func FindTagsByIDs(ctx context.Context, ids []int64) ([]TagRow, error) {
	if len(ids) == 0 {
		return []TagRow{}, nil
	}

	return db.Table(TableMemberTag).WhereIn("id", ids).OrderBy("sort").Get[TagRow](ctx)
}

// FindEnabledTagIDs returns the enabled tag ids among ids.
func FindEnabledTagIDs(ctx context.Context, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return []int64{}, nil
	}

	return db.Table(TableMemberTag).WhereIn("id", ids).WhereEq("enabled", 1).Pluck[int64](ctx, "id")
}

// ExistsTag reports whether a member_tag row exists.
func ExistsTag(ctx context.Context, tagID int64) (bool, error) {
	return db.Table(TableMemberTag).WhereEq("id", tagID).Exists(ctx)
}

// TagLink is one row of member_tag_relation.
type TagLink struct {
	MemberID int64 `db:"member_id"`
	TagID    int64 `db:"tag_id"`
}

// FindTagLinksByMembers returns all member_tag_relation links for memberIDs.
func FindTagLinksByMembers(ctx context.Context, memberIDs []int64) ([]TagLink, error) {
	if len(memberIDs) == 0 {
		return nil, nil
	}

	return db.Table(TableMemberTagRelation).WhereIn("member_id", memberIDs).Get[TagLink](ctx)
}

// TagIDRow is one row of member_tag_relation holding a tag id.
type TagIDRow struct {
	TagID int64 `db:"tag_id"`
}

// FindTagLinksByMember returns the tag ids attached to one member.
func FindTagLinksByMember(ctx context.Context, memberID int64) ([]TagIDRow, error) {
	return db.Table(TableMemberTagRelation).WhereEq("member_id", memberID).Get[TagIDRow](ctx)
}

// FindMemberIDsByTag returns the member ids attached to one tag.
func FindMemberIDsByTag(ctx context.Context, tagID int64) ([]int64, error) {
	return db.Table(TableMemberTagRelation).WhereEq("tag_id", tagID).Pluck[int64](ctx, "member_id")
}

// FindMenuIDsByTags returns the menu ids granted by tagIDs.
func FindMenuIDsByTags(ctx context.Context, tagIDs []int64) ([]int64, error) {
	if len(tagIDs) == 0 {
		return []int64{}, nil
	}

	return db.Table(TableMemberTagPerm).WhereIn("tag_id", tagIDs).Pluck[int64](ctx, "menu_id")
}

// DeleteMemberTagRelation removes one member/tag link.
func DeleteMemberTagRelation(ctx context.Context, memberID, tagID int64) error {
	_, err := db.Table(TableMemberTagRelation).
		WhereEq("member_id", memberID).
		WhereEq("tag_id", tagID).
		Delete(ctx)
	return err
}

// DeleteMemberTagRelations removes tag links for a set of members.
func DeleteMemberTagRelations(ctx context.Context, tagID int64, memberIDs []int64) error {
	_, err := db.Table(TableMemberTagRelation).
		WhereEq("tag_id", tagID).
		WhereIn("member_id", memberIDs).
		Delete(ctx)
	return err
}

// InsertOrIgnoreMemberTagRelations inserts member/tag pairs, ignoring dupes.
func InsertOrIgnoreMemberTagRelations(ctx context.Context, rows []db.Values) error {
	_, err := db.Table(TableMemberTagRelation).InsertOrIgnore(ctx, rows...)
	return err
}

// FindEnabledWebMenus returns all enabled web_menu rows in sort order.
func FindEnabledWebMenus(ctx context.Context) ([]WebMenuRow, error) {
	return db.Table(TableWebMenu).WhereEq("enabled", 1).OrderBy("sort").Get[WebMenuRow](ctx)
}

// FindAvailableWebMenus returns enabled web_menu rows carrying a non-empty code.
func FindAvailableWebMenus(ctx context.Context) ([]WebMenuRow, error) {
	return db.Table(TableWebMenu).
		WhereNotNull("code").
		WhereNe("code", "").
		WhereEq("enabled", 1).
		OrderBy("sort").
		Get[WebMenuRow](ctx)
}

// FindWebMenusByIDs returns web_menu rows for the given ids in sort order.
func FindWebMenusByIDs(ctx context.Context, ids []int64) ([]WebMenuRow, error) {
	if len(ids) == 0 {
		return []WebMenuRow{}, nil
	}

	return db.Table(TableWebMenu).WhereIn("id", ids).OrderBy("sort").Get[WebMenuRow](ctx)
}

// FindWebMenuIDsByIDs returns the existing ids among ids from web_menu.
func FindWebMenuIDsByIDs(ctx context.Context, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return []int64{}, nil
	}

	return db.Table(TableWebMenu).WhereIn("id", ids).Pluck[int64](ctx, "id")
}

// FindWebMenuCodes returns distinct non-empty menu codes in sort order.
func FindWebMenuCodes(ctx context.Context, menuIDs []int64) ([]string, error) {
	if len(menuIDs) == 0 {
		return []string{}, nil
	}

	return db.Table(TableWebMenu).
		WhereIn("id", menuIDs).
		WhereNotNull("code").
		WhereNe("code", "").
		OrderBy("sort").
		Pluck[string](ctx, "code")
}

// VisibleMenus implements MemberAuthService::getMenusByIds: enabled menus
// whose IDs are in ids, plus menus with an empty code when includeEmptyCode.
func VisibleMenus(ctx context.Context, ids []int64, includeEmptyCode bool) ([]WebMenuRow, error) {
	q := db.Table(TableWebMenu).WhereEq("enabled", 1)
	if includeEmptyCode {
		q = q.WhereGroup(func(q *db.Query) *db.Query {
			if len(ids) > 0 {
				q = q.WhereIn("id", ids)
			}

			return q.OrWhereRaw("code is null").OrWhereEq("code", "")
		})
	} else {
		if len(ids) == 0 {
			return []WebMenuRow{}, nil
		}
		q = q.WhereIn("id", ids)
	}

	return q.OrderBy("sort").Get[WebMenuRow](ctx)
}

// CodesByMemberTags implements MemberAuthService::getCodesByUserTags:
// non-empty menu codes from the member's enabled tags.
func CodesByMemberTags(ctx context.Context, memberID int64) ([]string, error) {
	if memberID == 0 {
		return []string{}, nil
	}

	exists, err := db.Table(TableMember).WhereNull("deleted_at").WhereEq("id", memberID).Exists(ctx)
	if err != nil || !exists {
		return []string{}, err
	}

	tagLinks, err := FindTagLinksByMember(ctx, memberID)
	if err != nil || len(tagLinks) == 0 {
		return []string{}, err
	}

	ids := make([]int64, 0, len(tagLinks))
	for _, row := range tagLinks {
		ids = append(ids, row.TagID)
	}

	enabledTags, err := FindEnabledTagIDs(ctx, ids)
	if err != nil || len(enabledTags) == 0 {
		return []string{}, err
	}

	menuIDs, err := FindMenuIDsByTags(ctx, enabledTags)
	if err != nil || len(menuIDs) == 0 {
		return []string{}, err
	}

	codes, err := FindWebMenuCodes(ctx, menuIDs)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}

	return out, nil
}

// SyncPivot replaces the right-hand IDs of one pivot row set, like Eloquent's
// belongsToMany()->sync().
func SyncPivot(ctx context.Context, table, leftColumn, rightColumn string, leftID int64, rightIDs []int64) error {
	unique := make(map[int64]bool, len(rightIDs))
	cleaned := make([]int64, 0, len(rightIDs))
	for _, id := range rightIDs {
		if id == 0 || unique[id] {
			continue
		}
		unique[id] = true
		cleaned = append(cleaned, id)
	}

	old, err := db.Table(table).WhereEq(leftColumn, leftID).Pluck[int64](ctx, rightColumn)
	if err != nil {
		return err
	}

	toDelete := make([]int64, 0, len(old))
	for _, id := range old {
		if !unique[id] {
			toDelete = append(toDelete, id)
		}
	}

	toAdd := make([]int64, 0, len(cleaned))
	for _, id := range cleaned {
		found := false
		for _, existing := range old {
			if existing == id {
				found = true
				break
			}
		}
		if !found {
			toAdd = append(toAdd, id)
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, id := range toDelete {
			if _, err := db.Table(table).WhereEq(leftColumn, leftID).WhereEq(rightColumn, id).Delete(ctx); err != nil {
				return err
			}
		}
		if len(toAdd) == 0 {
			return nil
		}

		rows := make([]db.Values, 0, len(toAdd))
		for _, id := range toAdd {
			rows = append(rows, db.Values{leftColumn: leftID, rightColumn: id})
		}

		return db.Table(table).Insert(ctx, rows...)
	})
}

// MemberSearch carries the username/nickname search terms from tag member lists.
type MemberSearch struct {
	Username     string
	Nickname     string
	LikeUsername string
	LikeNickname string
}

// ListMembersByRelation returns the paginated member list for the
// user-list-by-tag-id / user-list-exclude-tag-id endpoints.
func ListMembersByRelation(ctx context.Context, tagID int64, exclude bool, filters []query.Filter, mobile string, page, limit int) ([]MemberRow, int64, error) {
	linked, err := FindMemberIDsByTag(ctx, tagID)
	if err != nil {
		return nil, 0, err
	}

	q := db.Table(TableMember).WhereNull("deleted_at")
	if exclude {
		if len(linked) > 0 {
			q = q.WhereNotIn("id", linked)
		}
	} else {
		if len(linked) == 0 {
			return []MemberRow{}, 0, nil
		}
		q = q.WhereIn("id", linked)
	}

	q = crud.Apply(q, filters)
	if mobile != "" {
		q = q.WhereLike("phone", "%"+mobile+"%", false)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	rows, err := q.ForPage(page, limit).Get[MemberRow](ctx)
	if err != nil {
		return nil, 0, err
	}

	return rows, int64(total), nil
}

// ListMembersByTag returns the paginated member list for the
// tag/{tagId}/members and tag/{tagId}/excluded-members endpoints.
func ListMembersByTag(ctx context.Context, tagID int64, exclude bool, search MemberSearch, page, limit int) ([]MemberRow, int64, error) {
	ids, err := FindMemberIDsByTag(ctx, tagID)
	if err != nil {
		return nil, 0, err
	}
	if !exclude && len(ids) == 0 {
		return []MemberRow{}, 0, nil
	}

	q := db.Table(TableMember).WhereNull("deleted_at")
	if exclude {
		if len(ids) > 0 {
			q = q.WhereNotIn("id", ids)
		}
	} else {
		q = q.WhereIn("id", ids)
	}

	for _, field := range []string{"username", "nickname"} {
		term := ""
		switch field {
		case "username":
			term = search.Username
			if term == "" {
				term = search.LikeUsername
			}
		case "nickname":
			term = search.Nickname
			if term == "" {
				term = search.LikeNickname
			}
		}
		if term != "" {
			q = q.WhereLike(field, "%"+term+"%", false)
		}
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	rows, err := q.OrderByDesc("created_at").ForPage(page, limit).Get[MemberRow](ctx)
	if err != nil {
		return nil, 0, err
	}

	return rows, int64(total), nil
}

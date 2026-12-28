package member

import (
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/query"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// ErrRecordNotFound is returned when a single-row lookup finds no record.
var ErrRecordNotFound = ErrNotFound

// CRUD options and write whitelists for the member domain resources.
var (
	LevelOptions = crud.Options[LevelRow]{
		Table:   TableMemberLevel,
		Columns: LevelColumns,
		ID:      func(row *LevelRow) int64 { return row.ID },
		Name:    func(row *LevelRow) string { return row.Name },
	}
	TagOptions = crud.Options[TagRow]{
		Table:   TableMemberTag,
		Columns: TagColumns,
		ID:      func(row *TagRow) int64 { return row.ID },
		Name:    func(row *TagRow) string { return row.Name },
		Decorate: func(ctx context.Context, rows []*TagRow) ([]*TagRow, error) {
			for _, row := range rows {
				row.FillText()
			}
			return rows, nil
		},
	}
	MemberOptions = crud.Options[MemberRow]{
		Table:      TableMember,
		Columns:    MemberColumns,
		ID:         func(row *MemberRow) int64 { return row.ID },
		SoftDelete: true,
		Decorate:   DecorateMembers,
		PreQuery: func(q *db.Query, filters []query.Filter) (*db.Query, []query.Filter) {
			q = q.WhereNull("deleted_at")
			return consumeTimeFilters(q, filters)
		},
	}
	PointsOptions = crud.Options[PointsRow]{
		Table:    TableMemberPoints,
		Columns:  PointsColumns,
		ID:       func(row *PointsRow) int64 { return row.ID },
		Decorate: attachMember,
		PreQuery: func(q *db.Query, filters []query.Filter) (*db.Query, []query.Filter) {
			return consumeTimeFilters(q, filters)
		},
	}

	LevelWriteOptions  = crud.WriteOptions{Table: TableMemberLevel, Columns: LevelColumns}
	TagWriteOptions    = crud.WriteOptions{Table: TableMemberTag, Columns: TagColumns}
	MemberWriteOptions = crud.WriteOptions{Table: TableMember, Columns: MemberColumns}
	PointsWriteOptions = crud.WriteOptions{Table: TableMemberPoints, Columns: PointsColumns}
)

// InsertSnowflake mints a snowflake id and timestamps before inserting.
func InsertSnowflake(ctx context.Context, table string, data db.Values) (int64, error) {
	id := snowflake.Next()
	data["id"] = id
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = time.Now().Unix()
	}
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}
	if err := db.Table(table).Insert(ctx, data); err != nil {
		return 0, err
	}
	return id, nil
}

// HardDelete removes the given ids and returns them as strings, matching the
// PHP Crud::destroy return shape for tables without SoftDeletes.
func HardDelete(ctx context.Context, table string, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	if _, err := db.Table(table).WhereIn("id", ids).Delete(ctx); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, strconv.FormatInt(id, 10))
	}
	return out, nil
}

// MemberExists reports whether a non-trashed member row exists.
func MemberExists(ctx context.Context, id int64) (bool, error) {
	return ExistsLiveMember(ctx, id)
}

// TagExists reports whether a member_tag row exists.
func TagExists(ctx context.Context, tagID int64) (bool, error) {
	return ExistsTag(ctx, tagID)
}

// LoadTagMenuIDs returns the menu IDs attached to one tag.
func LoadTagMenuIDs(ctx context.Context, tagID int64) ([]int64, error) {
	if tagID == 0 {
		return []int64{}, nil
	}
	return db.Table(TableMemberTagPerm).WhereEq("tag_id", tagID).Pluck[int64](ctx, "menu_id")
}

// LoadWebMenus returns the web_menu rows for the given ids in sort order,
// filling the PHP text appends.
func LoadWebMenus(ctx context.Context, ids []int64) ([]WebMenuRow, error) {
	rows, err := FindWebMenusByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].FillText()
	}
	return rows, nil
}

// ParsePair decodes one int64 field from a decoded JSON map.
func ParsePair(item map[string]any, key string) (int64, error) {
	raw, ok := item[key]
	if !ok || raw == nil {
		return 0, errors.New("参数错误: " + key)
	}
	switch v := raw.(type) {
	case float64:
		return int64(v), nil
	case json.Number:
		return v.Int64()
	case int64:
		return v, nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	default:
		return 0, errors.New("参数错误: " + key)
	}
}

// DecorateMembers fills the appends, level and tags relations on each row.
func DecorateMembers(ctx context.Context, rows []*MemberRow) ([]*MemberRow, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]int64, 0, len(rows))
	levelIDs := []int64{}
	for _, row := range rows {
		ids = append(ids, row.ID)
		if row.LevelID != 0 {
			levelIDs = append(levelIDs, row.LevelID)
		}
	}

	levels, err := FindLevelsByIDs(ctx, levelIDs)
	if err != nil {
		return nil, err
	}
	levelByID := make(map[int64]*LevelRow, len(levels))
	for i := range levels {
		levelByID[levels[i].ID] = &levels[i]
	}

	links, err := FindTagLinksByMembers(ctx, ids)
	if err != nil {
		return nil, err
	}
	tagIDs := make([]int64, 0, len(links))
	for _, link := range links {
		tagIDs = append(tagIDs, link.TagID)
	}
	tags, err := FindTagsByIDs(ctx, tagIDs)
	if err != nil {
		return nil, err
	}
	tagByID := make(map[int64]*TagRow, len(tags))
	for i := range tags {
		tags[i].FillText()
		tagByID[tags[i].ID] = &tags[i]
	}

	for _, row := range rows {
		row.FillText()
		row.Level = levelByID[row.LevelID]
		row.Tags = []*TagRow{}
	}
	for _, link := range links {
		if tag := tagByID[link.TagID]; tag != nil {
			for _, row := range rows {
				if row.ID == link.MemberID {
					row.Tags = append(row.Tags, tag)
				}
			}
		}
	}
	return rows, nil
}

// attachMember fills the member relation on each points row.
func attachMember(ctx context.Context, rows []*PointsRow) ([]*PointsRow, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.MemberID != 0 {
			ids = append(ids, row.MemberID)
		}
	}
	members, err := FindLiveMembersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*MemberRow, len(members))
	for i := range members {
		members[i].FillText()
		byID[members[i].ID] = &members[i]
	}
	for _, row := range rows {
		row.Member = byID[row.MemberID]
	}
	return rows, nil
}

// consumeTimeFilters strips the PHP start_time/end_time virtual filters and
// applies them to the builder as strict bounds.
func consumeTimeFilters(q *db.Query, filters []query.Filter) (*db.Query, []query.Filter) {
	rest := make([]query.Filter, 0, len(filters))
	for _, f := range filters {
		switch f.Field {
		case "start_time":
			if value, ok := parseTimeValue(f.Value); ok {
				q = q.WhereGt("created_at", value)
			}
		case "end_time":
			if value, ok := parseTimeValue(f.Value); ok {
				q = q.WhereLt("created_at", value)
			}
		default:
			rest = append(rest, f)
		}
	}
	return q, rest
}

func parseTimeValue(value any) (int64, bool) {
	switch v := value.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case string:
		if v == "" {
			return 0, false
		}
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			return parsed, true
		}
		for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02"} {
			if t, e := time.ParseInLocation(layout, v, time.Local); e == nil {
				return t.Unix(), true
			}
		}
	}
	return 0, false
}

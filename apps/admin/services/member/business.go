package member

import (
	"context"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"madong/core/foundation/query"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
	"time"
)

// PointType values from app\enum\member\PointType.
const (
	TypeIncrease int64 = 1
	TypeDecrease int64 = 2
	TypeAdjust   int64 = 3
)

// Permissions returns all enabled web_menu rows in sort order.
func Permissions(ctx context.Context) ([]WebMenuRow, error) {
	rows, err := FindEnabledWebMenus(ctx)
	if err != nil {
		return nil, err
	}

	for i := range rows {
		rows[i].FillText()
	}

	return rows, nil
}

// PermissionsByTag returns the menus granted by the member's enabled tags
// plus public (empty-code) menus.
func PermissionsByTag(ctx context.Context, memberID int64) ([]WebMenuRow, error) {
	exists, err := MemberExists(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return []WebMenuRow{}, nil
	}

	tagLinks, err := FindTagLinksByMember(ctx, memberID)
	if err != nil {
		return nil, err
	}

	tagIDs := make([]int64, 0, len(tagLinks))
	for _, row := range tagLinks {
		tagIDs = append(tagIDs, row.TagID)
	}

	menuIDs := []int64{}
	if len(tagIDs) > 0 {
		enabledTags, err := FindEnabledTagIDs(ctx, tagIDs)
		if err != nil {
			return nil, err
		}
		if len(enabledTags) > 0 {
			menuIDs, err = FindMenuIDsByTags(ctx, enabledTags)
			if err != nil {
				return nil, err
			}
		}
	}

	return VisibleMenus(ctx, menuIDs, true)
}

// TagMenuIDs returns the enabled menus attached to the tag plus public
// (empty-code) menus as an id slice.
func TagMenuIDs(ctx context.Context, tagID int64) ([]int64, error) {
	exists, err := TagExists(ctx, tagID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return []int64{}, nil
	}

	menuIDs, err := LoadTagMenuIDs(ctx, tagID)
	if err != nil {
		return nil, err
	}

	rows, err := VisibleMenus(ctx, menuIDs, true)
	if err != nil {
		return nil, err
	}

	out := make([]int64, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ID)
	}

	return out, nil
}

// SaveTagMenuRelation replaces the menus attached to one tag.
func SaveTagMenuRelation(ctx context.Context, tagID int64, menuIDs []int64) error {
	exists, err := TagExists(ctx, tagID)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("会员标签不存在")
	}

	return SyncPivot(ctx, TableMemberTagPerm, "tag_id", "menu_id", tagID, menuIDs)
}

// SaveUserTag inserts {member_id, tag_id} pairs, ignoring duplicates.
func SaveUserTag(ctx context.Context, pairs []map[string]any) error {
	seen := make(map[string]bool, len(pairs))
	rows := make([]db.Values, 0, len(pairs))
	for _, item := range pairs {
		memberID, err := ParsePair(item, "member_id")
		if err != nil {
			return err
		}
		tagID, err := ParsePair(item, "tag_id")
		if err != nil {
			return err
		}

		key := strconv.FormatInt(memberID, 10) + ":" + strconv.FormatInt(tagID, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		rows = append(rows, db.Values{"member_id": memberID, "tag_id": tagID})
	}

	if len(rows) == 0 {
		return errors.New("数据不能为空")
	}

	return InsertOrIgnoreMemberTagRelations(ctx, rows)
}

// RemoveUserTag removes {member_id, tag_id} pairs in one transaction.
func RemoveUserTag(ctx context.Context, pairs []map[string]any) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, item := range pairs {
			memberID, err := ParsePair(item, "member_id")
			if err != nil {
				return err
			}
			tagID, err := ParsePair(item, "tag_id")
			if err != nil {
				return err
			}

			if err := DeleteMemberTagRelation(ctx, memberID, tagID); err != nil {
				return err
			}
		}

		return nil
	})
}

// MemberListByTag returns the paginated member list for the auth tag endpoints.
func MemberListByTag(ctx context.Context, tagID int64, exclude bool, filters []query.Filter, mobile string, page, limit int) ([]*MemberRow, int64, error) {
	rows, total, err := ListMembersByRelation(ctx, tagID, exclude, filters, mobile, page, limit)
	if err != nil {
		return nil, 0, err
	}

	pointers := make([]*MemberRow, len(rows))
	for i := range rows {
		pointers[i] = &rows[i]
	}

	pointers, err = DecorateMembers(ctx, pointers)
	if err != nil {
		return nil, 0, err
	}

	return pointers, total, nil
}

// TagMemberList returns the paginated member list for the tag member endpoints.
func TagMemberList(ctx context.Context, tagID int64, exclude bool, search MemberSearch, page, limit int) ([]*MemberRow, int64, error) {
	exists, err := TagExists(ctx, tagID)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, errors.New("标签不存在")
	}

	rows, total, err := ListMembersByTag(ctx, tagID, exclude, search, page, limit)
	if err != nil {
		return nil, 0, err
	}

	pointers := make([]*MemberRow, len(rows))
	for i := range rows {
		pointers[i] = &rows[i]
	}

	pointers, err = DecorateMembers(ctx, pointers)
	if err != nil {
		return nil, 0, err
	}

	return pointers, total, nil
}

// BatchAssign assigns or removes members for one tag.
func BatchAssign(ctx context.Context, tagID int64, memberIDs []int64, action string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if action == "remove" {
			return DeleteMemberTagRelations(ctx, tagID, memberIDs)
		}

		rows := make([]db.Values, 0, len(memberIDs))
		for _, memberID := range memberIDs {
			rows = append(rows, db.Values{"member_id": memberID, "tag_id": tagID})
		}

		return InsertOrIgnoreMemberTagRelations(ctx, rows)
	})
}

// AssignPermissions validates every menu_id against web_menu before syncing
// member_tag_permission.
func AssignPermissions(ctx context.Context, tagID int64, menuIDs []int64) error {
	exists, err := TagExists(ctx, tagID)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("标签不存在")
	}

	if len(menuIDs) > 0 {
		valid, err := FindWebMenuIDsByIDs(ctx, menuIDs)
		if err != nil {
			return err
		}
		validSet := make(map[int64]bool, len(valid))
		for _, id := range valid {
			validSet[id] = true
		}

		invalid := make([]string, 0)
		for _, id := range menuIDs {
			if !validSet[id] {
				invalid = append(invalid, strconv.FormatInt(id, 10))
			}
		}
		if len(invalid) > 0 {
			return errors.New("以下菜单ID不存在: " + strings.Join(invalid, ", "))
		}
	}

	return SyncPivot(ctx, TableMemberTagPerm, "tag_id", "menu_id", tagID, menuIDs)
}

// GetAllWithPermissions returns enabled tags with their permissions attached.
func GetAllWithPermissions(ctx context.Context) ([]*TagRow, error) {
	rows, err := FindEnabledTags(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]*TagRow, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		row.FillText()

		ids, err := LoadTagMenuIDs(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		menus, err := LoadWebMenus(ctx, ids)
		if err != nil {
			return nil, err
		}
		row.Permissions = make([]*WebMenuRow, 0, len(menus))
		for j := range menus {
			row.Permissions = append(row.Permissions, &menus[j])
		}

		out = append(out, row)
	}

	return out, nil
}

// GetAvailablePermissions returns enabled web_menu rows carrying a non-empty
// code in the frontend permission option shape.
func GetAvailablePermissions(ctx context.Context) ([]map[string]any, error) {
	rows, err := FindAvailableWebMenus(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":            strconv.FormatInt(row.ID, 10),
			"code":          row.Code,
			"name":          row.Name,
			"url":           row.URL,
			"category":      row.Category,
			"type_text":     MenuTypeText(row.Type),
			"target_text":   MenuTargetText(row.Target),
			"is_show_text":  YesNoText(row.IsShow),
			"enabled_text":  EnabledText(row.Enabled),
			"category_text": MenuCategoryText(row.Category),
		})
	}

	return out, nil
}

// UserShow returns one non-trashed member with its relations.
func UserShow(ctx context.Context, id int64) (*MemberRow, error) {
	row, err := FindMember(ctx, id)
	if err != nil {
		return nil, err
	}

	rows, err := DecorateMembers(ctx, []*MemberRow{row})
	if err != nil {
		return nil, err
	}

	return rows[0], nil
}

// UserStore inserts a filtered member row with a snowflake id.
func UserStore(ctx context.Context, data db.Values) (int64, error) {
	return InsertSnowflake(ctx, TableMember, data)
}

// UserUpdate applies values to one member row.
func UserUpdate(ctx context.Context, id int64, data db.Values) error {
	delete(data, "id")
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	return UpdateByID(ctx, TableMember, id, data)
}

// ResetPassword hashes and stores a new password on a non-trashed member.
func ResetPassword(ctx context.Context, id int64, text string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(text), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return UpdateLiveMember(ctx, id, db.Values{
		"password":   string(hash),
		"updated_at": time.Now().Unix(),
	})
}

// AssignTags replaces the member's complete tag set.
func AssignTags(ctx context.Context, id int64, tagIDs []int64) error {
	exists, err := MemberExists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("会员不存在")
	}

	if err := SyncPivot(ctx, TableMemberTagRelation, "member_id", "tag_id", id, tagIDs); err != nil {
		return fmt.Errorf("标签分配失败: %w", err)
	}

	return nil
}

// PointsShow returns one points log row with its member relation.
func PointsShow(ctx context.Context, id int64) (*PointsRow, error) {
	row, err := FindPoints(ctx, id)
	if err != nil {
		return nil, err
	}

	rows, err := attachMember(ctx, []*PointsRow{row})
	if err != nil {
		return nil, err
	}

	return rows[0], nil
}

// Apply performs one points change: member.points update, member_points log
// insert, and level recalculation (the PHP PointsChangedEvent listener).
func Apply(ctx context.Context, memberID, points, pointType int64, source, remark, operator string) error {
	return apply(ctx, memberID, points, pointType, source, remark, operator, func(old int64) (int64, error) {
		switch pointType {
		case TypeIncrease:
			return old + points, nil
		case TypeDecrease:
			if old < points {
				return 0, errors.New("积分不足")
			}
			return old - points, nil
		case TypeAdjust:
			return points, nil
		default:
			return 0, errors.New("无效的积分类型")
		}
	})
}

// Adjust applies a signed delta to a member's points (MemberService::
// adjustPoints), recording an ADJUST log with the resulting balance.
func Adjust(ctx context.Context, memberID, delta int64, remark string) error {
	return apply(ctx, memberID, delta, TypeAdjust, "admin", remark, "", func(old int64) (int64, error) {
		if delta < 0 && old < -delta {
			return 0, errors.New("会员积分不足")
		}

		return old + delta, nil
	})
}

func apply(ctx context.Context, memberID, points, pointType int64, source, remark, operator string, compute func(old int64) (int64, error)) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		member, err := FindMember(ctx, memberID)
		if err != nil {
			if errors.Is(err, ErrRecordNotFound) {
				return errors.New("会员不存在")
			}

			return err
		}

		newPoints, err := compute(member.Points)
		if err != nil {
			return err
		}
		if newPoints < 0 {
			return errors.New("积分不能小于0")
		}

		now := time.Now().Unix()
		if err := UpdateByID(ctx, TableMember, memberID, db.Values{
			"points":     newPoints,
			"updated_at": now,
		}); err != nil {
			return err
		}

		values := db.Values{
			"id":         snowflake.Next(),
			"member_id":  memberID,
			"points":     points,
			"balance":    newPoints,
			"type":       pointType,
			"source":     source,
			"remark":     remark,
			"created_at": now,
			"updated_at": now,
		}
		if operator != "" {
			values["operator"] = operator
		}
		if err := Insert(ctx, TableMemberPoints, values); err != nil {
			return err
		}

		return updateMemberLevel(ctx, memberID, member.LevelID, newPoints)
	})
}

// updateMemberLevel mirrors PointsChangedListener::updateMemberLevel.
func updateMemberLevel(ctx context.Context, memberID, oldLevelID, newPoints int64) error {
	level, err := FindLevelForPoints(ctx, newPoints)
	if err != nil {
		if errors.Is(err, ErrRecordNotFound) {
			return nil
		}

		return err
	}

	if level.ID == oldLevelID {
		return nil
	}

	return UpdateByID(ctx, TableMember, memberID, db.Values{
		"level_id":   level.ID,
		"updated_at": time.Now().Unix(),
	})
}

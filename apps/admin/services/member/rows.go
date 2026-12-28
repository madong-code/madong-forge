// Package member holds data access for the member tables and their pivot
// relations. Row types here mirror the PHP model $fillable and $casts arrays.
package member

import (
	"bytes"
	"encoding/json"
	"madong/core/crud"
	"strconv"
	"time"
)

// Column whitelists mirror the PHP model $fillable arrays.
var (
	MemberColumns = []string{
		"id", "username", "email", "phone", "password", "nickname", "avatar",
		"level_id", "points", "balance", "gender", "birthday", "last_login_time",
		"last_active_time", "last_login_ip", "login_count", "enabled",
		"created_at", "updated_at", "deleted_at", "bio",
	}
	LevelColumns = []string{
		"id", "name", "level", "min_points", "max_points", "discount",
		"icon", "color", "description", "enabled", "created_at", "updated_at",
	}
	TagColumns = []string{
		"id", "name", "color", "description", "sort", "enabled",
		"created_at", "updated_at",
	}
	PointsColumns = []string{
		"id", "member_id", "points", "balance", "type", "source", "remark",
		"operator", "order_id", "created_at", "updated_at",
	}
)

// LevelRow is one row of member_level.
type LevelRow struct {
	ID          int64   `db:"id" json:"id"`
	Name        string  `db:"name" json:"name"`
	Level       int64   `db:"level" json:"level"`
	MinPoints   int64   `db:"min_points" json:"min_points"`
	MaxPoints   int64   `db:"max_points" json:"max_points"`
	Discount    string  `db:"discount" json:"discount"`
	Icon        *string `db:"icon" json:"icon"`
	Color       *string `db:"color" json:"color"`
	Description *string `db:"description" json:"description"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
}

// MarshalJSON forces the PHP cast of id to string.
func (row LevelRow) MarshalJSON() ([]byte, error) {
	type alias LevelRow

	return crud.StringifyJSON(alias(row), "id")
}

// TagRow is one row of member_tag with the PHP enabled_text append and the
// optional permissions relation.
type TagRow struct {
	ID          int64         `db:"id" json:"id"`
	Name        string        `db:"name" json:"name"`
	Color       *string       `db:"color" json:"color"`
	Description *string       `db:"description" json:"description"`
	Sort        int64         `db:"sort" json:"sort"`
	Enabled     int64         `db:"enabled" json:"enabled"`
	CreatedAt   *int64        `db:"created_at" json:"created_at"`
	UpdatedAt   *int64        `db:"updated_at" json:"updated_at"`
	EnabledText string        `db:"-" json:"enabled_text"`
	Permissions []*WebMenuRow `db:"-" json:"permissions,omitempty"`
}

// MarshalJSON forces the PHP cast of id to string.
func (row TagRow) MarshalJSON() ([]byte, error) {
	type alias TagRow

	return crud.StringifyJSON(alias(row), "id")
}

// FillText fills the PHP enabled_text append.
func (row *TagRow) FillText() {
	row.EnabledText = EnabledText(row.Enabled)
}

// MemberRow is one row of member: password is hidden, id/level_id are cast to
// strings, birthday is rendered as an ISO-8601 string, and gender_text,
// enabled_text, level and tags mirror the PHP model appends and relations.
type MemberRow struct {
	ID             int64   `db:"id" json:"id"`
	Username       string  `db:"username" json:"username"`
	Email          *string `db:"email" json:"email"`
	Phone          *string `db:"phone" json:"phone"`
	Password       string  `db:"password" json:"-"`
	Nickname       *string `db:"nickname" json:"nickname"`
	Avatar         *string `db:"avatar" json:"avatar"`
	LevelID        int64   `db:"level_id" json:"level_id"`
	Points         int64   `db:"points" json:"points"`
	Balance        string  `db:"balance" json:"balance"`
	Gender         int64   `db:"gender" json:"gender"`
	BirthdayRaw    *int64  `db:"birthday" json:"-"`
	LastLoginTime  *int64  `db:"last_login_time" json:"last_login_time"`
	LastActiveTime *int64  `db:"last_active_time" json:"last_active_time"`
	LastLoginIP    *string `db:"last_login_ip" json:"last_login_ip"`
	LoginCount     int64   `db:"login_count" json:"login_count"`
	Enabled        int64   `db:"enabled" json:"enabled"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
	Bio            *string `db:"bio" json:"bio"`

	GenderText  string    `db:"-" json:"gender_text"`
	EnabledText string    `db:"-" json:"enabled_text"`
	Birthday    *string   `db:"-" json:"birthday"`
	Level       *LevelRow `db:"-" json:"level"`
	Tags        []*TagRow `db:"-" json:"tags"`
}

// MarshalJSON forces the PHP string casts on id and level_id.
func (row MemberRow) MarshalJSON() ([]byte, error) {
	type alias MemberRow

	return crud.StringifyJSON(alias(row), "id", "level_id")
}

// DisplayName is the PHP MemberController::formatSelect label: nickname
// falling back to the id.
func (row *MemberRow) DisplayName() string {
	if row.Nickname != nil && *row.Nickname != "" {
		return *row.Nickname
	}

	return strconv.FormatInt(row.ID, 10)
}

// FillText fills the PHP appends on one member row.
func (row *MemberRow) FillText() {
	row.GenderText = GenderText(row.Gender)
	row.EnabledText = EnabledText(row.Enabled)
	if row.BirthdayRaw != nil && *row.BirthdayRaw != 0 {
		iso := time.Unix(*row.BirthdayRaw, 0).UTC().Format("2006-01-02T15:04:05+00:00")
		row.Birthday = &iso
	}
	row.Tags = []*TagRow{}
}

// WebMenuRow is one row of web_menu (app\model\web\Menu), the menu table
// behind member tag permissions and member-side menus.
type WebMenuRow struct {
	ID           int64   `db:"id" json:"id"`
	Pid          int64   `db:"pid" json:"pid"`
	App          string  `db:"app" json:"app"`
	Category     int64   `db:"category" json:"category"`
	Source       string  `db:"source" json:"source"`
	Code         *string `db:"code" json:"code"`
	IsPublic     int64   `db:"is_public" json:"is_public"`
	IsNoAuth     int64   `db:"is_no_auth" json:"is_no_auth"`
	Name         string  `db:"name" json:"name"`
	URL          *string `db:"url" json:"url"`
	Icon         *string `db:"icon" json:"icon"`
	Level        int64   `db:"level" json:"level"`
	Type         int64   `db:"type" json:"type"`
	Sort         int64   `db:"sort" json:"sort"`
	Target       int64   `db:"target" json:"target"`
	Extra        *string `db:"extra" json:"extra"`
	IsShow       int64   `db:"is_show" json:"is_show"`
	Enabled      int64   `db:"enabled" json:"enabled"`
	CreatedAt    *int64  `db:"created_at" json:"created_at"`
	UpdatedAt    *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt    *int64  `db:"deleted_at" json:"deleted_at"`
	TypeText     string  `db:"-" json:"type_text"`
	TargetText   string  `db:"-" json:"target_text"`
	IsShowText   string  `db:"-" json:"is_show_text"`
	EnabledText  string  `db:"-" json:"enabled_text"`
	CategoryText string  `db:"-" json:"category_text"`
}

// MarshalJSON forces the PHP string casts on id and pid.
func (row WebMenuRow) MarshalJSON() ([]byte, error) {
	type alias WebMenuRow

	return crud.StringifyJSON(alias(row), "id", "pid")
}

// FillText fills the PHP enum text appends on one menu row.
func (row *WebMenuRow) FillText() {
	row.TypeText = MenuTypeText(row.Type)
	row.TargetText = MenuTargetText(row.Target)
	row.IsShowText = YesNoText(row.IsShow)
	row.EnabledText = EnabledText(row.Enabled)
	row.CategoryText = MenuCategoryText(row.Category)
}

// Map renders the row as a JSON-shaped map with the PHP string casts and
// appends applied, for the tree/table-tree formatters.
func (row WebMenuRow) Map() map[string]any {
	raw, err := json.Marshal(row)
	if err != nil {
		return map[string]any{}
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	var mapped map[string]any
	if dec.Decode(&mapped) != nil {
		return map[string]any{}
	}

	return mapped
}

// EnabledText mirrors EnabledStatus::label.
func EnabledText(value int64) string {
	if value == 1 {
		return "启用"
	}

	return "禁用"
}

// YesNoText mirrors YesNoStatus::label.
func YesNoText(value int64) string {
	if value == 1 {
		return "是"
	}

	return "否"
}

// GenderText mirrors Sex::label.
func GenderText(value int64) string {
	switch value {
	case 1:
		return "男"
	case 2:
		return "女"
	default:
		return "未知"
	}
}

// MenuTypeText mirrors MenuType::label.
func MenuTypeText(value int64) string {
	switch value {
	case 1:
		return "目录"
	case 2:
		return "导航菜单"
	case 3:
		return "外部链接"
	case 4:
		return "单页面"
	default:
		return "未知"
	}
}

// MenuTargetText mirrors MenuTarget::label.
func MenuTargetText(value int64) string {
	switch value {
	case 1:
		return "当前窗口"
	case 2:
		return "新窗口"
	default:
		return "未知"
	}
}

// MenuCategoryText mirrors MenuCategory::label.
func MenuCategoryText(value int64) string {
	switch value {
	case 1:
		return "导航菜单"
	case 2:
		return "会员菜单"
	case 3:
		return "头部动作菜单"
	case 4:
		return "底部菜单"
	default:
		return "未知"
	}
}

// PointsRow is one row of member_points with the PHP member relation.
type PointsRow struct {
	ID        int64      `db:"id" json:"id"`
	MemberID  int64      `db:"member_id" json:"member_id"`
	Points    int64      `db:"points" json:"points"`
	Balance   *int64     `db:"balance" json:"balance"`
	Type      *int64     `db:"type" json:"type"`
	Source    *string    `db:"source" json:"source"`
	Remark    *string    `db:"remark" json:"remark"`
	Operator  *string    `db:"operator" json:"operator"`
	OrderID   *string    `db:"order_id" json:"order_id"`
	CreatedAt *int64     `db:"created_at" json:"created_at"`
	UpdatedAt *int64     `db:"updated_at" json:"updated_at"`
	Member    *MemberRow `db:"-" json:"member"`
}

// MarshalJSON forces the PHP string casts on id, member_id and order_id.
func (row PointsRow) MarshalJSON() ([]byte, error) {
	type alias PointsRow

	return crud.StringifyJSON(alias(row), "id", "member_id", "order_id")
}

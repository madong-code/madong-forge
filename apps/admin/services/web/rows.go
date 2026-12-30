// Package web holds data access for the web domain tables (web_link,
// web_menu and sys_config).
package web

import (
	"encoding/json"
	"madong/apps/shared/models"
	"madong/core/crud"
	"strconv"
	"strings"
)

// Column whitelists mirror the PHP model $fillable arrays.
var (
	LinkColumns = []string{
		"id", "name", "url", "logo", "description", "contact", "category",
		"target", "enabled", "sort", "click_count", "created_at", "updated_at", "deleted_at",
	}
	MenuColumns = []string{
		"id", "pid", "app", "category", "source", "code", "is_public", "is_no_auth",
		"name", "url", "icon", "level", "type", "sort", "target", "extra", "is_show",
		"enabled", "created_at", "updated_at", "deleted_at",
	}
)

// JSONValue carries a JSON column (web_menu.extra) so it scans from the
// database as text and serializes back as decoded JSON, like Eloquent's
// 'json' cast.
type JSONValue struct {
	raw string
}

// Scan implements sql.Scanner for JSON columns.
func (v *JSONValue) Scan(src any) error {
	switch typed := src.(type) {
	case nil:
		v.raw = ""
	case []byte:
		v.raw = string(typed)
	case string:
		v.raw = typed
	default:
		v.raw = asString(typed)
	}

	return nil
}

// MarshalJSON emits valid JSON inline, null when empty, and a JSON string
// otherwise.
func (v JSONValue) MarshalJSON() ([]byte, error) {
	trimmed := strings.TrimSpace(v.raw)
	if trimmed == "" {
		return []byte("null"), nil
	}
	if json.Valid([]byte(trimmed)) {
		return []byte(trimmed), nil
	}

	return json.Marshal(v.raw)
}

func asString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		buf, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(buf)
	}
}

// LinkRow carries the target_text/enabled_text appends the PHP Link model
// attaches to every serialization.
type LinkRow struct {
	ID          int64             `db:"id" json:"id"`
	Name        string            `db:"name" json:"name"`
	URL         string            `db:"url" json:"url"`
	Logo        *string           `db:"logo" json:"logo"`
	Description *string           `db:"description" json:"description"`
	Contact     *string           `db:"contact" json:"contact"`
	Category    *string           `db:"category" json:"category"`
	Target      *string           `db:"target" json:"target"`
	Enabled     int64             `db:"enabled" json:"enabled"`
	Sort        int64             `db:"sort" json:"sort"`
	ClickCount  int64             `db:"click_count" json:"click_count"`
	CreatedAt   *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *models.Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt   *models.Timestamp `db:"deleted_at" json:"deleted_at"`
	TargetText  string            `db:"-" json:"target_text"`
	EnabledText string            `db:"-" json:"enabled_text"`
}

// FillTexts fills the PHP enum text appends.
func (row *LinkRow) FillTexts() {
	target, _ := strconv.ParseInt(strings.TrimSpace(ptrString(row.Target)), 10, 64)
	row.TargetText = TargetLabel(target)
	row.EnabledText = EnabledLabel(row.Enabled)
}

// MarshalJSON forces the PHP 'id' => 'string' cast.
func (row *LinkRow) MarshalJSON() ([]byte, error) {
	type alias LinkRow

	return crud.StringifyJSON(alias(*row), "id")
}

// MenuRow carries the five text appends the PHP Menu model attaches to every
// serialization.
type MenuRow struct {
	ID           int64             `db:"id" json:"id"`
	Pid          *int64            `db:"pid" json:"pid"`
	App          *string           `db:"app" json:"app"`
	Category     int64             `db:"category" json:"category"`
	Source       *string           `db:"source" json:"source"`
	Code         *string           `db:"code" json:"code"`
	IsPublic     int64             `db:"is_public" json:"is_public"`
	IsNoAuth     int64             `db:"is_no_auth" json:"is_no_auth"`
	Name         string            `db:"name" json:"name"`
	URL          *string           `db:"url" json:"url"`
	Icon         *string           `db:"icon" json:"icon"`
	Level        int64             `db:"level" json:"level"`
	Type         int64             `db:"type" json:"type"`
	Sort         int64             `db:"sort" json:"sort"`
	Target       int64             `db:"target" json:"target"`
	Extra        JSONValue         `db:"extra" json:"extra"`
	IsShow       int64             `db:"is_show" json:"is_show"`
	Enabled      int64             `db:"enabled" json:"enabled"`
	CreatedAt    *models.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt    *models.Timestamp `db:"updated_at" json:"updated_at"`
	DeletedAt    *models.Timestamp `db:"deleted_at" json:"deleted_at"`
	TypeText     string            `db:"-" json:"type_text"`
	TargetText   string            `db:"-" json:"target_text"`
	IsShowText   string            `db:"-" json:"is_show_text"`
	EnabledText  string            `db:"-" json:"enabled_text"`
	CategoryText string            `db:"-" json:"category_text"`
}

// FillTexts fills the PHP enum text appends.
func (row *MenuRow) FillTexts() {
	row.TypeText = MenuTypeLabel(row.Type)
	row.TargetText = TargetLabel(row.Target)
	row.IsShowText = YesNoLabel(row.IsShow)
	row.EnabledText = EnabledLabel(row.Enabled)
	row.CategoryText = MenuCategoryLabel(row.Category)
}

// MarshalJSON forces the PHP 'id'/'pid' => 'string' casts.
func (row *MenuRow) MarshalJSON() ([]byte, error) {
	type alias MenuRow

	return crud.StringifyJSON(alias(*row), "id", "pid")
}

// Enum label maps (PHP app/enum/common and app/enum/web).
func EnabledLabel(v int64) string {
	if v == 1 {
		return "启用"
	}
	if v == 0 {
		return "禁用"
	}
	return "未知"
}

func YesNoLabel(v int64) string {
	if v == 1 {
		return "是"
	}
	if v == 0 {
		return "否"
	}
	return "未知"
}

func TargetLabel(v int64) string {
	switch v {
	case 1:
		return "当前窗口"
	case 2:
		return "新窗口"
	default:
		return "未知"
	}
}

func MenuTypeLabel(v int64) string {
	switch v {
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

func MenuCategoryLabel(v int64) string {
	switch v {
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

func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

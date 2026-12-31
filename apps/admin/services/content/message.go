// Package content holds data-access for the content-domain tables
// (message, notepad, review). It never touches web.Request/web.Response.
package content

import (
	"context"
	"go.laravel.com/db"
	"madong/core/crud"
	"madong/core/foundation/query"
	"madong/core/recycle"
	"strings"
)

const (
	TableMessageCategory           = "sys_message_category"
	TableMessageDefinition         = "sys_message_definition"
	TableMessageDefinitionTemplate = "sys_message_definition_template"
	TableMessageTemplate           = "sys_message_template"
	TableMessageSubscribe          = "sys_message_subscribe"
	TableMessage                   = "sys_message"
)

var CategoryColumns = []string{
	"id", "pid", "key", "name", "icon", "description", "sort", "level", "path",
	"is_show", "is_system", "source", "enabled", "created_at", "updated_at",
}

var DefinitionColumns = []string{
	"id", "category_id", "key", "name", "description", "default_on",
	"nav_type", "nav_value", "sort", "is_system", "source", "enabled",
	"created_at", "updated_at",
}

var TemplateColumns = []string{
	"id", "type", "key", "template_id", "title", "content_template",
	"payload_template", "button_template", "url", "uni_url", "webhook_url",
	"image", "enabled", "push_rule", "minute", "is_system", "source",
	"is_modified", "modified_by", "seed_snapshot", "created_at", "updated_at",
}

type CategoryRow struct {
	ID          int64   `db:"id" json:"id"`
	Pid         int64   `db:"pid" json:"pid"`
	Key         string  `db:"key" json:"key"`
	Name        string  `db:"name" json:"name"`
	Icon        *string `db:"icon" json:"icon"`
	Description *string `db:"description" json:"description"`
	Sort        int64   `db:"sort" json:"sort"`
	Level       int64   `db:"level" json:"level"`
	Path        string  `db:"path" json:"path"`
	IsShow      int64   `db:"is_show" json:"is_show"`
	IsSystem    int64   `db:"is_system" json:"is_system"`
	Source      string  `db:"source" json:"source"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`
}

type DefinitionRow struct {
	ID          int64   `db:"id" json:"id"`
	CategoryID  int64   `db:"category_id" json:"category_id"`
	Key         string  `db:"key" json:"key"`
	Name        string  `db:"name" json:"name"`
	Description *string `db:"description" json:"description"`
	DefaultOn   int64   `db:"default_on" json:"default_on"`
	NavType     *string `db:"nav_type" json:"nav_type"`
	NavValue    *string `db:"nav_value" json:"nav_value"`
	Sort        int64   `db:"sort" json:"sort"`
	IsSystem    int64   `db:"is_system" json:"is_system"`
	Source      string  `db:"source" json:"source"`
	Enabled     int64   `db:"enabled" json:"enabled"`
	CreatedAt   *int64  `db:"created_at" json:"created_at"`
	UpdatedAt   *int64  `db:"updated_at" json:"updated_at"`

	// Front-end compatibility appends (db:"-" keeps them out of SELECTs).
	IsEnabled    int64  `db:"-" json:"is_enabled"`
	CategoryName string `db:"-" json:"category_name"`
}

type DefinitionTemplateRow struct {
	ID           int64  `db:"id" json:"id"`
	DefinitionID int64  `db:"definition_id" json:"definition_id"`
	TemplateID   int64  `db:"template_id" json:"template_id"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
}

type TemplateRow struct {
	ID              int64   `db:"id" json:"id"`
	Type            string  `db:"type" json:"type"`
	Key             *string `db:"key" json:"key"`
	TemplateID      *string `db:"template_id" json:"template_id"`
	Title           *string `db:"title" json:"title"`
	ContentTemplate *string `db:"content_template" json:"content_template"`
	PayloadTemplate *string `db:"payload_template" json:"payload_template"`
	ButtonTemplate  *string `db:"button_template" json:"button_template"`
	URL             *string `db:"url" json:"url"`
	UniURL          *string `db:"uni_url" json:"uni_url"`
	WebhookURL      *string `db:"webhook_url" json:"webhook_url"`
	Image           *string `db:"image" json:"image"`
	Enabled         int64   `db:"enabled" json:"enabled"`
	PushRule        int64   `db:"push_rule" json:"push_rule"`
	Minute          int64   `db:"minute" json:"minute"`
	IsSystem        int64   `db:"is_system" json:"is_system"`
	Source          string  `db:"source" json:"source"`
	IsModified      int64   `db:"is_modified" json:"is_modified"`
	ModifiedBy      *int64  `db:"modified_by" json:"modified_by"`
	SeedSnapshot    *string `db:"seed_snapshot" json:"seed_snapshot"`
	CreatedAt       *int64  `db:"created_at" json:"created_at"`
	UpdatedAt       *int64  `db:"updated_at" json:"updated_at"`
}

type SubscribeRow struct {
	ID           int64  `db:"id" json:"id"`
	UserID       int64  `db:"user_id" json:"user_id"`
	DefinitionID int64  `db:"definition_id" json:"definition_id"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
}

type SubscribeDefinitionRow struct {
	ID           int64   `db:"id"`
	CategoryID   int64   `db:"category_id"`
	Key          string  `db:"key"`
	Name         string  `db:"name"`
	Description  *string `db:"description"`
	CategoryKey  string  `db:"category_key"`
	CategoryName string  `db:"category_name"`
}

type TemplatePreferenceRow struct {
	Type            string  `db:"type"`
	ContentTemplate *string `db:"content_template"`
}

type NotifyRow struct {
	ID           int64   `db:"id" json:"id"`
	DefinitionID *int64  `db:"definition_id" json:"definition_id"`
	CategoryID   *int64  `db:"category_id" json:"category_id"`
	Title        string  `db:"title" json:"title"`
	Content      *string `db:"content" json:"content"`
	SenderID     *int64  `db:"sender_id" json:"sender_id"`
	ReceiverID   int64   `db:"receiver_id" json:"receiver_id"`
	Status       string  `db:"status" json:"status"`
	Priority     int64   `db:"priority" json:"priority"`
	Channel      *string `db:"channel" json:"channel"`
	RelatedID    *int64  `db:"related_id" json:"related_id"`
	RelatedType  *string `db:"related_type" json:"related_type"`
	ActionURL    *string `db:"action_url" json:"action_url"`
	ActionParams *string `db:"action_params" json:"action_params"`
	ExtraData    *string `db:"extra_data" json:"extra_data"`
	MessageUUID  *string `db:"message_uuid" json:"message_uuid"`
	ReadAt       *int64  `db:"read_at" json:"read_at"`
	CreatedAt    *int64  `db:"created_at" json:"created_at"`
	UpdatedAt    *int64  `db:"updated_at" json:"updated_at"`
	ExpiredAt    *int64  `db:"expired_at" json:"expired_at"`
}

type SenderRow struct {
	ID       int64   `db:"id" json:"id"`
	RealName *string `db:"real_name" json:"real_name"`
	UserName string  `db:"user_name" json:"user_name"`
	DeptID   *int64  `db:"dept_id" json:"dept_id"`
}

type CategoryCountRow struct {
	CategoryID int64 `db:"category_id" json:"category_id"`
	Cnt        int   `db:"cnt" json:"cnt"`
}

// --- categories ---

func FindCategory(ctx context.Context, id int64) (*CategoryRow, error) {
	row, err := db.Table(TableMessageCategory).WhereEq("id", id).First[CategoryRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func InsertCategory(ctx context.Context, values db.Values) error {
	return db.Table(TableMessageCategory).Insert(ctx, values)
}

func UpdateCategory(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableMessageCategory).WhereEq("id", id).Update(ctx, values)
}

func DeleteCategory(ctx context.Context, id int64) (int64, error) {
	if err := recycle.Capture(ctx, TableMessageCategory, []int64{id}, recycle.MetaFromContext(ctx)); err != nil {
		return 0, err
	}
	return db.Table(TableMessageCategory).WhereEq("id", id).Delete(ctx)
}

func CountCategoryChildren(ctx context.Context, pid int64) (int, error) {
	return db.Table(TableMessageCategory).WhereEq("pid", pid).Count(ctx)
}

func CountDefinitionsByCategory(ctx context.Context, categoryID int64) (int, error) {
	return db.Table(TableMessageDefinition).WhereEq("category_id", categoryID).Count(ctx)
}

func ListRootEnabledCategories(ctx context.Context) ([]CategoryRow, error) {
	return db.Table(TableMessageCategory).
		WhereEq("enabled", 1).WhereEq("pid", 0).
		OrderBy("sort").OrderBy("id").
		Get[CategoryRow](ctx)
}

func ListEnabledDefinitions(ctx context.Context, categoryID int64) ([]DefinitionRow, error) {
	return db.Table(TableMessageDefinition).
		WhereEq("category_id", categoryID).WhereEq("enabled", 1).
		OrderBy("sort").OrderBy("id").
		Get[DefinitionRow](ctx)
}

// --- definitions ---

func ExistsDefinition(ctx context.Context, id int64) (bool, error) {
	return db.Table(TableMessageDefinition).WhereEq("id", id).Exists(ctx)
}

func InsertDefinition(ctx context.Context, values db.Values) error {
	return db.Table(TableMessageDefinition).Insert(ctx, values)
}

// UpdateDefinition updates one sys_message_definition row by id.
func UpdateDefinition(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableMessageDefinition).WhereEq("id", id).Update(ctx, values)
}

func DeleteDefinition(ctx context.Context, id int64) (int64, error) {
	if err := recycle.Capture(ctx, TableMessageDefinition, []int64{id}, recycle.MetaFromContext(ctx)); err != nil {
		return 0, err
	}
	return db.Table(TableMessageDefinition).WhereEq("id", id).Delete(ctx)
}

func FindDefinition(ctx context.Context, id int64) (*DefinitionRow, error) {
	row, err := db.Table(TableMessageDefinition).WhereEq("id", id).First[DefinitionRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func ListDefinitionTemplates(ctx context.Context, definitionID int64) ([]DefinitionTemplateRow, error) {
	return db.Table(TableMessageDefinitionTemplate).
		WhereEq("definition_id", definitionID).
		Get[DefinitionTemplateRow](ctx)
}

func DeleteDefinitionTemplatesByDefinition(ctx context.Context, definitionID int64) (int64, error) {
	return db.Table(TableMessageDefinitionTemplate).
		WhereEq("definition_id", definitionID).Delete(ctx)
}

func DeleteDefinitionTemplatesByDefinitions(ctx context.Context, ids []int64) (int64, error) {
	return db.Table(TableMessageDefinitionTemplate).WhereIn("definition_id", ids).Delete(ctx)
}

func InsertDefinitionTemplate(ctx context.Context, values db.Values) error {
	return db.Table(TableMessageDefinitionTemplate).Insert(ctx, values)
}

func DefinitionTemplateExists(ctx context.Context, definitionID, templateID int64) (bool, error) {
	return db.Table(TableMessageDefinitionTemplate).
		WhereEq("definition_id", definitionID).WhereEq("template_id", templateID).Exists(ctx)
}

func CountDefinitionTemplatesByTemplate(ctx context.Context, ids []int64) (int, error) {
	return db.Table(TableMessageDefinitionTemplate).WhereIn("template_id", ids).Count(ctx)
}

// --- templates ---

func InsertTemplate(ctx context.Context, values db.Values) error {
	return db.Table(TableMessageTemplate).Insert(ctx, values)
}

func FindTemplate(ctx context.Context, id int64) (*TemplateRow, error) {
	row, err := db.Table(TableMessageTemplate).WhereEq("id", id).First[TemplateRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func UpdateTemplate(ctx context.Context, id int64, values db.Values) (int64, error) {
	return db.Table(TableMessageTemplate).WhereEq("id", id).Update(ctx, values)
}

func ListTemplatesByIDs(ctx context.Context, ids []int64) ([]TemplateRow, error) {
	return db.Table(TableMessageTemplate).WhereIn("id", ids).Get[TemplateRow](ctx)
}

func DeleteTemplates(ctx context.Context, ids []int64) (int64, error) {
	if err := recycle.Capture(ctx, TableMessageTemplate, ids, recycle.MetaFromContext(ctx)); err != nil {
		return 0, err
	}
	return db.Table(TableMessageTemplate).WhereIn("id", ids).Delete(ctx)
}

func ListRegisteredTemplates(ctx context.Context) ([]TemplateRow, error) {
	return db.Table(TableMessageTemplate).
		WhereEq("enabled", 1).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("source").OrWhereNe("source", "user")
		}).
		OrderBy("source").OrderBy("type").OrderBy("id").
		Get[TemplateRow](ctx)
}

// FindEnabledDefinitionByKey returns the enabled message definition with key,
// or nil when none exists.
func FindEnabledDefinitionByKey(ctx context.Context, key string) (*DefinitionRow, error) {
	row, err := db.Table(TableMessageDefinition).
		WhereEq("key", key).WhereEq("enabled", 1).
		OrderBy("id").First[DefinitionRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindDefinitionByCategoryAndKey returns the definition key within a category
// regardless of its enabled flag, or nil when none exists.
func FindDefinitionByCategoryAndKey(ctx context.Context, categoryID int64, key string) (*DefinitionRow, error) {
	row, err := db.Table(TableMessageDefinition).
		WhereEq("category_id", categoryID).WhereEq("key", key).
		OrderBy("id").First[DefinitionRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindCategoryByKey returns the message category with key, or nil.
func FindCategoryByKey(ctx context.Context, key string) (*CategoryRow, error) {
	row, err := db.Table(TableMessageCategory).
		WhereEq("key", key).OrderBy("id").First[CategoryRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindCategoryByName resolves a category by its display name (the shared
// front-end form takes a free-text category_id, so key/name fallbacks keep
// that input usable).
func FindCategoryByName(ctx context.Context, name string) (*CategoryRow, error) {
	row, err := db.Table(TableMessageCategory).
		WhereEq("name", name).OrderBy("id").First[CategoryRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// ListEnabledTemplatesByType returns enabled templates of one channel in id
// order.
func ListEnabledTemplatesByType(ctx context.Context, templateType string) ([]TemplateRow, error) {
	return db.Table(TableMessageTemplate).
		WhereEq("type", templateType).WhereEq("enabled", 1).
		OrderBy("id").Get[TemplateRow](ctx)
}

// ListEnabledTemplatesByTypeKey returns enabled templates of one channel,
// optionally narrowed to one key (all keys when key is empty).
func ListEnabledTemplatesByTypeKey(ctx context.Context, templateType, key string) ([]TemplateRow, error) {
	q := db.Table(TableMessageTemplate).
		WhereEq("type", templateType).WhereEq("enabled", 1)
	if key != "" {
		q = q.WhereEq("key", key)
	}
	return q.OrderBy("id").Get[TemplateRow](ctx)
}

// FindEnabledTemplateByTypeKey returns one enabled template of a channel by
// key, or nil when none exists.
func FindEnabledTemplateByTypeKey(ctx context.Context, templateType, key string) (*TemplateRow, error) {
	row, err := db.Table(TableMessageTemplate).
		WhereEq("type", templateType).WhereEq("enabled", 1).WhereEq("key", key).
		OrderBy("id").First[TemplateRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// FindFirstSystemTemplate returns the first enabled template of a channel
// flagged as system (is_system=1 or source=system) in id order, or nil.
func FindFirstSystemTemplate(ctx context.Context, templateType string) (*TemplateRow, error) {
	row, err := db.Table(TableMessageTemplate).
		WhereEq("type", templateType).WhereEq("enabled", 1).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("is_system", 1).OrWhereEq("source", "system")
		}).
		OrderBy("id").First[TemplateRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// ListEnabledTemplatesByDefinitionType returns enabled templates of one
// channel linked to a definition through sys_message_definition_template.
func ListEnabledTemplatesByDefinitionType(ctx context.Context, definitionID int64, templateType string) ([]TemplateRow, error) {
	return db.Table(TableMessageTemplate+" AS t").
		Join(TableMessageDefinitionTemplate+" AS rel", "t.id", "=", "rel.template_id").
		WhereEq("rel.definition_id", definitionID).
		WhereEq("t.type", templateType).
		WhereEq("t.enabled", 1).
		Select("t.*").
		OrderBy("t.id").
		Get[TemplateRow](ctx)
}

// ListEnabledTemplatesByDefinitionPreferred returns the enabled templates linked
// to a definition ordered by the PHP FIELD(type, system, email, sms, webhook)
// preference so the first row is the fallback content template.
func ListEnabledTemplatesByDefinitionPreferred(ctx context.Context, definitionID int64) ([]TemplateRow, error) {
	return db.Table(TableMessageTemplate+" AS t").
		Join(TableMessageDefinitionTemplate+" AS rel", "t.id", "=", "rel.template_id").
		WhereEq("rel.definition_id", definitionID).
		WhereEq("t.enabled", 1).
		Select("t.*").
		OrderByRaw("FIELD(t.type, 'system', 'email', 'sms', 'webhook')").
		OrderBy("t.id").
		Get[TemplateRow](ctx)
}

// FindPreferredTemplateForDefinition returns the definition's enabled template
// whose type ranks first in FIELD(type, system, email, sms, webhook), or nil.
func FindPreferredTemplateForDefinition(ctx context.Context, definitionID int64) (*TemplateRow, error) {
	row, err := db.Table(TableMessageTemplate+" AS t").
		Join(TableMessageDefinitionTemplate+" AS rel", "t.id", "=", "rel.template_id").
		WhereEq("rel.definition_id", definitionID).
		WhereEq("t.enabled", 1).
		Select("t.*").
		OrderByRaw("FIELD(t.type, 'system', 'email', 'sms', 'webhook')").
		OrderBy("t.id").
		First[TemplateRow](ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// InsertMessage inserts one sys_message row.
func InsertMessage(ctx context.Context, values db.Values) error {
	return db.Table(TableMessage).Insert(ctx, values)
}

func FindTemplateForPreview(ctx context.Context, key, channel, source string) (*TemplateRow, error) {
	q := db.Table(TableMessageTemplate).WhereEq("key", key).WhereEq("type", channel).WhereEq("enabled", 1)
	if source != "" {
		q = q.WhereEq("source", source)
	}
	row, err := q.First[TemplateRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func ExistsTemplate(ctx context.Context, key, templateType, source string, excludeID int64) (bool, error) {
	q := db.Table(TableMessageTemplate).WhereEq("key", key).WhereEq("type", templateType).WhereEq("source", source)
	if excludeID > 0 {
		q = q.WhereNe("id", excludeID)
	}
	return q.Exists(ctx)
}

func PageTemplatesByDefinition(ctx context.Context, defID int64, filters []query.Filter, sortField, sortOrder string, page, limit int) ([]TemplateRow, int, error) {
	q := db.Table(TableMessageTemplate+" AS t").
		Join(TableMessageDefinitionTemplate+" AS rel", "t.id", "=", "rel.template_id").
		WhereEq("rel.definition_id", defID)
	for _, filter := range filters {
		q = crud.Apply(q, []query.Filter{filter})
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	if sortField != "" {
		column := "t." + sortField
		if sortOrder == "desc" {
			q = q.OrderByDesc(column)
		} else {
			q = q.OrderBy(column)
		}
	} else {
		q = q.OrderByDesc("t.id")
	}
	rows, err := q.Select("t.*").ForPage(page, limit).Get[TemplateRow](ctx)
	return rows, total, err
}

// --- subscriptions ---

func ListUserSubscribeOptOuts(ctx context.Context, uid int64) ([]SubscribeRow, error) {
	return db.Table(TableMessageSubscribe).WhereEq("user_id", uid).Get[SubscribeRow](ctx)
}

func PageSubscribeDefinitions(ctx context.Context, keyword string, page, limit int) ([]SubscribeDefinitionRow, int, error) {
	q := db.Table(TableMessageDefinition+" AS d").
		Join(TableMessageCategory+" AS c", "d.category_id", "=", "c.id").
		WhereEq("d.enabled", 1).
		WhereEq("c.enabled", 1).
		WhereEq("c.pid", 0)
	if keyword != "" {
		q = q.WhereLike("c.name", "%"+keyword+"%", false)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Select("d.*", "c.key AS category_key", "c.name AS category_name", "c.sort AS category_sort").
		OrderBy("c.sort").OrderBy("d.sort").OrderBy("d.id").
		ForPage(page, limit).
		Get[SubscribeDefinitionRow](ctx)
	return rows, total, err
}

func ListPreferredTemplates(ctx context.Context, definitionID int64) ([]TemplatePreferenceRow, error) {
	return db.Table(TableMessageDefinitionTemplate+" AS rel").
		Join(TableMessageTemplate+" AS t", "rel.template_id", "=", "t.id").
		WhereEq("rel.definition_id", definitionID).
		WhereEq("t.enabled", 1).
		Select("t.type", "t.content_template").
		Get[TemplatePreferenceRow](ctx)
}

func DeleteSubscribe(ctx context.Context, uid, definitionID int64) (int64, error) {
	return db.Table(TableMessageSubscribe).
		WhereEq("user_id", uid).WhereEq("definition_id", definitionID).Delete(ctx)
}

func ExistsSubscribe(ctx context.Context, uid, definitionID int64) (bool, error) {
	return db.Table(TableMessageSubscribe).
		WhereEq("user_id", uid).WhereEq("definition_id", definitionID).Exists(ctx)
}

func InsertSubscribe(ctx context.Context, values db.Values) error {
	return db.Table(TableMessageSubscribe).Insert(ctx, values)
}

// --- notifications ---

type NotifyFilter struct {
	UserID       int64
	CategoryID   int64
	DefinitionID int64
	ModuleID     int64
	Status       string
	Keyword      string
	Order        string
	Page         int
	Limit        int
}

func notifyOrder(q *db.Query, order string) *db.Query {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(order)))
	if len(parts) == 0 {
		return q.OrderByDesc("created_at")
	}
	switch parts[0] {
	case "created_at", "updated_at", "id", "priority", "read_at":
		if len(parts) > 1 && parts[1] == "asc" {
			return q.OrderBy(parts[0])
		}
		return q.OrderByDesc(parts[0])
	default:
		return q.OrderByDesc("created_at")
	}
}

func PageNotify(ctx context.Context, f NotifyFilter) ([]NotifyRow, int, error) {
	q := db.Table(TableMessage).WhereEq("receiver_id", f.UserID)
	if f.CategoryID > 0 {
		q = q.WhereEq("category_id", f.CategoryID)
	}
	if f.DefinitionID > 0 {
		q = q.WhereEq("definition_id", f.DefinitionID)
	}
	if f.ModuleID > 0 {
		q = q.WhereEq("definition_id", f.ModuleID)
	}
	if f.Status == "unread" {
		q = q.WhereEq("status", "unread")
	} else if f.Status != "" {
		q = q.WhereEq("status", "read")
	}
	if keyword := strings.TrimSpace(f.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		q = q.WhereGroup(func(sub *db.Query) *db.Query {
			return sub.WhereLike("title", pattern, false).OrWhereLike("content", pattern, false)
		})
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	q = notifyOrder(q, f.Order)
	rows, err := q.ForPage(f.Page, f.Limit).Get[NotifyRow](ctx)
	return rows, total, err
}

func FindNotifyForReceiver(ctx context.Context, id, uid int64) (*NotifyRow, error) {
	row, err := db.Table(TableMessage).WhereEq("id", id).WhereEq("receiver_id", uid).First[NotifyRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func ExistsNotifyForReceiver(ctx context.Context, id, uid int64) (bool, error) {
	return db.Table(TableMessage).WhereEq("id", id).WhereEq("receiver_id", uid).Exists(ctx)
}

func UpdateNotify(ctx context.Context, id, uid int64, values db.Values) (int64, error) {
	return db.Table(TableMessage).WhereEq("id", id).WhereEq("receiver_id", uid).Update(ctx, values)
}

func UpdateUnreadNotifyForReceiver(ctx context.Context, uid int64, values db.Values) (int64, error) {
	return db.Table(TableMessage).
		WhereEq("receiver_id", uid).
		WhereEq("status", "unread").
		Update(ctx, values)
}

func UpdateUnreadNotifyByIDs(ctx context.Context, uid int64, ids []int64, values db.Values) (int64, error) {
	return db.Table(TableMessage).
		WhereEq("receiver_id", uid).
		WhereEq("status", "unread").
		WhereIn("id", ids).
		Update(ctx, values)
}

func DeleteNotify(ctx context.Context, id, uid int64) (int64, error) {
	return db.Table(TableMessage).
		WhereEq("id", id).
		WhereEq("receiver_id", uid).
		Delete(ctx)
}

func DeleteNotifyByIDs(ctx context.Context, uid int64, ids []int64) (int64, error) {
	return db.Table(TableMessage).
		WhereEq("receiver_id", uid).
		WhereIn("id", ids).
		Delete(ctx)
}

func CountUnreadNotify(ctx context.Context, uid int64) (int, error) {
	return db.Table(TableMessage).WhereEq("receiver_id", uid).WhereEq("status", "unread").Count(ctx)
}

func ListUnreadNotifyCategoryCounts(ctx context.Context, uid int64) ([]CategoryCountRow, error) {
	return db.Table(TableMessage).
		WhereEq("receiver_id", uid).
		WhereEq("status", "unread").
		WhereNotNull("category_id").
		SelectRaw("category_id, count(*) as cnt").
		GroupBy("category_id").
		Get[CategoryCountRow](ctx)
}

func FindSender(ctx context.Context, id int64) (*SenderRow, error) {
	row, err := db.Table("sys_admin").WhereEq("id", id).
		Select("id", "real_name", "user_name", "dept_id").
		First[SenderRow](ctx)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

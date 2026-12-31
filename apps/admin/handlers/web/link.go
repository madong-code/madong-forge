package web

import (
	"context"
	"go.laravel.com/web"
	svcweb "madong/apps/admin/services/web"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"net/url"
	"strconv"
	"strings"
)

// linkColumns is the web_link whitelist (PHP Link::fillable).
var linkColumns = []string{
	"id", "name", "url", "logo", "description", "contact", "category",
	"target", "enabled", "sort", "click_count", "created_at", "updated_at", "deleted_at",
}

// linkRow carries the target_text/enabled_text appends the PHP Link model
// attaches to every serialization.
type linkRow struct {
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

func (row *linkRow) fillTexts() {
	target, _ := strconv.ParseInt(strings.TrimSpace(ptrString(row.Target)), 10, 64)
	row.TargetText = targetLabel(target)
	row.EnabledText = enabledLabel(row.Enabled)
}

// MarshalJSON forces the PHP 'id' => 'string' cast.
func (row *linkRow) MarshalJSON() ([]byte, error) {
	type alias linkRow

	return crud.StringifyJSON(alias(*row), "id")
}

var linkOptions = crud.Options[linkRow]{
	Table:      "web_link",
	Columns:    linkColumns,
	ID:         func(row *linkRow) int64 { return row.ID },
	Name:       func(row *linkRow) string { return row.Name },
	SoftDelete: true,
	Decorate: func(ctx context.Context, rows []*linkRow) ([]*linkRow, error) {
		for _, row := range rows {
			row.fillTexts()
		}
		return rows, nil
	},
}

func linkWriteOptions() crud.WriteOptions {
	return crud.WriteOptions{Table: "web_link", Columns: linkColumns, SoftDelete: true}
}

// Index answers GET /web/link with the four list formats.
func LinkIndex(r *web.Request) *web.Response {
	return crud.Index(r, linkOptions)
}

// Show answers GET /web/link/{id}, hiding soft-deleted rows.
func LinkShow(r *web.Request) *web.Response {
	return crud.Show(r, linkOptions)
}

// Store answers POST /web/link: LinkValidate rules then a snowflake-keyed insert.
func LinkStore(r *web.Request) *web.Response {
	ctx := r.Context()

	if res := validateLink(r, 0); res != nil {
		return res
	}

	data, err := crud.InputFilter(r, linkWriteOptions())
	if err != nil {
		return envelope.Fail(err)
	}
	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}

	id := snowflake.Next()
	if raw, ok := data["id"]; ok && !crud.IsBlank(raw) {
		if parsed, ok := crud.ToID(raw); ok {
			id = parsed
		}
	}
	data["id"] = id

	if err := svcweb.Insert(ctx, svcweb.TableLink, data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": stampID(id)})
}

// Update answers PUT /web/link/{id}.
func LinkUpdate(r *web.Request) *web.Response {
	if res := validateLink(r, crud.PathID(r)); res != nil {
		return res
	}

	return crud.Update(r, linkWriteOptions())
}

// Destroy answers DELETE /web/link/{id} and batch DELETE /web/link.
func LinkDestroy(r *web.Request) *web.Response {
	return crud.Destroy(r, linkWriteOptions())
}

// validateLink mirrors LinkValidate's store/update rules and messages.
func validateLink(r *web.Request, ignoreID int64) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	name := strings.TrimSpace(asString(body["name"]))
	if name == "" {
		return failMsg("链接名称不能为空")
	}
	if len([]rune(name)) > 50 {
		return failMsg("链接名称不能超过50个字符")
	}

	unique, err := isUniqueName(r.Context(), "web_link", name, ignoreID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !unique {
		return failMsg("链接名称已存在")
	}

	rawURL := strings.TrimSpace(asString(body["url"]))
	if rawURL == "" {
		return failMsg("链接地址不能为空")
	}
	if len([]rune(rawURL)) > 255 || !validLinkURL(rawURL) {
		return failMsg("链接地址格式不正确")
	}

	if raw, ok := body["logo"]; ok && len([]rune(asString(raw))) > 255 {
		return failMsg("链接图标不能超过255个字符")
	}
	if raw, ok := body["description"]; ok && len([]rune(asString(raw))) > 255 {
		return failMsg("描述不能超过255个字符")
	}
	if raw, ok := body["sort"]; ok && !crud.IsBlank(raw) {
		number, err := strconv.ParseInt(strings.TrimSpace(asString(raw)), 10, 64)
		if err != nil || number < 0 {
			return failMsg("排序不能小于0")
		}
	}
	if raw, ok := body["enabled"]; ok && !crud.IsBlank(raw) {
		number := asInt(raw)
		if number != 0 && number != 1 {
			return failMsg("状态值不正确")
		}
	}

	return nil
}

// validLinkURL mirrors Laravel's url validation rule (scheme + host).
func validLinkURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return false
	}
	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		return parsed.Host != ""
	}

	return true
}

func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

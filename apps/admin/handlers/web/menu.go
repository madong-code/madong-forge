package web

import (
	"context"
	"go.laravel.com/web"
	svcweb "madong/apps/admin/services/web"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/envelope"
	"madong/core/foundation/snowflake"
	"strconv"
	"strings"
)

// menuColumns is the web_menu whitelist (PHP Menu::fillable minus the
// permissions key that has no column).
var menuColumns = []string{
	"id", "pid", "app", "category", "source", "code", "is_public", "is_no_auth",
	"name", "url", "icon", "level", "type", "sort", "target", "extra", "is_show",
	"enabled", "created_at", "updated_at", "deleted_at",
}

// menuRow carries the five text appends the PHP Menu model attaches to every
// serialization.
type menuRow struct {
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
	Extra        jsonValue         `db:"extra" json:"extra"`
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

func (row *menuRow) fillTexts() {
	row.TypeText = menuTypeLabel(row.Type)
	row.TargetText = targetLabel(row.Target)
	row.IsShowText = yesNoLabel(row.IsShow)
	row.EnabledText = enabledLabel(row.Enabled)
	row.CategoryText = menuCategoryLabel(row.Category)
}

// MarshalJSON forces the PHP 'id'/'pid' => 'string' casts.
func (row *menuRow) MarshalJSON() ([]byte, error) {
	type alias menuRow

	return crud.StringifyJSON(alias(*row), "id", "pid")
}

var menuOptions = crud.Options[menuRow]{
	Table:   "web_menu",
	Columns: menuColumns,
	ID:      func(row *menuRow) int64 { return row.ID },
	Pid:     func(row *menuRow) int64 { return ptrInt64(row.Pid) },
	Name:    func(row *menuRow) string { return row.Name },
	Decorate: func(ctx context.Context, rows []*menuRow) ([]*menuRow, error) {
		for _, row := range rows {
			row.fillTexts()
		}
		return rows, nil
	},
}

func menuWriteOptions() crud.WriteOptions {
	return crud.WriteOptions{Table: "web_menu", Columns: menuColumns}
}

// MenuIndex answers GET /web/menu; PHP MenuController defaults the order to
// "sort asc" when the request carries no field/order.
func MenuIndex(r *web.Request) *web.Response {
	opts := menuOptions
	query := r.URL.Query()
	if query.Get("field") == "" && query.Get("sort") == "" && query.Get("orderby") == "" {
		opts.ForceOrder = "sort"
	}

	return crud.Index(r, opts)
}

// MenuShow answers GET /web/menu/{id}.
func MenuShow(r *web.Request) *web.Response {
	return crud.Show(r, menuOptions)
}

// MenuStore answers POST /web/menu: MenuValidate rules then insert.
func MenuStore(r *web.Request) *web.Response {
	ctx := r.Context()

	if res := validateMenu(r, 0); res != nil {
		return res
	}

	data, err := crud.InputFilter(r, menuWriteOptions())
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

	if err := svcweb.Insert(ctx, svcweb.TableMenu, data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": stampID(id)})
}

// MenuUpdate answers PUT /web/menu/{id}.
func MenuUpdate(r *web.Request) *web.Response {
	if res := validateMenu(r, crud.PathID(r)); res != nil {
		return res
	}

	return crud.Update(r, menuWriteOptions())
}

// MenuDestroy answers DELETE /web/menu: MenuController::destroy reads the
// ids array and delegates to MenuService::batchDelete, which removes every
// menu together with all of its descendants.
func MenuDestroy(r *web.Request) *web.Response {
	ctx := r.Context()

	ids, err := crud.DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	seen := map[int64]bool{}
	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		family, err := menuFamily(ctx, id)
		if err != nil {
			return envelope.Fail(err)
		}

		for _, member := range family {
			if seen[member] {
				continue
			}
			seen[member] = true

			if err := svcweb.DeleteByID(ctx, svcweb.TableMenu, member); err != nil {
				return envelope.Fail(err)
			}

			deleted = append(deleted, stampID(member))
		}
	}

	return envelope.SuccessMsg("删除成功", nil)
}

// menuFamily collects id plus every recursive child by pid, matching
// Menu::deleteWithAllChildren + getAllChildrenIds.
func menuFamily(ctx context.Context, root int64) ([]int64, error) {
	all := []int64{root}
	queue := []int64{root}

	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]

		children, err := svcweb.FindMenuChildren(ctx, parent)
		if err != nil {
			return nil, err
		}

		for _, child := range children {
			all = append(all, child.ID)
			queue = append(queue, child.ID)
		}
	}

	return all, nil
}

// validateMenu mirrors MenuValidate's store/update rules and messages.
func validateMenu(r *web.Request, ignoreID int64) *web.Response {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return envelope.Fail(err)
	}

	name := strings.TrimSpace(asString(body["name"]))
	if name == "" {
		return failMsg("菜单名称不能为空")
	}
	if len([]rune(name)) > 50 {
		return failMsg("菜单名称不能超过50个字符")
	}

	unique, err := isUniqueName(r.Context(), "web_menu", name, ignoreID)
	if err != nil {
		return envelope.Fail(err)
	}
	if !unique {
		return failMsg("菜单名称已存在")
	}

	if raw, ok := body["app"]; ok && len([]rune(asString(raw))) > 50 {
		return failMsg("应用名称不能超过50个字符")
	}
	if raw, ok := body["category"]; ok && !crud.IsBlank(raw) {
		v := asInt(raw)
		if v < 1 || v > 4 {
			return failMsg("菜单分类值不正确")
		}
	}
	if raw, ok := body["source"]; ok && len([]rune(asString(raw))) > 50 {
		return failMsg("来源不能超过50个字符")
	}
	if raw, ok := body["code"]; ok && len([]rune(asString(raw))) > 64 {
		return failMsg("编码不能超过64个字符")
	}
	if raw, ok := body["type"]; ok && !crud.IsBlank(raw) {
		v := asInt(raw)
		if v < 1 || v > 4 {
			return failMsg("菜单类型值不正确")
		}
	}
	if raw, ok := body["level"]; ok && !crud.IsBlank(raw) {
		if asInt(raw) < 0 {
			return failMsg("层级不能小于0")
		}
	}
	if raw, ok := body["url"]; ok && len([]rune(asString(raw))) > 255 {
		return failMsg("链接地址不能超过255个字符")
	}
	if raw, ok := body["icon"]; ok && len([]rune(asString(raw))) > 50 {
		return failMsg("图标不能超过50个字符")
	}
	if raw, ok := body["target"]; ok && !crud.IsBlank(raw) {
		v := asInt(raw)
		if v != 1 && v != 2 {
			return failMsg("打开方式值不正确")
		}
	}
	if raw, ok := body["sort"]; ok && !crud.IsBlank(raw) {
		number, err := strconv.ParseInt(strings.TrimSpace(asString(raw)), 10, 64)
		if err != nil || number < 0 {
			return failMsg("排序不能小于0")
		}
	}

	return nil
}

func ptrInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

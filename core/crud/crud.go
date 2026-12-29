// Package crud implements the shared list/detail/write actions every PHP
// Crud subclass inherited: the OPERATOR_ filter protocol, the four output
// formats (select/tree/table_tree/normal), soft-deleting destroys, and the
// id-collection rules of getDeleteIds. Resource handlers embed it with an
// Options[T] describing their table, columns, and row identity.
package crud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"golang.org/x/crypto/bcrypt"
	"madong/core/foundation/envelope"
	"madong/core/foundation/query"
	"strconv"
	"strings"
	"time"
)

// Options describes one resource's contract for the generic admin.
// Columns is the model whitelist (inputFilter and the field selector use
// it); ID/Pid/Name feed the tree and select formats; SoftDelete mirrors the
// Eloquent SoftDeletes trait (Index/Show hide trashed rows, Destroy sets
// deleted_at).
type Values = db.Values

type Options[T any] struct {
	Table      string
	Columns    []string
	ID         func(*T) int64
	Pid        func(*T) int64 // nil for flat resources
	Name       func(*T) string
	SoftDelete bool
	// Decorate loads relations (depts/posts/roles/...) onto the rows after
	// the page is fetched; returning modified rows rewrites the output.
	Decorate func(ctx context.Context, rows []*T) ([]*T, error)
	// PreQuery rewrites the builder before filters apply and returns the
	// remaining filters (relation-scoped ones like dept_id are consumed
	// here, so Apply never sees them).
	PreQuery func(q *db.Query, filters []query.Filter) (*db.Query, []query.Filter)
	// Aliases maps request-only field names (e.g. a front-end is_enabled)
	// onto the real table column (enabled): filter/sort field names are
	// rewritten before the query runs, and the alias keys are accepted by
	// the query parser without becoming select columns.
	Aliases map[string]string
	// ForceOrder pins the ORDER BY clause, ignoring the field/order request
	// params (MenuDao::selectList always re-orders by 'sort').
	ForceOrder string
}

// TreeFormats are the list formats that bypass paging (PHP's limit 10000).
var treeFormats = map[string]bool{
	"tree": true, "table_tree": true, "select": true,
}

// Index answers GET/POST baseUrl with the four list formats. format=normal
// wraps {items,total}; tree/table_tree nest rows; select returns flat
// {label,value} pairs.
func Index[T any](r *web.Request, opts Options[T]) *web.Response {
	ctx := r.Context()

	format := strings.ToLower(peekParam(r, "format"))
	if format == "" {
		format = "normal"
	}

	allowed := opts.Columns
	if len(opts.Aliases) > 0 {
		allowed = make([]string, 0, len(opts.Columns)+len(opts.Aliases))
		allowed = append(allowed, opts.Columns...)
		for alias := range opts.Aliases {
			allowed = append(allowed, alias)
		}
	}

	params := query.Parse(r, allowed)
	if len(opts.Aliases) > 0 {
		for i := range params.Filters {
			if column, ok := opts.Aliases[params.Filters[i].Field]; ok {
				params.Filters[i].Field = column
			}
		}
		if column, ok := opts.Aliases[params.SortField]; ok {
			params.SortField = column
		}
	}

	// PHP's getSelectInputConfig defaults the limit to 10000 for tree-ish
	// formats and 10 otherwise; page always starts at 1.
	if !hasParam(r, "limit") {
		if treeFormats[format] {
			params.Limit = 10000
		} else {
			params.Limit = 10
		}
	}
	if !hasParam(r, "page") {
		params.Page = 1
	}

	q := db.Table(opts.Table)
	if opts.SoftDelete {
		q = q.WhereNull("deleted_at")
	}

	filters := params.Filters
	if opts.PreQuery != nil {
		q, filters = opts.PreQuery(q, filters)
	}

	q = Apply(q, filters)

	total, err := q.Count(ctx)
	if err != nil {
		return envelope.Fail(err)
	}

	if opts.ForceOrder != "" {
		q = q.OrderBy(opts.ForceOrder)
	} else if len(params.SortField) > 0 {
		if params.SortOrder == "desc" {
			q = q.OrderByDesc(params.SortField)
		} else {
			q = q.OrderBy(params.SortField)
		}
	}

	rows, err := q.Select(SelectColumns(params.SortField, opts.Columns)...).
		ForPage(params.Page, params.Limit).
		Get[T](ctx)
	if err != nil {
		return envelope.Fail(err)
	}

	pointers := make([]*T, len(rows))
	for i := range rows {
		pointers[i] = &rows[i]
	}

	if opts.Decorate != nil {
		pointers, err = opts.Decorate(ctx, pointers)
		if err != nil {
			return envelope.Fail(err)
		}
	}

	switch format {
	case "select":
		return envelope.SuccessMsg("ok", formatSelect(pointers, opts))
	case "tree":
		return envelope.SuccessMsg("ok", formatTree(pointers, opts))
	case "table_tree":
		return envelope.SuccessMsg("ok", formatTableTree(pointers, opts))
	default:
		return envelope.List(pointers, int64(total), params.Page, params.Limit)
	}
}

// Show answers GET baseUrl/{id}; a missing row renders 数据未找到 over
// business code -1 (the PHP catch passes $e->getCode() = 0 through
// Json::fail, which corrects it to -1).
func Show[T any](r *web.Request, opts Options[T]) *web.Response {
	ctx := r.Context()

	q := db.Table(opts.Table)
	if opts.SoftDelete {
		q = q.WhereNull("deleted_at")
	}

	row, err := q.Find[T](ctx, PathID(r))
	if err != nil {
		return notFound(err)
	}

	if opts.Decorate != nil {
		rows, err := opts.Decorate(ctx, []*T{&row})
		if err != nil {
			return envelope.Fail(err)
		}

		return envelope.SuccessMsg("ok", rows[0])
	}

	return envelope.SuccessMsg("ok", &row)
}

// Store answers POST baseUrl: inputFilter, bcrypt passwords, insert, and
// {"id":"..."} on success like Json::success('ok', [$pk => $pk]).
func Store(r *web.Request, opts WriteOptions) *web.Response {
	ctx := r.Context()

	data, err := InputFilter(r, opts)
	if err != nil {
		return envelope.Fail(err)
	}

	if len(data) == 0 {
		return envelope.FailMsg("插入失败")
	}

	id, err := db.Table(opts.Table).InsertGetID(ctx, data)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// Update answers PUT baseUrl/{id}: inputFilter plus a timestamp bump; the
// route id wins, falling back to the body's id column.
func Update(r *web.Request, opts WriteOptions) *web.Response {
	ctx := r.Context()

	data, err := InputFilter(r, opts)
	if err != nil {
		return envelope.Fail(err)
	}

	id := routeID(r)
	if id == 0 {
		id, _ = toID(data["id"])
	}

	if id == 0 {
		return envelope.FailMsg("参数异常缺少主键")
	}

	// InputFilter fills created_at/updated_at for inserts; on update only the
	// updated timestamp is bumped so an edit never rewrites the creation time.
	delete(data, "created_at")
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if _, err := db.Table(opts.Table).WhereEq("id", id).Update(ctx, data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Destroy answers DELETE baseUrl/{id} and DELETE baseUrl (batch): soft-delete
// every existing id and return the deleted ids, per the PHP destroy loop.
func Destroy(r *web.Request, opts WriteOptions) *web.Response {
	ctx := r.Context()

	ids, err := DeleteIDs(r)
	if err != nil {
		return envelope.Fail(err)
	}

	// PHP Crud::destroy rejects an empty id collection up front.
	if len(ids) == 0 {
		return envelope.FailMsg("删除参数不能为空")
	}

	deleted := make([]string, 0, len(ids))
	for _, id := range ids {
		// the PHP service->get hides trashed rows, so a soft-deleted id is
		// skipped instead of being deleted twice.
		exists, err := db.Table(opts.Table).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
		if err != nil {
			return envelope.Fail(err)
		}

		if !exists {
			continue
		}

		values := db.Values{"deleted_at": time.Now().Unix()}
		if _, err := db.Table(opts.Table).WhereEq("id", id).Update(ctx, values); err != nil {
			return envelope.Fail(err)
		}

		deleted = append(deleted, strconv.FormatInt(id, 10))
	}

	return envelope.SuccessMsg("ok", deleted)
}

// ChangeStatus answers PUT baseUrl/{id}/change-status: the body carries the
// primary key and the fields to fill (status/enabled/...).
func ChangeStatus(r *web.Request, opts WriteOptions) *web.Response {
	ctx := r.Context()

	data, err := InputFilter(r, opts)
	if err != nil {
		return envelope.Fail(err)
	}

	id, _ := toID(data["id"])
	if id == 0 {
		id = routeID(r)
	}

	if id == 0 {
		return envelope.FailMsg("参数异常缺少主键")
	}

	// the PHP findOrFail hides trashed rows.
	exists, err := db.Table(opts.Table).WhereNull("deleted_at").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return envelope.Fail(err)
	}

	if !exists {
		return envelope.FailMsg("数据未找到")
	}

	delete(data, "id")
	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = time.Now().Unix()
	}

	if _, err := db.Table(opts.Table).WhereEq("id", id).Update(ctx, data); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", []any{})
}

// Recovery restores soft-deleted rows (deleted_at = null) for the route id
// or the data/ids body, per the PHP recovery action.
func Recovery(r *web.Request, opts WriteOptions) *web.Response {
	ctx := r.Context()

	ids := RecoveryIDs(r)
	if len(ids) == 0 {
		return envelope.FailMsg("参数错误")
	}

	for _, id := range ids {
		values := db.Values{"deleted_at": nil}
		if _, err := db.Table(opts.Table).WhereEq("id", id).Update(ctx, values); err != nil {
			return envelope.Fail(err)
		}
	}

	return envelope.SuccessMsg("操作成功", []any{})
}

// WriteOptions extends Options for write actions: the table, the column
// whitelist, and extra body keys kept alongside model columns (pivot id
// lists like role_id_list that the service layer splits out). Aliases maps
// front-end body keys onto real columns (is_enabled -> enabled); an explicit
// column value in the body wins over the alias.
type WriteOptions struct {
	Table   string
	Columns []string
	Keep    []string
	Aliases map[string]string
}

// writeOptions adapts a typed Options into a WriteOptions.
func writeOptions[T any](opts Options[T]) WriteOptions {
	return WriteOptions{Table: opts.Table, Columns: opts.Columns}
}

// writeOptionsKeep adapts a typed Options plus kept body keys.
func writeOptionsKeep[T any](opts Options[T], keep ...string) WriteOptions {
	return WriteOptions{Table: opts.Table, Columns: opts.Columns, Keep: keep}
}

// Apply translates parsed filters onto a db builder, mirroring the PHP
// QuerySelectHelper where-clause application (LIKE keeps its %% wrapping
// from query.Parse; BETWEEN yields strict > low AND < high bounds).
func Apply(q *db.Query, filters []query.Filter) *db.Query {
	for _, filter := range filters {
		switch filter.Op {
		case query.OpEq:
			q = q.WhereEq(filter.Field, filter.Value)
		case query.OpNe:
			q = q.WhereNe(filter.Field, filter.Value)
		case query.OpGt:
			q = q.WhereGt(filter.Field, filter.Value)
		case query.OpGte:
			q = q.WhereGe(filter.Field, filter.Value)
		case query.OpLt:
			q = q.WhereLt(filter.Field, filter.Value)
		case query.OpLte:
			q = q.WhereLe(filter.Field, filter.Value)
		case query.OpLike:
			q = q.WhereLike(filter.Field, toString(filter.Value), false)
		case query.OpIn:
			q = q.WhereIn(filter.Field, filter.Value)
		case query.OpBetween:
			parts, _ := filter.Value.([]string)
			if len(parts) == 2 {
				q = q.WhereGt(filter.Field, parts[0]).WhereLt(filter.Field, parts[1])
			}
		case query.OpNotIn:
			q = q.WhereNotIn(filter.Field, filter.Value)
		case query.OpNotBetween:
			parts, _ := filter.Value.([]string)
			if len(parts) == 2 {
				low, high := parts[0], parts[1]
				q = q.WhereGroup(func(inner *db.Query) *db.Query {
					return inner.WhereLt(filter.Field, low).OrWhereGt(filter.Field, high)
				})
			}
		case query.OpNull:
			q = q.WhereNull(filter.Field)
		case query.OpNotNull:
			q = q.WhereNotNull(filter.Field)
		}
	}

	return q
}

// InputFilter mirrors the PHP inputFilter: drop keys outside the model
// columns, strip empty created_at/updated_at, hash a plain-text password,
// and fill the timestamp columns the Eloquent lifecycle would.
func InputFilter(r *web.Request, opts WriteOptions) (db.Values, error) {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return nil, err
	}

	allowed := make(map[string]bool, len(opts.Columns)+len(opts.Keep))
	for _, column := range opts.Columns {
		allowed[column] = true
	}

	for _, key := range opts.Keep {
		allowed[key] = true
	}

	data := make(db.Values, len(body))
	for key, value := range body {
		if !allowed[key] {
			continue
		}

		data[key] = value
	}

	for key, column := range opts.Aliases {
		if !allowed[column] {
			continue
		}
		if value, ok := body[key]; ok {
			if _, exists := data[column]; !exists {
				data[column] = value
			}
		}
	}

	for _, stamp := range []string{"created_at", "updated_at"} {
		if IsBlank(data[stamp]) {
			delete(data, stamp)
		}
	}

	if raw, ok := data["password"]; ok {
		text := toString(raw)
		if text != "" {
			hash, err := bcryptPassword(text)
			if err != nil {
				return nil, err
			}

			data["password"] = hash
		} else {
			delete(data, "password")
		}
	}

	// Eloquent auto-fills both timestamps on insert and bumps updated_at
	// on save, so the Go side does the same whenever the body omits them.
	now := time.Now().Unix()
	if _, ok := data["created_at"]; !ok {
		data["created_at"] = now
	}

	if _, ok := data["updated_at"]; !ok {
		data["updated_at"] = now
	}

	return data, nil
}

// bcryptPassword hashes a plain-text password like the PHP insertInput.
func bcryptPassword(text string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(text), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}

// DeleteIDs mirrors getDeleteIds: the route id wins (unless "0"), then the
// body's ids array, then the legacy data field; comma strings split.
func DeleteIDs(r *web.Request) ([]int64, error) {
	if id := routeID(r); id != 0 {
		return []int64{id}, nil
	}

	raw := bodyValue(r, "ids")
	if IsBlank(raw) {
		raw = bodyValue(r, "data")
	}

	return ParseIDList(raw)
}

// BodyValue decodes one top-level key from the JSON body, or nil when absent.
func BodyValue(r *web.Request, key string) any { return bodyValue(r, key) }

// RecoveryIDs mirrors the recovery action: route id or the data body,
// ignoring DeleteIDs' ids array.
func RecoveryIDs(r *web.Request) []int64 {
	if id := routeID(r); id != 0 {
		return []int64{id}
	}

	ids, _ := ParseIDList(bodyValue(r, "data"))

	return ids
}

// PathID reads the {id} route parameter as an int64; absent or invalid
// values yield 0.
func PathID(r *web.Request) int64 {
	text := r.PathValue("id")
	if text == "" || text == "0" {
		return 0
	}

	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0
	}

	return id
}

// SelectColumns narrows the field parameter to the whitelist; unknown or
// empty selections select every column, like validateField.
func SelectColumns(field string, allowed []string) []string {
	if strings.TrimSpace(field) == "" || field == "*" {
		return nil // select everything
	}

	allowedSet := make(map[string]bool, len(allowed))
	for _, column := range allowed {
		allowedSet[column] = true
	}

	cols := make([]string, 0, len(allowed))
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if allowedSet[part] {
			cols = append(cols, part)
		}
	}

	if len(cols) == 0 {
		return nil
	}

	return cols
}

// notFound renders the PHP "数据未找到" failure over business code -1
// (Json::fail normalizes the zero exception code); genuine driver errors
// pass through untouched.
func notFound(err error) *web.Response {
	var missing *db.NotFoundError
	if errors.As(err, &missing) {
		return envelope.FailMsg("数据未找到")
	}

	return envelope.Fail(err)
}

// routeID is PathID with the PHP semantics: an explicit "0" route segment
// also reads as absent so the body can carry ids.
func routeID(r *web.Request) int64 {
	if r.PathValue("id") == "" || r.PathValue("id") == "0" {
		return 0
	}

	return PathID(r)
}

// bodyValue decodes one top-level key from the JSON body (BindInto is
// repeatable; the framework rewinds the request body).
func bodyValue(r *web.Request, key string) any {
	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return nil
	}

	return body[key]
}

// peekParam reads a query-string parameter without consuming anything.
func peekParam(r *web.Request, key string) string {
	return r.URL.Query().Get(key)
}

// hasParam reports whether the caller supplied the key in the query string
// or JSON body.
func hasParam(r *web.Request, key string) bool {
	if r.URL.Query().Has(key) {
		return true
	}

	if r.Method == "GET" || r.Method == "HEAD" {
		return false
	}

	var body map[string]any
	if err := r.BindInto(&body); err != nil {
		return false
	}

	_, ok := body[key]

	return ok
}

// ParseIDList converts an ids payload (array, comma string, or scalar)
// into int64 ids, skipping blanks like the PHP explode loop. Handlers that
// take relation id lists (role_id_list, dept_id_list, ...) reuse it.
func ParseIDList(raw any) ([]int64, error) {
	parts := make([]string, 0)
	switch typed := raw.(type) {
	case nil:
		return nil, nil
	case []any:
		for _, item := range typed {
			parts = append(parts, toString(item))
		}
	case []string:
		parts = append(parts, typed...)
	case string:
		if strings.TrimSpace(typed) != "" {
			parts = append(parts, strings.Split(typed, ",")...)
		}
	default:
		parts = append(parts, toString(typed))
	}

	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id != 0 {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

// toID converts a body id (string or number) into int64.
func toID(raw any) (int64, bool) {
	switch typed := raw.(type) {
	case string:
		id, err := strconv.ParseInt(typed, 10, 64)
		return id, err == nil && id != 0
	case float64:
		return int64(typed), typed != 0
	case int64:
		return typed, typed != 0
	case json.Number:
		id, err := typed.Int64()
		return id, err == nil && id != 0
	default:
		return 0, false
	}
}

// ToID converts a body id (string or number) into int64; ok is false when
// the value is missing or zero.
func ToID(raw any) (int64, bool) { return toID(raw) }

// ToString flattens a decoded JSON value to its string form.
func ToString(value any) string { return toString(value) }

func IsBlank(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	default:
		return false
	}
}

// FilterMap applies the inputFilter column whitelist to an already-decoded
// body map (the PHP inputFilter over $request->input('menus', []) items in
// batchStore): unknown keys drop and blank created_at/updated_at strip.
func FilterMap(values map[string]any, columns []string) db.Values {
	allowed := make(map[string]bool, len(columns))
	for _, column := range columns {
		allowed[column] = true
	}

	data := make(db.Values, len(values))
	for key, value := range values {
		if allowed[key] {
			data[key] = value
		}
	}

	for _, stamp := range []string{"created_at", "updated_at"} {
		if IsBlank(data[stamp]) {
			delete(data, stamp)
		}
	}

	return data
}

// StringifyJSON renders v as JSON with the named keys coerced to strings,
// the Go port of the PHP Eloquent casts (id/pid/created_by/updated_by =>
// 'string'): seeded small ids serialize as strings too. Keys the payload
// omits stay absent and null values stay null.
func StringifyJSON(v any, keys ...string) ([]byte, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var row map[string]any
	if err := decoder.Decode(&row); err != nil {
		return nil, err
	}

	for _, key := range keys {
		if number, ok := row[key].(json.Number); ok {
			row[key] = number.String()
		}
	}

	return json.Marshal(row)
}

func toString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprintf("%v", typed)
	}
}

package query_test

import (
	"go.laravel.com/web"
	"madong/core/foundation/query"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseReadsTheListProtocolFromTheQueryString(t *testing.T) {
	req := web.NewRequest(httptest.NewRequest("GET",
		"/?page=3&limit=50&field=created_at&order=DESC&format=vben"+
			"&LIKE_user_name=admin&IN_status=1,2,3&age=gt:30&empty=&name=", nil))

	params := query.Parse(req, []string{"user_name", "status", "age", "created_at"})

	if params.Page != 3 || params.Limit != 50 {
		t.Fatalf("paging = %d/%d, want 3/50", params.Page, params.Limit)
	}

	if params.SortField != "created_at" || params.SortOrder != "desc" {
		t.Fatalf("sorting = %s %s, want created_at desc", params.SortField, params.SortOrder)
	}

	if params.Format != "vben" {
		t.Fatalf("format = %q, want vben", params.Format)
	}

	find := func(field string) (query.Filter, bool) {
		for _, filter := range params.Filters {
			if filter.Field == field {
				return filter, true
			}
		}

		return query.Filter{}, false
	}

	like, ok := find("user_name")
	if !ok || like.Op != query.OpLike || like.Value != "%admin%" {
		t.Fatalf("LIKE filter = %+v (found=%v), want %%admin%%", like, ok)
	}

	in, ok := find("status")
	if !ok || in.Op != query.OpIn {
		t.Fatalf("IN filter = %+v (found=%v)", in, ok)
	}

	if values, ok := in.Value.([]string); !ok || !equal(values, []string{"1", "2", "3"}) {
		t.Fatalf("IN value = %#v, want [1 2 3]", in.Value)
	}

	gt, ok := find("age")
	if !ok || gt.Op != query.OpGt || gt.Value != "30" {
		t.Fatalf("gt: filter = %+v (found=%v), want GT 30", gt, ok)
	}

	// Empty values are dropped, not turned into conditions.
	for _, filter := range params.Filters {
		if filter.Field == "empty" || filter.Field == "name" {
			t.Fatalf("empty filter leaked: %+v", filter)
		}
	}
}

func TestParseDropsFieldsOutsideTheWhitelist(t *testing.T) {
	req := web.NewRequest(httptest.NewRequest("GET",
		"/?LIKE_password=123&name=ok", nil))

	params := query.Parse(req, []string{"name"})

	if len(params.Filters) != 1 || params.Filters[0].Field != "name" {
		t.Fatalf("filters = %+v, only whitelisted fields survive", params.Filters)
	}
}

func TestParseFallsBackToTheJSONBodyForPostListings(t *testing.T) {
	req := web.NewRequest(httptest.NewRequest("POST", "/?page=9&LIKE_user_name=from-query",
		strings.NewReader(`{"page": 2, "limit": 20, "status": 1, "age": "lt:18"}`)))
	req.Header.Set("Content-Type", "application/json")

	params := query.Parse(req, []string{"user_name", "status", "age"})

	// The query string wins over the body.
	if params.Page != 9 {
		t.Fatalf("page = %d, want 9 (query string wins)", params.Page)
	}

	if params.Limit != 20 {
		t.Fatalf("limit = %d, want 20 (body only)", params.Limit)
	}

	find := func(field string) (query.Filter, bool) {
		for _, filter := range params.Filters {
			if filter.Field == field {
				return filter, true
			}
		}

		return query.Filter{}, false
	}

	// LIKE_user_name only exists in the query string, so it must survive.
	if like, ok := find("user_name"); !ok || like.Value != "%from-query%" {
		t.Fatalf("LIKE filter = %+v (found=%v)", like, ok)
	}

	if eq, ok := find("status"); !ok || eq.Op != query.OpEq {
		t.Fatalf("body eq filter = %+v (found=%v)", eq, ok)
	}

	if lt, ok := find("age"); !ok || lt.Op != query.OpLt || lt.Value != "18" {
		t.Fatalf("body lt: filter = %+v (found=%v), want LT 18", lt, ok)
	}
}

func TestParseReadsTheExtendedOperatorPrefixes(t *testing.T) {
	req := web.NewRequest(httptest.NewRequest("GET",
		"/?EQ_type=email&NEQ_source=user&NOTIN_status=1,2&NOTBETWEEN_age=10,20"+
			"&NULL_deleted_at=1&NOTNULL_remark=1&name=neq:admin&tags=notin:3,4", nil))

	params := query.Parse(req, []string{"type", "source", "status", "age", "deleted_at", "remark", "name", "tags"})

	find := func(field string) (query.Filter, bool) {
		for _, filter := range params.Filters {
			if filter.Field == field {
				return filter, true
			}
		}

		return query.Filter{}, false
	}

	cases := []struct {
		field string
		op    query.Operator
	}{
		{"type", query.OpEq},
		{"source", query.OpNe},
		{"status", query.OpNotIn},
		{"age", query.OpNotBetween},
		{"deleted_at", query.OpNull},
		{"remark", query.OpNotNull},
		{"name", query.OpNe},
		{"tags", query.OpNotIn},
	}

	for _, want := range cases {
		got, ok := find(want.field)
		if !ok || got.Op != want.op {
			t.Fatalf("filter %s = %+v (found=%v), want op %s", want.field, got, ok, want.op)
		}
	}

	notIn, _ := find("status")
	if values, ok := notIn.Value.([]string); !ok || !equal(values, []string{"1", "2"}) {
		t.Fatalf("NOTIN status value = %#v, want [1 2]", notIn.Value)
	}

	notBetween, _ := find("age")
	if values, ok := notBetween.Value.([]string); !ok || !equal(values, []string{"10", "20"}) {
		t.Fatalf("NOTBETWEEN age value = %#v, want [10 20]", notBetween.Value)
	}

	nameNe, _ := find("name")
	if nameNe.Value != "admin" {
		t.Fatalf("neq: value = %#v, want admin", nameNe.Value)
	}

	tags, _ := find("tags")
	if values, ok := tags.Value.([]string); !ok || !equal(values, []string{"3", "4"}) {
		t.Fatalf("notin: value = %#v, want [3 4]", tags.Value)
	}
}

func equal(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}

	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}

package middleware

import (
	"go.laravel.com/web"
	"net/http"
	"net/url"
	"testing"
)

func TestIsOperateLogCleanup(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodDelete, "/adminapi/ops/operate-log", true},
		{http.MethodDelete, "/adminapi/ops/operate-log/", true},
		{http.MethodDelete, "/adminapi/ops/operate-log/2137164691359698945", true},
		{http.MethodDelete, "/adminapi/logs/operate/2137164691359698945", true},
		{http.MethodGet, "/adminapi/ops/operate-log", false},
		{http.MethodDelete, "/adminapi/ops/login-log", false},
		{http.MethodDelete, "/adminapi/ops/login-log/123", false},
		{http.MethodDelete, "/adminapi/system/admin", false},
	}

	for _, tc := range cases {
		req := &web.Request{Request: &http.Request{
			Method: tc.method,
			URL:    &url.URL{Path: tc.path},
		}}
		if got := isOperateLogCleanup(req); got != tc.want {
			t.Errorf("isOperateLogCleanup(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

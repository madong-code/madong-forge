package plugin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCORSMiddlewareUsesPluginRules(t *testing.T) {
	original := Collected()
	defer func() {
		extMu.Lock()
		ext = original
		extMu.Unlock()
	}()
	ResetExtensions()
	RegisterCORS(CORSRuleRegistration{
		Paths:          []string{"api/ai/*", "ws/ai"},
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type", "X-Visitor-Id"},
		ExposedHeaders: []string{"Authorization"},
		MaxAge:         time.Hour,
	})

	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})
	handler := CORSMiddleware(next)

	preflight := httptest.NewRequest(http.MethodOptions, "/api/ai/chat/send", nil)
	preflight.Header.Set("Origin", "http://localhost:5500")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflight.Header.Set("Access-Control-Request-Headers", "content-type,x-visitor-id")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, preflight)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("preflight allow-origin = %q, want *", got)
	}
	if got := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers")); !strings.Contains(got, "x-visitor-id") {
		t.Errorf("preflight allow-headers = %q, want x-visitor-id", got)
	}
	if nextCalled {
		t.Fatal("preflight must not reach the next handler")
	}

	nextCalled = false
	actual := httptest.NewRequest(http.MethodPost, "/api/ai/chat/send", nil)
	actual.Header.Set("Origin", "http://localhost:5500")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, actual)
	if !nextCalled {
		t.Fatal("actual request did not reach the next handler")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("actual allow-origin = %q, want *", got)
	}

	nextCalled = false
	other := httptest.NewRequest(http.MethodGet, "/adminapi/system/menu", nil)
	other.Header.Set("Origin", "http://localhost:5500")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, other)
	if !nextCalled {
		t.Fatal("unrelated request did not reach the next handler")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("unrelated path received plugin CORS header: %q", got)
	}
}

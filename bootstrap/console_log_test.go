package bootstrap

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestParseAccessLog(t *testing.T) {
	now := time.Now()
	record := slog.NewRecord(now, slog.LevelInfo, "GET /adminapi/system/auth/user-info 200", 0)
	record.AddAttrs(slog.Int("status", 200), slog.Float64("duration_ms", 1.6))

	method, path, status, ms, ok := parseAccessLog(record)
	if !ok || method != "GET" || path != "/adminapi/system/auth/user-info" || status != 200 || ms != 1.6 {
		t.Fatalf("parseAccessLog = (%q,%q,%d,%v,%v)", method, path, status, ms, ok)
	}

	other := slog.NewRecord(now, slog.LevelInfo, "Server running at `http://127.0.0.1:8500`. Press Ctrl+C to stop.", 0)
	other.AddAttrs(slog.Int("status", 200), slog.Float64("duration_ms", 1.0))
	if _, _, _, _, ok := parseAccessLog(other); ok {
		t.Fatal("startup banner must not be parsed as an access log")
	}

	debug := slog.NewRecord(now, slog.LevelDebug, "GET /up 200", 0)
	debug.AddAttrs(slog.Int("status", 200), slog.Float64("duration_ms", 0.1))
	if _, _, _, _, ok := parseAccessLog(debug); ok {
		t.Fatal("debug records must not be parsed as access logs")
	}
}

func TestFormattedStartupBanner(t *testing.T) {
	var out bytes.Buffer
	writeStartupBanner(&out, false, "Server running at `http://127.0.0.1:8500`. Press Ctrl+C to stop.")
	text := out.String()
	if strings.Contains(text, "`") {
		t.Fatalf("backticks leaked into banner: %q", text)
	}
	for _, want := range []string{"MADONG FORGE", "Admin    http://127.0.0.1:8500/admin", "API      http://127.0.0.1:8500/adminapi", "Health   http://127.0.0.1:8500/up"} {
		if !strings.Contains(text, want) {
			t.Fatalf("banner missing %q: %q", want, text)
		}
	}
}

func TestFormatElapsed(t *testing.T) {
	if got := formatElapsed(1500 * time.Microsecond); got != "1.5ms" {
		t.Fatalf("got %q", got)
	}
	if got := formatElapsed(1250 * time.Millisecond); got != "1.25s" {
		t.Fatalf("got %q", got)
	}
	if got := formatElapsed(65 * time.Second); got != "1m5s" {
		t.Fatalf("got %q", got)
	}
}

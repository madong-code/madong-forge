package bootstrap

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	appconfig "madong/config"
)

// consoleOutput is the real stderr, kept separate when os.Stderr is replaced
// by the banner filter below. consoleColor records whether that stream shows
// ANSI colors before it is replaced by a pipe.
var (
	consoleOutput = os.Stderr
	consoleColor  = consoleColors(os.Stderr)
)

// InstallConsoleFilter replaces os.Stderr with a line filter that turns the
// framework's backticked startup banner into a compact panel. Call it once
// from main before laravel.Run.
func InstallConsoleFilter() {
	original := os.Stderr
	consoleOutput = original
	consoleColor = consoleColors(original)

	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	os.Stderr = w

	go func() {
		defer r.Close()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Server running at `") {
				writeStartupBanner(original, consoleColor, line, hasAdminSPA(appconfig.Get().BasePath))
				continue
			}
			_, _ = fmt.Fprintln(original, line)
		}
	}()
}

// ConsoleLogHandler formats the framework's per-request info records into a
// compact, column-aligned console view. Other records pass through to the
// configured log channels untouched.
func ConsoleLogHandler(next slog.Handler, env *config.Env) (slog.Handler, error) {
	if env != nil && env.String("APP_ENV", "") == "testing" {
		return next, nil
	}
	return &consoleLogHandler{
		next:  next,
		out:   consoleOutput,
		color: consoleColor,
	}, nil
}

type consoleLogHandler struct {
	next  slog.Handler
	out   io.Writer
	color bool
}

const (
	ansiReset  = "\x1b[0m"
	ansiDim    = "\x1b[2m"
	ansiCyan   = "\x1b[36m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiRed    = "\x1b[31m"
)

func paint(enabled bool, code, text string) string {
	if !enabled {
		return text
	}
	return code + text + ansiReset
}

// hasAdminSPA reports whether the backend bundles a built admin SPA entry.
// Pure-backend deployments without public/admin/index.html must not advertise
// an /admin URL in the startup banner.
func hasAdminSPA(base string) bool {
	if base == "" {
		base, _ = os.Getwd()
	}
	info, err := os.Stat(filepath.Join(base, "public", "admin", "index.html"))
	return err == nil && info.Mode().IsRegular()
}

func writeStartupBanner(w io.Writer, color bool, message string, adminSPA bool) {
	addr, _, _ := strings.Cut(strings.TrimPrefix(message, "Server running at `"), "`")
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "http://127.0.0.1:8500"
	}

	fmt.Fprintf(w, "\n%s\n", paint(color, ansiCyan, "  MADONG FORGE"))
	fmt.Fprintf(w, "  %s\n", paint(color, ansiDim, strings.Repeat("─", 50)))
	if adminSPA {
		fmt.Fprintf(w, "  %-8s %s\n", "Admin", paint(color, ansiCyan, addr+"/admin"))
	}
	fmt.Fprintf(w, "  %-8s %s\n", "API", addr+"/adminapi")
	fmt.Fprintf(w, "  %-8s %s\n", "Health", addr+"/up")
	fmt.Fprintf(w, "  %s\n\n", paint(color, ansiDim, "Press Ctrl+C to stop"))
}

func (h *consoleLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *consoleLogHandler) Handle(ctx context.Context, record slog.Record) error {
	if method, path, status, ms, ok := parseAccessLog(record); ok {
		h.writeAccess(record.Time, method, path, status, ms)
		return nil
	}
	return h.next.Handle(ctx, record)
}

func (h *consoleLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &consoleLogHandler{next: h.next.WithAttrs(attrs), out: h.out, color: h.color}
}

func (h *consoleLogHandler) WithGroup(name string) slog.Handler {
	return &consoleLogHandler{next: h.next.WithGroup(name), out: h.out, color: h.color}
}

func (h *consoleLogHandler) writeAccess(at time.Time, method, path string, status int, ms float64) {
	if at.IsZero() {
		at = time.Now()
	}
	tone := ansiGreen
	switch status / 100 {
	case 3:
		tone = ansiCyan
	case 4:
		tone = ansiYellow
	case 5:
		tone = ansiRed
	}
	fmt.Fprintf(h.out, "%s  %s  %s  %-50s  %s\n",
		paint(h.color, ansiDim, at.Format("15:04:05")),
		paint(h.color, ansiCyan, fmt.Sprintf("%-7s", method)),
		paint(h.color, tone, fmt.Sprintf("%-3d", status)),
		path,
		paint(h.color, ansiDim, fmt.Sprintf("%8s", formatElapsed(time.Duration(ms*float64(time.Millisecond))))),
	)
}

// parseAccessLog recognizes the framework's per-request info record:
// "METHOD PATH STATUS" with status (int64) and duration_ms (float64) attrs.
func parseAccessLog(record slog.Record) (method, path string, status int, ms float64, ok bool) {
	if record.Level != slog.LevelInfo {
		return "", "", 0, 0, false
	}
	method, rest, found := strings.Cut(record.Message, " ")
	if !found || method == "" {
		return "", "", 0, 0, false
	}
	cut := strings.LastIndexByte(rest, ' ')
	if cut <= 0 {
		return "", "", 0, 0, false
	}
	path, statusText := rest[:cut], rest[cut+1:]
	code, err := strconv.Atoi(statusText)
	if err != nil {
		return "", "", 0, 0, false
	}

	var hasStatus, hasDuration bool
	record.Attrs(func(attr slog.Attr) bool {
		switch attr.Key {
		case "status":
			if v := attr.Value.Int64(); v > 0 {
				status = int(v)
				hasStatus = true
			}
		case "duration_ms":
			if attr.Value.Kind() == slog.KindFloat64 {
				ms = attr.Value.Float64()
				hasDuration = true
			}
		}
		return true
	})
	if !hasStatus || !hasDuration || status != code {
		return "", "", 0, 0, false
	}
	return method, path, status, ms, true
}

func formatElapsed(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
	case d < time.Minute:
		return fmt.Sprintf("%.2fs", d.Seconds())
	default:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
}

func consoleColors(w *os.File) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := w.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

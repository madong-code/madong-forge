// Package lang holds the AI plugin's compiled-in bilingual error dictionaries
// and the unified localized error exit used by handlers, services and workers.
package lang

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	corelang "madong/core/lang"
	coreplugin "madong/core/plugin"
)

//go:embed zh_CN/messages.json zh_CN/errors.json en/messages.json en/errors.json
var bundles embed.FS

const (
	pluginKey     = "ai"
	defaultLocale = "zh_CN"
)

type bundle struct {
	Messages map[string]string
	Errors   map[string]string
}

var locales = map[string]bundle{}

func init() {
	for _, locale := range []string{"zh_CN", "en"} {
		b := bundle{Messages: map[string]string{}, Errors: map[string]string{}}
		b.Messages = load(locale, "messages.json")
		b.Errors = load(locale, "errors.json")
		locales[locale] = b
	}
}

func load(locale, file string) map[string]string {
	raw, err := bundles.ReadFile(locale + "/" + file)
	if err != nil {
		return map[string]string{}
	}
	var nested map[string]any
	if json.Unmarshal(raw, &nested) != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	flatten(nested, "", out)
	return out
}

func flatten(data map[string]any, prefix string, out map[string]string) {
	for key, value := range data {
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}
		switch v := value.(type) {
		case map[string]any:
			flatten(v, full, out)
		case string:
			out[full] = v
		default:
			out[full] = fmt.Sprint(v)
		}
	}
}

// Register exposes the plugin dictionaries to core/lang so devtools/lang and
// madong:lang:check see them under plugin.ai.messages / plugin.ai.errors.
func Register() {
	coreplugin.RegisterTranslations(
		translation("zh_CN", "messages"),
		translation("en", "messages"),
		translation("zh_CN", "errors"),
		translation("en", "errors"),
	)
}

func translation(locale, file string) coreplugin.TranslationRegistration {
	raw, _ := bundles.ReadFile(locale + "/" + file)
	data := map[string]any{}
	_ = json.Unmarshal(raw, &data)
	return coreplugin.TranslationRegistration{
		PluginKey: pluginKey,
		Locale:    locale,
		File:      file,
		Data:      data,
	}
}

// LocaleFromRequest returns the request locale injected by the global Lang
// middleware, falling back to Accept-Language detection.
func LocaleFromRequest(r *web.Request) string {
	if r == nil {
		return corelang.DefaultLocale()
	}
	if locale := corelang.LocaleFromContext(r.Context()); locale != "" {
		return corelang.NormalizeLocale(locale)
	}
	return corelang.DetectLocale(r)
}

// NormalizeLocale maps Accept-Language tags onto zh_CN / en.
func NormalizeLocale(raw string) string {
	return corelang.NormalizeLocale(raw)
}

// Message resolves a stable error code (or a legacy ai_* code) to a localized
// message with :name placeholders substituted. When surface is non-empty, a
// surface-specific variant (code + "." + surface) takes precedence.
func Message(locale, code, surface string, params map[string]string) string {
	if code == "" {
		return ""
	}
	locale = corelang.NormalizeLocale(locale)
	key := normalizeCode(code)
	text, ok := lookup(locale, key, surface)
	if !ok {
		text, ok = lookup(defaultLocale, key, surface)
	}
	if !ok {
		text, ok = lookup(locale, key, "")
	}
	if !ok {
		text, ok = lookup(defaultLocale, key, "")
	}
	if !ok {
		text = LocalizeMessage(locale, code)
	}
	return applyParams(text, params)
}

func normalizeCode(code string) string {
	if strings.HasPrefix(code, "ai_") {
		code = strings.ReplaceAll(code, "_", ".")
	}
	return code
}

func lookup(locale, key, surface string) (string, bool) {
	b, ok := locales[locale]
	if !ok {
		return "", false
	}
	if surface != "" {
		if text, exists := b.Messages[key+"."+surface]; exists {
			return text, true
		}
	}
	text, exists := b.Messages[key]
	return text, exists
}

// LocalizeMessage translates a Chinese literal error message using the
// plugin's errors dictionary, preserving dynamic suffixes such as "：" + detail.
func LocalizeMessage(locale, msg string) string {
	if msg == "" {
		return ""
	}
	locale = corelang.NormalizeLocale(locale)
	if locale == defaultLocale {
		return msg
	}
	b, ok := locales[locale]
	if !ok || len(b.Errors) == 0 {
		return msg
	}
	if text, exists := b.Errors[msg]; exists && text != "" {
		return applyParams(text, nil)
	}
	// Longest-prefix match handles concatenated messages like "文件不存在：xxx".
	best := ""
	for prefix := range b.Errors {
		if strings.HasPrefix(msg, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best != "" {
		return b.Errors[best] + msg[len(best):]
	}
	return msg
}

func applyParams(text string, params map[string]string) string {
	if len(params) == 0 || !strings.Contains(text, ":") {
		return text
	}
	for key, value := range params {
		text = strings.ReplaceAll(text, ":"+key, value)
	}
	return text
}

// Error builds a localized error value for services and workers.
func Error(locale, code, surface string, params map[string]string) error {
	return fmt.Errorf("%s", Message(locale, code, surface, params))
}

// InternalError builds a localized error from a Chinese literal message.
func InternalError(locale, msg string) error {
	return fmt.Errorf("%s", LocalizeMessage(locale, msg))
}

// Fail returns a localized envelope failure with the optional HTTP status.
func Fail(r *web.Request, code, surface string, params map[string]string, status int) *web.Response {
	locale := LocaleFromRequest(r)
	msg := Message(locale, code, surface, params)
	return envelope.FailCode(status, msg)
}

// FailMsg localizes a Chinese literal message and returns an envelope failure.
func FailMsg(r *web.Request, msg string, status int) *web.Response {
	locale := LocaleFromRequest(r)
	return envelope.FailCode(status, LocalizeMessage(locale, msg))
}

// LocalizePayload translates localized text fields in WS/SSE frames and
// persisted task/run records (error, summary, msg, message).
func LocalizePayload(locale string, payload map[string]any, fields ...string) map[string]any {
	if payload == nil {
		return nil
	}
	if len(fields) == 0 {
		fields = []string{"error", "summary", "msg", "message"}
	}
	for _, field := range fields {
		value, ok := payload[field]
		if !ok {
			continue
		}
		switch v := value.(type) {
		case string:
			payload[field] = LocalizeMessage(locale, v)
		case map[string]any:
			LocalizePayload(locale, v, fields...)
		}
	}
	return payload
}

// HTTPStatusFromCode maps the PHP Json::fail third argument convention.
func HTTPStatusFromCode(code int) int {
	if code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusNotFound {
		return code
	}
	return http.StatusOK
}

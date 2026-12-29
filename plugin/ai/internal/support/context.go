// Package support provides the AI plugin's cross-cutting infrastructure:
// request context, input parsing, credential encryption, Redis-backed buffers,
// WS tickets, rate limiting, cron parsing, document text extraction and writers.
package support

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"
	"golang.org/x/crypto/nacl/secretbox"
	"madong/core/foundation/jwt"
	corelang "madong/core/lang"
)

// ErrSecretMissing mirrors PHP ai_base_secret_missing.
var ErrSecretMissing = errors.New("ai_base_secret_missing")

// AiRequestContext is the unified context handed from HTTP to queues, workers
// and WebSocket routing (mirrors PHP app/support/AiRequestContext.php).
type AiRequestContext struct {
	TenantID       int64    `json:"tenant_id"`
	Channel        string   `json:"channel"`
	UserType       string   `json:"user_type"`
	UserID         int64    `json:"user_id"`
	VisitorID      string   `json:"visitor_id"`
	RequestID      string   `json:"request_id"`
	IP             string   `json:"ip"`
	UserAgent      string   `json:"user_agent"`
	AllowedMenuIDs []string `json:"allowed_menu_ids,omitempty"`
}

func (c AiRequestContext) UID() string {
	uid := c.Channel + ":" + c.UserType + ":" + strconv.FormatInt(c.UserID, 10)
	if c.UserType == "guest" && c.VisitorID != "" {
		uid += ":" + c.VisitorID
	}
	return uid
}

func (c AiRequestContext) ToMap() map[string]any {
	return map[string]any{
		"tenant_id":        c.TenantID,
		"channel":          c.Channel,
		"user_type":        c.UserType,
		"user_id":          c.UserID,
		"visitor_id":       c.VisitorID,
		"request_id":       c.RequestID,
		"ip":               c.IP,
		"user_agent":       c.UserAgent,
		"allowed_menu_ids": c.AllowedMenuIDs,
	}
}

func AiContextFromMap(data map[string]any) AiRequestContext {
	var c AiRequestContext
	if data == nil {
		c.Channel, c.UserType = "admin", "admin"
		return c
	}
	c.TenantID = Int64Of(data["tenant_id"])
	c.Channel = StrOf(data["channel"])
	if c.Channel == "" {
		c.Channel = "admin"
	}
	c.UserType = StrOf(data["user_type"])
	if c.UserType == "" {
		c.UserType = "admin"
	}
	c.UserID = Int64Of(data["user_id"])
	c.VisitorID = StrOf(data["visitor_id"])
	c.RequestID = StrOf(data["request_id"])
	c.IP = StrOf(data["ip"])
	c.UserAgent = StrOf(data["user_agent"])
	if ids, ok := data["allowed_menu_ids"].([]any); ok {
		for _, id := range ids {
			c.AllowedMenuIDs = append(c.AllowedMenuIDs, StrOf(id))
		}
	}
	return c
}

// NewContext builds a request context from the admin JWT or the guest/member
// headers. channel is "admin" or "web".
func NewContext(r *web.Request, channel string) AiRequestContext {
	ctx := AiRequestContext{
		Channel:   channel,
		UserType:  "admin",
		RequestID: RandomHex(16),
	}
	if r == nil {
		return ctx
	}
	ctx.TenantID = Int64Of(r.Header.Get("x-tenant-id"))
	ctx.IP = r.IP()
	ctx.UserAgent = Truncate(r.UserAgent(), 255)
	if channel == "web" {
		ctx.UserType = "guest"
		ctx.VisitorID = VisitorID(r)
		if raw := jwt.UserID(r.Context()); raw != "" {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
				ctx.UserID = id
				ctx.UserType = "member"
				ctx.VisitorID = ""
			}
		}
		return ctx
	}
	if raw := jwt.UserID(r.Context()); raw != "" {
		ctx.UserID, _ = strconv.ParseInt(raw, 10, 64)
	}
	return ctx
}

// VisitorID validates the x-visitor-id / visitor_id header for anonymous users.
func VisitorID(r *web.Request) string {
	if r == nil {
		return ""
	}
	vid := strings.TrimSpace(r.Header.Get("x-visitor-id"))
	if vid == "" {
		vid = strings.TrimSpace(r.URL.Query().Get("visitor_id"))
	}
	if matched, _ := regexp.MatchString(`^[A-Za-z0-9_-]{8,64}$`, vid); matched {
		return vid
	}
	return ""
}

// LocaleHTTP resolves the locale for a raw net/http request (WS upgrades).
func LocaleHTTP(r *http.Request) string {
	if r == nil {
		return corelang.DefaultLocale()
	}
	return corelang.DetectLocale(web.NewRequest(r))
}

// Locale returns the effective locale of the request.
func Locale(r *web.Request) string {
	if r == nil {
		return corelang.DefaultLocale()
	}
	if v := corelang.LocaleFromContext(r.Context()); v != "" {
		return corelang.NormalizeLocale(v)
	}
	return corelang.DetectLocale(r)
}

// RandomHex returns n random bytes as lowercase hex.
func RandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// RandomBytes returns n cryptographically random bytes.
func RandomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func Truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max]
}

// SecretBox implements PHP sodium_crypto_secretbox compatible reversible
// credential encryption with the "enc:v1:{base64(nonce+cipher)}" format.
// libsodium crypto_secretbox is XSalsa20-Poly1305, identical to
// golang.org/x/crypto/nacl/secretbox.
type SecretBox struct{}

const secretPrefix = "enc:v1:"

func secretKey() ([32]byte, error) {
	var key [32]byte
	raw := strings.TrimSpace(os.Getenv("AI_SECRET_KEY"))
	if raw != "" {
		if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
			copy(key[:], decoded)
			return key, nil
		}
		sum := sha256Sum(raw)
		copy(key[:], sum[:])
		return key, nil
	}
	// .env fallback: workers may start before the key was appended to .env.
	for _, name := range envCandidates() {
		if value := readEnvFile(name, "AI_SECRET_KEY"); value != "" {
			if decoded, err := base64.StdEncoding.DecodeString(value); err == nil && len(decoded) == 32 {
				copy(key[:], decoded)
				return key, nil
			}
			sum := sha256Sum(value)
			copy(key[:], sum[:])
			return key, nil
		}
	}
	return key, ErrSecretMissing
}

func envCandidates() []string {
	cwd, _ := os.Getwd()
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	add(filepath.Join(cwd, ".env"))
	add(filepath.Join(cwd, "..", ".env"))
	add(filepath.Join(cwd, "..", "..", ".env"))
	if base := os.Getenv("MADONG_BASE"); base != "" {
		add(filepath.Join(base, ".env"))
	}
	return out
}

func readEnvFile(file, name string) string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, name+"=") {
			continue
		}
		v := strings.TrimSpace(strings.TrimPrefix(line, name+"="))
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		return strings.TrimSpace(v)
	}
	return ""
}

func (SecretBox) Generate() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", ErrSecretMissing
	}
	return base64.StdEncoding.EncodeToString(key), nil
}

func (SecretBox) Encrypt(plain string) (string, error) {
	key, err := secretKey()
	if err != nil {
		return "", err
	}
	var nonce [24]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	cipher := secretbox.Seal(nil, []byte(plain), &nonce, &key)
	return secretPrefix + base64.StdEncoding.EncodeToString(append(nonce[:], cipher...)), nil
}

func (SecretBox) Decrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, secretPrefix) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, secretPrefix))
	if err != nil || len(raw) < 24 {
		return "", fmt.Errorf("invalid cipher")
	}
	key, err := secretKey()
	if err != nil {
		return "", err
	}
	var nonce [24]byte
	copy(nonce[:], raw[:24])
	plain, ok := secretbox.Open(nil, raw[24:], &nonce, &key)
	if !ok {
		return "", fmt.Errorf("invalid cipher")
	}
	return string(plain), nil
}

func (SecretBox) Mask(plain string) string {
	if plain == "" {
		return ""
	}
	if len(plain) <= 7 {
		return strings.Repeat("*", len(plain))
	}
	return plain[:3] + "****" + plain[len(plain)-4:]
}

func (SecretBox) IsCipher(value string) bool {
	return strings.HasPrefix(value, secretPrefix)
}

// InputAll merges URL query parameters and the JSON/form body into one map,
// mirroring PHP support\Request::all() plus rawBody JSON fallback.
func InputAll(r *web.Request) map[string]any {
	out := map[string]any{}
	if r == nil {
		return out
	}
	for key, values := range r.URL.Query() {
		if len(values) > 0 {
			out[key] = values[len(values)-1]
		}
	}
	if r.Body == nil || r.Body == http.NoBody {
		delete(out, "_method")
		return out
	}
	var body map[string]any
	if err := r.JSONInto(&body); err == nil {
		for key, value := range body {
			out[key] = value
		}
	} else if raw, err := r.PeekBody(8 << 20); err == nil && len(raw) > 0 {
		if values, err := url.ParseQuery(string(raw)); err == nil {
			for key, vals := range values {
				if len(vals) > 0 {
					out[key] = vals[len(vals)-1]
				}
			}
		}
	}
	delete(out, "_method")
	return out
}

func StrOf(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case bool:
		return strconv.FormatBool(x)
	default:
		rv := reflect.ValueOf(v)
		for rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return ""
			}
			rv = rv.Elem()
		}
		if rv.Kind() == reflect.String {
			return rv.String()
		}
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(b)
	}
}

func IntOf(v any) int { return int(Int64Of(v)) }

func Int64Of(v any) int64 {
	switch x := v.(type) {
	case nil:
		return 0
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case float32:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	case bool:
		if x {
			return 1
		}
		return 0
	default:
		rv := reflect.ValueOf(v)
		for rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return 0
			}
			rv = rv.Elem()
		}
		if rv.CanInt() {
			return rv.Int()
		}
		if rv.CanUint() {
			return int64(rv.Uint())
		}
		if rv.Kind() == reflect.String {
			n, _ := strconv.ParseInt(strings.TrimSpace(rv.String()), 10, 64)
			return n
		}
		return 0
	}
}

func BoolOf(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || strings.EqualFold(x, "true") || strings.EqualFold(x, "on")
	default:
		return Int64Of(v) != 0
	}
}

func MapOf(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func SliceOf(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func ToInt64Slice(v any) []int64 {
	var out []int64
	for _, item := range SliceOf(v) {
		if n := Int64Of(item); n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func JSONString(v any) string {
	if v == nil || v == "" {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func ParseJSON(raw string, dst any) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.Unmarshal([]byte(raw), dst)
}

func NowUnix() int64 { return time.Now().Unix() }

func TimeTS(v any) *int64 {
	if v == nil || v == "" {
		return nil
	}
	if n := Int64Of(v); n != 0 {
		return &n
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, StrOf(v)); err == nil {
			n := t.Unix()
			return &n
		}
	}
	return nil
}

func sha256Sum(s string) [32]byte {
	sum := sha256.Sum256([]byte(s))
	return sum
}

// Package files' storage layer abstracts the object storage drivers behind
// sys_config's code=upload mode row (local / oss / cos / qiniu / s3). Cloud
// drivers use provider HTTP signatures implemented with the standard library
// only, matching the PHP OSS/COS/Qiniu/S3 adapters' config keys and URL rules.
package files

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StorageDriver is one configured upload backend. Object keys are relative
// POSIX paths (dirname/sub_dir/hash.ext); local maps them under StorageRoot,
// cloud adapters use them as object keys.
type StorageDriver interface {
	Mode() string
	Space() string // default (public) or private
	Dirname() string
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Delete(ctx context.Context, key string) error
	// Exists reports whether the object is actually present in the backend.
	// A missing object returns (false, nil); transport/auth failures return err.
	Exists(ctx context.Context, key string) (bool, error)
	// PublicURL is the canonical access address for a public object.
	PublicURL(key string) string
	// SignedURL returns a temporary signed URL for private cloud objects;
	// local and public spaces return PublicURL unchanged.
	SignedURL(key string, ttl time.Duration) (string, error)
	// ObjectPath is the sys_upload.path value for uploaded objects.
	ObjectPath(key string) string
}

type driverOptions struct {
	mode    string
	space   string
	dirname string
	domain  string
	host    string // host used by fullURL() for local mode
	values  map[string]any
}

func (o driverOptions) str(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(textOf(o.values[key])); value != "" {
			return value
		}
	}
	return ""
}

func (o driverOptions) boolean(key string) bool {
	value, ok := o.values[key]
	if !ok || value == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(fmt.Sprint(value))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

// newStorageDriver resolves the active mode and its sys_config row. Unknown
// modes or missing config rows are rejected before any upload starts.
func newStorageDriver(ctx context.Context, mode, host string) (StorageDriver, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "local"
	}

	values := fetchConfigMap(ctx, mode)
	if mode != "local" && len(values) == 0 {
		return nil, fmt.Errorf("缺少%s存储配置", mode)
	}

	return newDriverFromOptions(mode, host, values)
}

func newDriverFromOptions(mode, host string, values map[string]any) (StorageDriver, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "local"
	}
	if values == nil {
		values = map[string]any{}
	}

	raw := driverOptions{values: values}
	space := "default"
	if mode != "local" && raw.boolean("is_private") {
		space = "private"
	}

	opts := driverOptions{
		mode:    mode,
		space:   space,
		dirname: strings.Trim(raw.str("dirname", "root_dir"), "/\\"),
		domain:  strings.TrimSuffix(raw.str("domain"), "/"),
		host:    host,
		values:  values,
	}

	switch mode {
	case "local":
		return localDriver{driverOptions: opts, root: StorageRoot}, nil
	case "oss":
		return ossDriver{opts}, nil
	case "cos":
		return cosDriver{opts}, nil
	case "qiniu":
		return qiniuDriver{opts}, nil
	case "s3":
		return s3Driver{opts}, nil
	default:
		return nil, fmt.Errorf("不支持的存储类型:%s", mode)
	}
}

// joinObjectKey builds "{dirname}/{sub}/{filename}" after dropping empty
// segments and duplicate slashes (PHP StoragePathResolver::joinPaths).
func joinObjectKey(segments ...string) string {
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		segment = strings.Trim(strings.ReplaceAll(segment, "\\", "/"), "/")
		if segment != "" && !hasTraversalSegment(segment) {
			parts = append(parts, segment)
		}
	}
	return strings.Join(parts, "/")
}

var cloudHTTPClient = &http.Client{Timeout: 60 * time.Second}

func doCloudRequest(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) error {
	ok, err := doCloudExists(ctx, method, rawURL, headers, body, http.StatusNotFound)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("对象存储响应异常 %s %s: HTTP 404", method, rawURL)
	}
	return nil
}

// doCloudExists returns (true, nil) on any 2xx response, (false, nil) on the
// configured "object missing" statuses, and an error on other failures. The
// rawURL is intentionally omitted from error text on signed URLs to avoid
// leaking query signatures into logs.
func doCloudExists(ctx context.Context, method, rawURL string, headers map[string]string, body []byte, missingCodes ...int) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := cloudHTTPClient.Do(req)
	if err != nil {
		return false, fmt.Errorf("对象存储请求失败 %s: %w", method, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, nil
	}
	for _, code := range missingCodes {
		if resp.StatusCode == code {
			return false, nil
		}
	}
	message, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return false, fmt.Errorf("对象存储响应异常 %s: HTTP %d %s", method, resp.StatusCode, strings.TrimSpace(string(message)))
}

func hmacSHA1(key, data []byte) []byte {
	mac := hmac.New(sha1.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func sha1Hex(data []byte) string {
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func base64Std(data []byte) string { return base64.StdEncoding.EncodeToString(data) }
func base64URL(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func rfc1123GMT(t time.Time) string { return t.UTC().Format(http.TimeFormat) }
func amzDate(t time.Time) string    { return t.UTC().Format("20060102T150405Z") }
func shortDate(t time.Time) string  { return t.UTC().Format("20060102") }

// localDriver writes under StorageRoot; behavior is unchanged by the cloud
// adapters (root_dir/dirname/domain from sys_config code=local, /upload URLs).
type localDriver struct {
	driverOptions
	root string
}

func (d localDriver) Mode() string                 { return "local" }
func (d localDriver) Space() string                { return "default" }
func (d localDriver) Dirname() string              { return d.dirname }
func (d localDriver) ObjectPath(key string) string { return d.root + "/" + key }
func (d localDriver) PublicURL(key string) string {
	return fullURL(d.host, d.domain+"/"+key)
}
func (d localDriver) SignedURL(key string, _ time.Duration) (string, error) {
	return d.PublicURL(key), nil
}
func (d localDriver) Put(_ context.Context, key string, data []byte, _ string) error {
	target := filepath.Join(d.root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}
func (d localDriver) Exists(_ context.Context, key string) (bool, error) {
	root := filepath.ToSlash(filepath.Clean(d.root))
	clean := filepath.ToSlash(filepath.Clean(root + "/" + strings.TrimPrefix(strings.ReplaceAll(key, "\\", "/"), "/")))
	if !strings.HasPrefix(strings.ToLower(clean), strings.ToLower(root)+"/") {
		return false, errors.New("本地资源路径非法: " + key)
	}
	info, err := os.Stat(clean)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !info.IsDir(), nil
}
func (d localDriver) Delete(_ context.Context, key string) error {
	root := filepath.ToSlash(filepath.Clean(d.root))
	key = strings.TrimSpace(strings.ReplaceAll(key, "\\", "/"))
	var candidates []string
	switch {
	case strings.HasPrefix(key, "/"):
		candidates = append(candidates, root+key)
	case filepath.IsAbs(key) || driveLetterPattern.MatchString(strings.ReplaceAll(key, "\\", "/")) ||
		strings.HasPrefix(strings.ToLower(key), strings.ToLower(root)+"/"):
		candidates = append(candidates, key)
	default:
		candidates = append(candidates, root+"/"+key)
	}
	for _, candidate := range candidates {
		clean := filepath.ToSlash(filepath.Clean(candidate))
		if strings.HasPrefix(strings.ToLower(clean), strings.ToLower(root)+"/") {
			if err := os.Remove(clean); err != nil && !os.IsNotExist(err) {
				return err
			}
			return nil
		}
	}
	return errors.New("本地资源路径非法: " + key)
}

// requireFields returns a clear configuration error naming missing keys.
func requireFields(opts driverOptions, fields ...string) error {
	missing := make([]string, 0, len(fields))
	for _, field := range fields {
		if opts.str(field) == "" {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s存储配置不完整，缺少: %s", opts.mode, strings.Join(missing, ", "))
	}
	return nil
}

// splitEndpoint normalizes a user-supplied endpoint or domain into scheme and
// host (without path/query), defaulting to https.
func splitEndpoint(raw string) (scheme, host string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "https", ""
	}
	switch {
	case strings.HasPrefix(raw, "//"):
		raw = "https:" + raw
	case !strings.Contains(raw, "://"):
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "https", ""
	}
	scheme = parsed.Scheme
	if scheme != "http" {
		scheme = "https"
	}
	return scheme, parsed.Host
}

// readUploadBytes reads a temporary multipart upload either from its path or
// via the provided opener, for both local and cloud drivers.
func readUploadBytes(file UploadFile) ([]byte, error) {
	if file.Path != "" {
		return os.ReadFile(file.Path)
	}
	if file.Open == nil {
		return nil, errors.New("未找到符合条件的文件资源")
	}
	handle, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer handle.Close()
	return io.ReadAll(handle)
}

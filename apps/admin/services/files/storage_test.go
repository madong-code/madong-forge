package files

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"madong/apps/shared/models"
)

func stringPtr(s string) *string { return &s }

type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = t.target.Host
	return t.base.RoundTrip(clone)
}

func withCloudServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		server.Close()
		cloudHTTPClient = &http.Client{Timeout: 60 * time.Second}
	})
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	cloudHTTPClient = &http.Client{Timeout: 10 * time.Second, Transport: rewriteTransport{target: target, base: http.DefaultTransport}}
	return server
}

func TestNewDriverFromOptions(t *testing.T) {
	for _, mode := range []string{"local", "oss", "cos", "qiniu", "s3", ""} {
		driver, err := newDriverFromOptions(mode, "example.com", map[string]any{
			"dirname": "/uploads/", "domain": "https://cdn.example.com/", "is_private": true,
		})
		if err != nil {
			t.Fatalf("mode=%q: %v", mode, err)
		}
		if driver.Dirname() != "uploads" {
			t.Fatalf("mode=%q dirname=%q", mode, driver.Dirname())
		}
		if mode == "local" && driver.Space() != "default" {
			t.Fatalf("local driver must stay public")
		}
		if mode != "" && mode != "local" && driver.Space() != "private" {
			t.Fatalf("mode=%q space=%q", mode, driver.Space())
		}
		if strings.HasSuffix(driver.PublicURL("a.png"), "/") {
			t.Fatalf("trailing slash leaked into domain")
		}
	}

	if _, err := newDriverFromOptions("ftp", "", nil); err == nil {
		t.Fatal("expected unsupported mode error")
	}
}

func TestJoinObjectKey(t *testing.T) {
	got := joinObjectKey("/upload/", "\\sub\\dir\\", "hash.png")
	if got != "upload/sub/dir/hash.png" {
		t.Fatalf("got %q", got)
	}
	if got := joinObjectKey("upload", "../escape", "a.png"); got != "upload/a.png" {
		t.Fatalf("traversal segment survived: %q", got)
	}
}

func TestLocalDriver(t *testing.T) {
	root := t.TempDir()
	base, err := newDriverFromOptions("local", "example.com", map[string]any{
		"dirname": "upload", "domain": "http://127.0.0.1:8500",
	})
	if err != nil {
		t.Fatal(err)
	}
	driver := base.(localDriver)
	driver.root = root
	key := "upload/image/abc.png"
	if err := driver.Put(context.Background(), key, []byte("png"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if got := driver.ObjectPath(key); got != root+"/"+key {
		t.Fatalf("ObjectPath=%q", got)
	}
	if got := driver.PublicURL(key); got != "http://127.0.0.1:8500/"+key {
		t.Fatalf("PublicURL=%q", got)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); err != nil {
		t.Fatal(err)
	}
	if err := driver.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if err := driver.Delete(context.Background(), "../../etc/passwd"); err == nil {
		t.Fatal("expected traversal rejection")
	}

	relative, err := newDriverFromOptions("local", "example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := relative.PublicURL(key); got != "//example.com/"+key {
		t.Fatalf("protocol-relative URL=%q", got)
	}
}

func TestOSSDriver(t *testing.T) {
	var seen struct {
		putAuth string
		putMD5  string
		delAuth string
		putBody []byte
		putPath string
		delPath string
		date    string
	}
	withCloudServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.Method {
		case http.MethodPut:
			seen.putAuth = r.Header.Get("Authorization")
			seen.putMD5 = r.Header.Get("Content-MD5")
			seen.date = r.Header.Get("Date")
			seen.putPath = r.URL.Path
			seen.putBody, _ = io.ReadAll(r.Body)
		case http.MethodDelete:
			seen.delAuth = r.Header.Get("Authorization")
			seen.delPath = r.URL.Path
		}
	})

	serverURL, _ := url.Parse(cloudHTTPClient.Transport.(rewriteTransport).target.String())
	driver, err := newDriverFromOptions("oss", "", map[string]any{
		"accessKeyId": "AKID", "accessKeySecret": "SECRET", "bucket": "my-bucket",
		"endpoint": serverURL.Host, "domain": "https://cdn.example.com/", "dirname": "upload", "is_private": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "upload/image/a.png"
	payload := []byte("hello")
	if err := driver.Put(context.Background(), key, payload, "image/png"); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(payload)
	wantMD5 := base64.StdEncoding.EncodeToString(sum[:])
	if seen.putMD5 != wantMD5 {
		t.Fatalf("Content-MD5=%q want %q", seen.putMD5, wantMD5)
	}
	wantSign := base64.StdEncoding.EncodeToString(hmacSHA1([]byte("SECRET"), []byte(
		"PUT\n"+wantMD5+"\nimage/png\n"+seen.date+"\n/my-bucket/"+key)))
	if seen.putAuth != "OSS AKID:"+wantSign {
		t.Fatalf("OSS Authorization=%q", seen.putAuth)
	}
	if !bytes.Equal(seen.putBody, payload) || seen.putPath != "/"+key {
		t.Fatalf("unexpected put body/path: %q %q", seen.putBody, seen.putPath)
	}

	if err := driver.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if seen.delPath != "/"+key || !strings.HasPrefix(seen.delAuth, "OSS AKID:") {
		t.Fatalf("unexpected delete: %q %q", seen.delPath, seen.delAuth)
	}

	signed, err := driver.SignedURL(key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "cdn.example.com" || parsed.Path != "/"+key {
		t.Fatalf("signed URL=%q", signed)
	}
	expires := parsed.Query().Get("Expires")
	query := url.Values{}
	query.Set("OSSAccessKeyId", "AKID")
	query.Set("Expires", expires)
	if parsed.Query().Get("Signature") != base64.StdEncoding.EncodeToString(hmacSHA1([]byte("SECRET"), []byte(
		"GET\n\n\n"+expires+"\n/my-bucket/"+key))) {
		t.Fatalf("bad OSS signed URL signature: %q", signed)
	}
	_ = query
}

func TestCOSDriver(t *testing.T) {
	var seen struct {
		putAuth string
		delAuth string
		putPath string
	}
	withCloudServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.Method {
		case http.MethodPut:
			seen.putAuth = r.Header.Get("Authorization")
			seen.putPath = r.URL.Path
		case http.MethodDelete:
			seen.delAuth = r.Header.Get("Authorization")
		}
	})
	serverURL, _ := url.Parse(cloudHTTPClient.Transport.(rewriteTransport).target.String())
	driver, err := newDriverFromOptions("cos", "", map[string]any{
		"secretId": "SID", "secretKey": "SKEY", "bucket": "my-bucket",
		"endpoint": serverURL.Host, "domain": "https://cos.example.com/", "dirname": "upload", "is_private": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "upload/image/a.png"
	if err := driver.Put(context.Background(), key, []byte("hello"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen.putAuth, "q-sign-algorithm=sha1") || !strings.Contains(seen.putAuth, "q-ak=SID") || seen.putPath != "/"+key {
		t.Fatalf("COS put auth=%q path=%q", seen.putAuth, seen.putPath)
	}
	if err := driver.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen.delAuth, "q-sign-algorithm=sha1") {
		t.Fatalf("COS delete auth=%q", seen.delAuth)
	}

	signed, err := driver.SignedURL(key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	keyTime := parsed.Query().Get("q-sign-time")
	signKey := hmacSHA1([]byte("SKEY"), []byte(keyTime))
	httpString := "get\n/" + key + "\n\nhost=cos.example.com\n"
	stringToSign := "sha1\n" + keyTime + "\n" + sha1Hex([]byte(httpString)) + "\n"
	want := hex.EncodeToString(hmacSHA1(signKey, []byte(stringToSign)))
	if parsed.Query().Get("q-signature") != want || parsed.Host != "cos.example.com" {
		t.Fatalf("COS signed URL=%q want signature %q", signed, want)
	}
}

func TestQiniuDriver(t *testing.T) {
	var seen struct {
		uploadBody string
		deletePath string
		auth       string
	}
	withCloudServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/":
			body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			seen.uploadBody = string(body)
			_, _ = w.Write([]byte(`{"key":"upload/image/a.png"}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/delete/"):
			seen.deletePath = r.URL.Path
			seen.auth = r.Header.Get("Authorization")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	driver, err := newDriverFromOptions("qiniu", "", map[string]any{
		"accessKey": "AK", "secretKey": "SK", "bucket": "my-bucket",
		"domain": "https://qiniu.example.com/", "dirname": "upload", "is_private": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "upload/image/a.png"
	if err := driver.Put(context.Background(), key, []byte("hello"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen.uploadBody, `name="token"`) || !strings.Contains(seen.uploadBody, "\r\n\r\nAK:") ||
		!strings.Contains(seen.uploadBody, "\r\n\r\n"+key+"\r\n") {
		t.Fatalf("unexpected qiniu upload body: %q", seen.uploadBody)
	}

	if err := driver.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString([]byte("my-bucket:" + key))
	if seen.deletePath != "/delete/"+encoded {
		t.Fatalf("delete path=%q", seen.deletePath)
	}
	wantSign := base64.RawURLEncoding.EncodeToString(hmacSHA1([]byte("SK"), []byte("/delete/"+encoded+"\n")))
	if seen.auth != "QBox AK:"+wantSign {
		t.Fatalf("QBox auth=%q", seen.auth)
	}

	signed, err := driver.SignedURL(key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	target := parsed.Scheme + "://" + parsed.Host + parsed.Path + "?e=" + parsed.Query().Get("e")
	if parsed.Query().Get("token") != "AK:"+base64.RawURLEncoding.EncodeToString(hmacSHA1([]byte("SK"), []byte(target))) {
		t.Fatalf("qiniu signed URL=%q", signed)
	}
}

func TestS3Driver(t *testing.T) {
	var seen struct {
		putAuth    string
		putHash    string
		putPath    string
		deleteAuth string
	}
	withCloudServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.Method {
		case http.MethodPut:
			seen.putAuth = r.Header.Get("Authorization")
			seen.putHash = r.Header.Get("X-Amz-Content-Sha256")
			seen.putPath = r.URL.Path
		case http.MethodDelete:
			seen.deleteAuth = r.Header.Get("Authorization")
		}
	})
	serverURL, _ := url.Parse(cloudHTTPClient.Transport.(rewriteTransport).target.String())
	driver, err := newDriverFromOptions("s3", "", map[string]any{
		"key": "AK", "secret": "SK", "bucket": "my-bucket", "region": "us-east-1",
		"endpoint": serverURL.Host, "domain": "https://s3.example.com/", "dirname": "upload", "is_private": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "upload/image/a.png"
	payload := []byte("hello")
	if err := driver.Put(context.Background(), key, payload, "image/png"); err != nil {
		t.Fatal(err)
	}
	if seen.putPath != "/my-bucket/"+key || seen.putHash != sha256Hex(payload) {
		t.Fatalf("S3 put path=%q hash=%q", seen.putPath, seen.putHash)
	}
	if !strings.HasPrefix(seen.putAuth, "AWS4-HMAC-SHA256 Credential=AK/") || !strings.Contains(seen.putAuth, "Signature=") {
		t.Fatalf("S3 put auth=%q", seen.putAuth)
	}
	if err := driver.Delete(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(seen.deleteAuth, "AWS4-HMAC-SHA256 Credential=AK/") {
		t.Fatalf("S3 delete auth=%q", seen.deleteAuth)
	}

	signed, err := driver.SignedURL(key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "s3.example.com" || parsed.Path != "/"+key || parsed.Query().Get("X-Amz-SignedHeaders") != "host" {
		t.Fatalf("S3 signed URL=%q", signed)
	}
	if len(parsed.Query().Get("X-Amz-Signature")) != 64 {
		t.Fatalf("S3 signature missing: %q", signed)
	}
}

func TestDriverExists(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	localBase, err := newDriverFromOptions("local", "example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	local := localBase.(localDriver)
	local.root = root
	key := "upload/image/a.png"
	if ok, err := local.Exists(ctx, key); err != nil || ok {
		t.Fatalf("empty local Exists=(%v,%v)", ok, err)
	}
	if err := local.Put(ctx, key, []byte("x"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if ok, err := local.Exists(ctx, key); err != nil || !ok {
		t.Fatalf("written local Exists=(%v,%v)", ok, err)
	}
	if _, err := local.Exists(ctx, "../../etc/passwd"); err == nil {
		t.Fatal("expected local traversal rejection")
	}

	qiniuStat := "/stat/" + base64.RawURLEncoding.EncodeToString([]byte("my-bucket:"+key))
	withCloudServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/stat/"):
			if r.URL.Path == qiniuStat {
				w.WriteHeader(http.StatusOK)
			} else {
				w.WriteHeader(612)
			}
		case strings.HasSuffix(r.URL.Path, "/"+key):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	serverURL, _ := url.Parse(cloudHTTPClient.Transport.(rewriteTransport).target.String())
	configs := map[string]map[string]any{
		"oss": {
			"accessKeyId": "AK", "accessKeySecret": "SK", "bucket": "my-bucket",
			"endpoint": serverURL.Host, "domain": "https://cdn.example.com",
		},
		"cos": {
			"secretId": "SID", "secretKey": "SKEY", "bucket": "my-bucket",
			"endpoint": serverURL.Host, "domain": "https://cos.example.com",
		},
		"qiniu": {
			"accessKey": "AK", "secretKey": "SK", "bucket": "my-bucket",
			"domain": "https://qiniu.example.com",
		},
		"s3": {
			"key": "AK", "secret": "SK", "bucket": "my-bucket", "region": "us-east-1",
			"endpoint": serverURL.Host, "domain": "https://s3.example.com",
		},
	}
	for mode, values := range configs {
		driver, err := newDriverFromOptions(mode, "", values)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if ok, err := driver.Exists(ctx, key); err != nil || !ok {
			t.Fatalf("%s existing object Exists=(%v,%v)", mode, ok, err)
		}
		if ok, err := driver.Exists(ctx, "upload/image/missing.png"); err != nil || ok {
			t.Fatalf("%s missing object Exists=(%v,%v)", mode, ok, err)
		}
	}
}

func TestMissingCloudCredentials(t *testing.T) {
	for _, mode := range []string{"oss", "cos", "qiniu", "s3"} {
		driver, err := newDriverFromOptions(mode, "", map[string]any{"bucket": "b"})
		if err != nil {
			t.Fatal(err)
		}
		if err := driver.Put(context.Background(), "upload/a.txt", []byte("x"), "text/plain"); err == nil {
			t.Fatalf("%s should reject incomplete credentials", mode)
		}
	}
}

func TestNormalizeStorageKey(t *testing.T) {
	cases := []struct {
		raw, prefix, cdnHost, want string
		ok                         bool
	}{
		{"/upload/image/a.png", "upload", "cdn.example.com", "upload/image/a.png", true},
		{"upload/image/a.png", "upload", "cdn.example.com", "upload/image/a.png", true},
		{"https://cdn.example.com/upload/image/a.png", "upload", "cdn.example.com", "upload/image/a.png", true},
		{"//cdn.example.com/upload/image/a.png", "upload", "cdn.example.com", "upload/image/a.png", true},
		{"https://evil.com/upload/image/a.png", "upload", "cdn.example.com", "", false},
		{"/other/image/a.png", "upload", "cdn.example.com", "", false},
		{"/upload/../secret.png", "upload", "cdn.example.com", "", false},
		{"/upload/a.png?sign=x", "upload", "cdn.example.com", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeStorageKey(tc.raw, tc.prefix, tc.cdnHost)
		if ok != tc.ok || got != tc.want {
			t.Errorf("normalizeStorageKey(%q) = (%q,%v) want (%q,%v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestResolveWithDriver(t *testing.T) {
	public, err := newDriverFromOptions("oss", "", map[string]any{
		"accessKeyId": "AK", "accessKeySecret": "SK", "bucket": "b",
		"endpoint": "oss-cn-hangzhou.aliyuncs.com", "domain": "https://cdn.example.com", "dirname": "upload",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := resolveWithDriver(public, "/upload/image/a.png", time.Minute); !ok || got != "https://cdn.example.com/upload/image/a.png" {
		t.Fatalf("public resolve=(%q,%v)", got, ok)
	}
	if _, ok := resolveWithDriver(public, "/other/a.png", time.Minute); ok {
		t.Fatal("foreign prefix should be rejected")
	}
	if _, ok := resolveWithDriver(public, "https://evil.com/upload/image/a.png", time.Minute); ok {
		t.Fatal("foreign host should be rejected")
	}

	private, err := newDriverFromOptions("oss", "", map[string]any{
		"accessKeyId": "AK", "accessKeySecret": "SK", "bucket": "b",
		"endpoint": "oss-cn-hangzhou.aliyuncs.com", "domain": "https://cdn.example.com",
		"dirname": "upload", "is_private": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := resolveWithDriver(private, "https://cdn.example.com/upload/image/a.png", time.Minute)
	if !ok || !strings.HasPrefix(got, "https://cdn.example.com/upload/image/a.png?") || !strings.Contains(got, "OSSAccessKeyId=AK") {
		t.Fatalf("private resolve=(%q,%v)", got, ok)
	}
}

func TestCloudObjectKey(t *testing.T) {
	row := &models.Upload{
		BasePath: stringPtr("/upload/image/a.png"),
		Path:     stringPtr("oss://my-bucket/upload/image/a.png"),
	}
	if got := cloudObjectKey(row); got != "upload/image/a.png" {
		t.Fatalf("got %q", got)
	}
	row.BasePath = nil
	if got := cloudObjectKey(row); got != "upload/image/a.png" {
		t.Fatalf("fallback got %q", got)
	}
	row.Path = stringPtr("oss://my-bucket/../secret.png")
	if got := cloudObjectKey(row); got != "" {
		t.Fatalf("traversal survived: %q", got)
	}
}

func TestReadUploadBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(path, []byte("from-path"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := readUploadBytes(UploadFile{Path: path})
	if err != nil || string(data) != "from-path" {
		t.Fatalf("from path: %q %v", data, err)
	}
	data, err = readUploadBytes(UploadFile{Open: func() (*os.File, error) { return os.Open(path) }})
	if err != nil || string(data) != "from-path" {
		t.Fatalf("from opener: %q %v", data, err)
	}
}

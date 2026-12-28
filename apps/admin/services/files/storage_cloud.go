package files

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Aliyun OSS (signature V1)
// ---------------------------------------------------------------------------

type ossDriver struct{ driverOptions }

func (d ossDriver) Mode() string    { return "oss" }
func (d ossDriver) Space() string   { return d.driverOptions.space }
func (d ossDriver) Dirname() string { return d.dirname }
func (d ossDriver) ObjectPath(key string) string {
	return "oss://" + d.str("bucket") + "/" + key
}
func (d ossDriver) endpointURL() string {
	scheme, host := splitEndpoint(d.str("endpoint"))
	if host == "" {
		scheme, host = splitEndpoint(d.domain)
	}
	bucket := d.str("bucket")
	if host == "" {
		host = "oss-cn-hangzhou.aliyuncs.com"
	}
	if bucket != "" && !strings.HasPrefix(host, bucket+".") {
		host = bucket + "." + host
	}
	return scheme + "://" + host
}
func (d ossDriver) PublicURL(key string) string {
	if d.domain != "" {
		return d.domain + "/" + escapeObjectPath(key)
	}
	return d.endpointURL() + "/" + escapeObjectPath(key)
}
func (d ossDriver) signature(method, contentMD5, contentType, date, key string) string {
	resource := "/" + strings.Trim(d.str("bucket"), "/") + "/" + strings.TrimPrefix(key, "/")
	stringToSign := method + "\n" + contentMD5 + "\n" + contentType + "\n" + date + "\n" + resource
	return base64Std(hmacSHA1([]byte(d.str("accessKeySecret")), []byte(stringToSign)))
}
func (d ossDriver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if err := requireFields(d.driverOptions, "accessKeyId", "accessKeySecret", "bucket", "endpoint"); err != nil {
		return err
	}
	sum := md5.Sum(data)
	contentMD5 := base64Std(sum[:])
	date := rfc1123GMT(time.Now())
	authorization := "OSS " + d.str("accessKeyId") + ":" + d.signature("PUT", contentMD5, contentType, date, key)
	return doCloudRequest(ctx, http.MethodPut, d.endpointURL()+"/"+escapeObjectPath(key), map[string]string{
		"Date":          date,
		"Content-MD5":   contentMD5,
		"Content-Type":  contentType,
		"Authorization": authorization,
	}, data)
}
func (d ossDriver) Exists(ctx context.Context, key string) (bool, error) {
	if err := requireFields(d.driverOptions, "accessKeyId", "accessKeySecret", "bucket", "endpoint"); err != nil {
		return false, err
	}
	date := rfc1123GMT(time.Now())
	authorization := "OSS " + d.str("accessKeyId") + ":" + d.signature("HEAD", "", "", date, key)
	return doCloudExists(ctx, http.MethodHead, d.endpointURL()+"/"+escapeObjectPath(key), map[string]string{
		"Date":          date,
		"Authorization": authorization,
	}, nil, http.StatusNotFound)
}
func (d ossDriver) Delete(ctx context.Context, key string) error {
	if err := requireFields(d.driverOptions, "accessKeyId", "accessKeySecret", "bucket", "endpoint"); err != nil {
		return err
	}
	date := rfc1123GMT(time.Now())
	authorization := "OSS " + d.str("accessKeyId") + ":" + d.signature("DELETE", "", "", date, key)
	return doCloudRequest(ctx, http.MethodDelete, d.endpointURL()+"/"+escapeObjectPath(key), map[string]string{
		"Date":          date,
		"Authorization": authorization,
	}, nil)
}
func (d ossDriver) SignedURL(key string, ttl time.Duration) (string, error) {
	if d.Space() != "private" {
		return d.PublicURL(key), nil
	}
	if err := requireFields(d.driverOptions, "accessKeyId", "accessKeySecret", "bucket", "domain", "endpoint"); err != nil {
		return "", err
	}
	expires := strconv.FormatInt(time.Now().Add(signedURLTTL(ttl)).Unix(), 10)
	resource := "/" + strings.Trim(d.str("bucket"), "/") + "/" + strings.TrimPrefix(key, "/")
	stringToSign := "GET\n\n\n" + expires + "\n" + resource
	signature := base64Std(hmacSHA1([]byte(d.str("accessKeySecret")), []byte(stringToSign)))
	query := url.Values{
		"OSSAccessKeyId": {d.str("accessKeyId")},
		"Expires":        {expires},
		"Signature":      {signature},
	}
	return d.PublicURL(key) + "?" + query.Encode(), nil
}

// ---------------------------------------------------------------------------
// Tencent COS (sha1 signature)
// ---------------------------------------------------------------------------

type cosDriver struct{ driverOptions }

func (d cosDriver) Mode() string    { return "cos" }
func (d cosDriver) Space() string   { return d.driverOptions.space }
func (d cosDriver) Dirname() string { return d.dirname }
func (d cosDriver) ObjectPath(key string) string {
	return "cos://" + d.str("bucket") + "/" + key
}
func (d cosDriver) host() string {
	if _, h := splitEndpoint(d.str("endpoint")); h != "" {
		return h
	}
	region := d.str("region")
	if region == "" {
		region = "ap-shanghai"
	}
	return d.str("bucket") + ".cos." + region + ".myqcloud.com"
}
func (d cosDriver) PublicURL(key string) string {
	if d.domain != "" {
		return d.domain + "/" + escapeObjectPath(key)
	}
	return "https://" + d.host() + "/" + escapeObjectPath(key)
}
func (d cosDriver) authorization(method, key, keyTime, host string) string {
	signKey := hmacSHA1([]byte(d.str("secretKey")), []byte(keyTime))
	httpString := strings.ToLower(method) + "\n/" + escapeObjectPath(key) + "\n\nhost=" + host + "\n"
	stringToSign := "sha1\n" + keyTime + "\n" + sha1Hex([]byte(httpString)) + "\n"
	signature := hex.EncodeToString(hmacSHA1(signKey, []byte(stringToSign)))
	escapedTime := url.QueryEscape(keyTime)
	return "q-sign-algorithm=sha1&q-ak=" + url.QueryEscape(d.str("secretId")) +
		"&q-sign-time=" + escapedTime + "&q-key-time=" + escapedTime +
		"&q-header-list=host&q-url-param-list=&q-signature=" + signature
}
func (d cosDriver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	if err := requireFields(d.driverOptions, "secretId", "secretKey", "bucket"); err != nil {
		return err
	}
	host := d.host()
	now := time.Now().Unix()
	keyTime := fmt.Sprintf("%d;%d", now-60, now+600)
	return doCloudRequest(ctx, http.MethodPut, "https://"+host+"/"+escapeObjectPath(key), map[string]string{
		"Content-Type":  contentType,
		"Authorization": d.authorization("put", key, keyTime, host),
	}, data)
}
func (d cosDriver) Exists(ctx context.Context, key string) (bool, error) {
	if err := requireFields(d.driverOptions, "secretId", "secretKey", "bucket"); err != nil {
		return false, err
	}
	host := d.host()
	now := time.Now().Unix()
	keyTime := fmt.Sprintf("%d;%d", now-60, now+600)
	return doCloudExists(ctx, http.MethodHead, "https://"+host+"/"+escapeObjectPath(key), map[string]string{
		"Authorization": d.authorization("head", key, keyTime, host),
	}, nil, http.StatusNotFound)
}
func (d cosDriver) Delete(ctx context.Context, key string) error {
	if err := requireFields(d.driverOptions, "secretId", "secretKey", "bucket"); err != nil {
		return err
	}
	host := d.host()
	now := time.Now().Unix()
	keyTime := fmt.Sprintf("%d;%d", now-60, now+600)
	return doCloudRequest(ctx, http.MethodDelete, "https://"+host+"/"+escapeObjectPath(key), map[string]string{
		"Authorization": d.authorization("delete", key, keyTime, host),
	}, nil)
}
func (d cosDriver) SignedURL(key string, ttl time.Duration) (string, error) {
	if d.Space() != "private" {
		return d.PublicURL(key), nil
	}
	if err := requireFields(d.driverOptions, "secretId", "secretKey", "bucket"); err != nil {
		return "", err
	}
	publicURL := d.PublicURL(key)
	_, downloadHost := splitEndpoint(publicURL)
	if downloadHost == "" {
		downloadHost = d.host()
	}
	now := time.Now().Unix()
	keyTime := fmt.Sprintf("%d;%d", now-60, now+int64(signedURLTTL(ttl).Seconds()))
	return publicURL + "?" + d.authorization("get", key, keyTime, downloadHost), nil
}

// ---------------------------------------------------------------------------
// Qiniu Kodo (upload token + QBox management API)
// ---------------------------------------------------------------------------

type qiniuDriver struct{ driverOptions }

func (d qiniuDriver) Mode() string    { return "qiniu" }
func (d qiniuDriver) Space() string   { return d.driverOptions.space }
func (d qiniuDriver) Dirname() string { return d.dirname }
func (d qiniuDriver) ObjectPath(key string) string {
	return "qiniu://" + d.str("bucket") + "/" + key
}
func (d qiniuDriver) PublicURL(key string) string {
	if d.domain == "" {
		return ""
	}
	return d.domain + "/" + escapeObjectPath(key)
}
func (d qiniuDriver) upHost() string {
	region := strings.TrimSpace(d.str("region"))
	if region == "" || region == "z0" {
		return "https://up.qiniup.com"
	}
	return "https://up-" + region + ".qiniup.com"
}
func (d qiniuDriver) rsHost() string {
	region := strings.TrimSpace(d.str("region"))
	if region == "" || region == "z0" {
		return "https://rs.qiniuapi.com"
	}
	return "https://rs-" + region + ".qiniuapi.com"
}
func (d qiniuDriver) uploadToken() string {
	deadline := time.Now().Add(time.Hour).Unix()
	putPolicy := fmt.Sprintf(`{"scope":%q,"deadline":%d}`, d.str("bucket"), deadline)
	encoded := base64URL([]byte(putPolicy))
	sign := base64URL(hmacSHA1([]byte(d.str("secretKey")), []byte(encoded)))
	return d.str("accessKey") + ":" + sign
}
func (d qiniuDriver) Put(ctx context.Context, key string, data []byte, _ string) error {
	if err := requireFields(d.driverOptions, "accessKey", "secretKey", "bucket", "domain"); err != nil {
		return err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("token", d.uploadToken()); err != nil {
		return err
	}
	if err := writer.WriteField("key", key); err != nil {
		return err
	}
	part, err := writer.CreateFormFile("file", path.Base(key))
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.upHost()+"/", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := cloudHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("七牛上传请求失败: %w", err)
	}
	defer resp.Body.Close()
	var result struct {
		Error string `json:"error"`
		Key   string `json:"key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("七牛上传响应解析失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.Error != "" {
		return fmt.Errorf("七牛上传失败: HTTP %d %s", resp.StatusCode, result.Error)
	}
	return nil
}
func (d qiniuDriver) Exists(ctx context.Context, key string) (bool, error) {
	if err := requireFields(d.driverOptions, "accessKey", "secretKey", "bucket"); err != nil {
		return false, err
	}
	requestPath := "/stat/" + base64URL([]byte(d.str("bucket")+":"+key))
	sign := base64URL(hmacSHA1([]byte(d.str("secretKey")), []byte(requestPath+"\n")))
	return doCloudExists(ctx, http.MethodGet, d.rsHost()+requestPath, map[string]string{
		"Authorization": "QBox " + d.str("accessKey") + ":" + sign,
	}, nil, http.StatusNotFound, 612)
}
func (d qiniuDriver) Delete(ctx context.Context, key string) error {
	if err := requireFields(d.driverOptions, "accessKey", "secretKey", "bucket"); err != nil {
		return err
	}
	requestPath := "/delete/" + base64URL([]byte(d.str("bucket")+":"+key))
	sign := base64URL(hmacSHA1([]byte(d.str("secretKey")), []byte(requestPath+"\n")))
	return doCloudRequest(ctx, http.MethodPost, d.rsHost()+requestPath, map[string]string{
		"Authorization": "QBox " + d.str("accessKey") + ":" + sign,
	}, nil)
}
func (d qiniuDriver) SignedURL(key string, ttl time.Duration) (string, error) {
	base := d.PublicURL(key)
	if d.Space() != "private" {
		return base, nil
	}
	if err := requireFields(d.driverOptions, "accessKey", "secretKey", "bucket", "domain"); err != nil {
		return "", err
	}
	deadline := time.Now().Add(signedURLTTL(ttl)).Unix()
	target := base + "?e=" + strconv.FormatInt(deadline, 10)
	sign := base64URL(hmacSHA1([]byte(d.str("secretKey")), []byte(target)))
	return target + "&token=" + d.str("accessKey") + ":" + sign, nil
}

// ---------------------------------------------------------------------------
// AWS S3 / S3-compatible (SigV4)
// ---------------------------------------------------------------------------

type s3Driver struct{ driverOptions }

func (d s3Driver) Mode() string    { return "s3" }
func (d s3Driver) Space() string   { return d.driverOptions.space }
func (d s3Driver) Dirname() string { return d.dirname }
func (d s3Driver) ObjectPath(key string) string {
	return "s3://" + d.str("bucket") + "/" + key
}
func (d s3Driver) region() string {
	if region := d.str("region"); region != "" {
		return region
	}
	return "us-east-1"
}
func (d s3Driver) endpoint() (scheme, host string, pathStyle bool) {
	if customScheme, customHost := splitEndpoint(d.str("endpoint")); customHost != "" {
		return customScheme, customHost, true
	}
	if d.boolean("use_path_style_endpoint") {
		return "https", "s3." + d.region() + ".amazonaws.com", true
	}
	return "https", d.str("bucket") + ".s3." + d.region() + ".amazonaws.com", false
}
func (d s3Driver) publicEndpoint() (scheme, host string, pathStyle bool) {
	if domainScheme, domainHost := splitEndpoint(d.domain); domainHost != "" {
		return domainScheme, domainHost, false
	}
	return d.endpoint()
}
func (d s3Driver) canonicalURI(key string, pathStyle bool) string {
	if pathStyle {
		return escapeObjectPath(d.str("bucket") + "/" + key)
	}
	return escapeObjectPath(key)
}
func (d s3Driver) PublicURL(key string) string {
	scheme, host, pathStyle := d.publicEndpoint()
	return scheme + "://" + host + "/" + d.canonicalURI(key, pathStyle)
}
func (d s3Driver) signV4(method, canonicalURI, host, payloadHash string, extra map[string]string, query url.Values, now time.Time) string {
	region := d.region()
	date := amzDate(now)
	stamp := shortDate(now)
	scope := stamp + "/" + region + "/s3/aws4_request"

	headers := map[string]string{"host": host}
	for key, value := range extra {
		headers[strings.ToLower(key)] = strings.TrimSpace(value)
	}
	names := make([]string, 0, len(headers))
	for key := range headers {
		names = append(names, key)
	}
	sort.Strings(names)
	canonicalHeaders := ""
	for _, name := range names {
		canonicalHeaders += name + ":" + headers[name] + "\n"
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := method + "\n" + canonicalURI + "\n" + query.Encode() + "\n" +
		canonicalHeaders + "\n" + signedHeaders + "\n" + payloadHash
	stringToSign := "AWS4-HMAC-SHA256\n" + date + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))

	kDate := hmacSHA256([]byte("AWS4"+d.str("secret")), []byte(stamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	return "AWS4-HMAC-SHA256 Credential=" + d.str("key") + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
}
func (d s3Driver) signedRequest(ctx context.Context, method, key string, data []byte, contentType string) error {
	if err := requireFields(d.driverOptions, "key", "secret", "bucket"); err != nil {
		return err
	}
	scheme, host, pathStyle := d.endpoint()
	canonicalURI := d.canonicalURI(key, pathStyle)
	rawURL := scheme + "://" + host + "/" + strings.TrimPrefix(canonicalURI, "/")

	now := time.Now()
	payloadHash := sha256Hex(data)
	extra := map[string]string{
		"X-Amz-Date":           amzDate(now),
		"X-Amz-Content-Sha256": payloadHash,
	}
	if contentType != "" {
		extra["Content-Type"] = contentType
	}
	if acl := d.str("acl"); acl != "" {
		extra["X-Amz-Acl"] = acl
	}
	extra["Authorization"] = d.signV4(method, canonicalURI, host, payloadHash, extra, url.Values{}, now)
	return doCloudRequest(ctx, method, rawURL, extra, data)
}
func (d s3Driver) Exists(ctx context.Context, key string) (bool, error) {
	if err := requireFields(d.driverOptions, "key", "secret", "bucket"); err != nil {
		return false, err
	}
	scheme, host, pathStyle := d.endpoint()
	canonicalURI := d.canonicalURI(key, pathStyle)
	rawURL := scheme + "://" + host + "/" + strings.TrimPrefix(canonicalURI, "/")

	now := time.Now()
	payloadHash := sha256Hex(nil)
	extra := map[string]string{
		"X-Amz-Date":           amzDate(now),
		"X-Amz-Content-Sha256": payloadHash,
	}
	extra["Authorization"] = d.signV4(http.MethodHead, canonicalURI, host, payloadHash, extra, url.Values{}, now)
	return doCloudExists(ctx, http.MethodHead, rawURL, extra, nil, http.StatusNotFound)
}
func (d s3Driver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	return d.signedRequest(ctx, http.MethodPut, key, data, contentType)
}
func (d s3Driver) Delete(ctx context.Context, key string) error {
	return d.signedRequest(ctx, http.MethodDelete, key, nil, "")
}
func (d s3Driver) SignedURL(key string, ttl time.Duration) (string, error) {
	if d.Space() != "private" {
		return d.PublicURL(key), nil
	}
	if err := requireFields(d.driverOptions, "key", "secret", "bucket", "domain"); err != nil {
		return "", err
	}
	scheme, host, pathStyle := d.publicEndpoint()
	canonicalURI := d.canonicalURI(key, pathStyle)
	now := time.Now()
	scope := shortDate(now) + "/" + d.region() + "/s3/aws4_request"
	query := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {d.str("key") + "/" + scope},
		"X-Amz-Date":          {amzDate(now)},
		"X-Amz-Expires":       {strconv.FormatInt(int64(signedURLTTL(ttl).Seconds()), 10)},
		"X-Amz-SignedHeaders": {"host"},
	}
	signature := d.signV4(http.MethodGet, canonicalURI, host, "UNSIGNED-PAYLOAD", nil, query, now)
	query.Set("X-Amz-Signature", signature[strings.LastIndex(signature, "=")+1:])
	return scheme + "://" + host + "/" + strings.TrimPrefix(canonicalURI, "/") + "?" + query.Encode(), nil
}

func signedURLTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return 15 * time.Minute
	}
	return ttl
}

// escapeObjectPath encodes each path segment with RFC 3986 percent-encoding
// while preserving "/" separators.
func escapeObjectPath(key string) string {
	segments := strings.Split(strings.TrimPrefix(key, "/"), "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

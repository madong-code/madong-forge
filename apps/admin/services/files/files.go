// Package files holds the business logic for /system/files/*: upload
// dedupe and local storage, remote image fetching, password-guarded
// destructive removal, downloads and export path guards. Data access lives
// in services/files.
package files

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log"
	"madong/apps/admin/services/admin"
	"madong/apps/shared/models"
	"madong/core/crud"
	"madong/core/foundation/snowflake"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// uploadColumns is the sys_upload whitelist (the PHP Upload fillable list;
// note the table has no deleted_at).
var UploadColumns = []string{
	"id", "url", "size", "size_info", "hash", "filename", "original_filename",
	"base_path", "path", "ext", "content_type", "platform", "space", "source",
	"th_url", "th_filename", "th_size", "th_size_info", "th_content_type",
	"object_id", "object_type", "attr", "created_at", "updated_at",
	"created_by", "updated_by",
}

// StorageRoot is the public storage root the local driver writes into
// (root=public in sys_config's local row); the static file server maps it
// onto /upload URLs.
const StorageRoot = "storage/app/public"

// ExportRoot is where Excel exports wait for download-excel to serve them
// (the PHP runtime_path()/exports).
const ExportRoot = "storage/exports"

// remoteImageMaxSize and remoteMaxRedirects mirror the RemoteImageFetcher
// and HttpUrlGuard defaults.
const (
	remoteImageMaxSize = 5 << 20
	remoteMaxRedirects = 3
	remoteTimeout      = 15 * time.Second
)

// UploadRow carries the created_date/updated_date appends the PHP Upload
// model attaches to every serialization.
type UploadRow struct {
	models.Upload
	CreatedDate string `db:"-" json:"created_date"`
	UpdatedDate string `db:"-" json:"updated_date"`
}

func (row *UploadRow) fillDates() {
	row.CreatedDate = admin.PhpDate(row.CreatedAt)
	row.UpdatedDate = admin.PhpDate(row.UpdatedAt)
}

// MarshalJSON forces the PHP string casts (id/created_by/object_id/
// updated_by) on every serialization. The alias type strips the method so
// StringifyJSON's json.Marshal cannot recurse.
func (row *UploadRow) MarshalJSON() ([]byte, error) {
	type alias UploadRow

	return crud.StringifyJSON(alias(*row), "id", "created_by", "object_id", "updated_by")
}

// WrapRow decorates one upload row for serialization.
func WrapRow(row *models.Upload) *UploadRow {
	out := &UploadRow{Upload: *row}
	out.fillDates()

	return out
}

// UploadOptions is the shared CRUD contract for /system/files.
var UploadOptions = crud.Options[UploadRow]{
	Table:   TableUpload,
	Columns: UploadColumns,
	ID:      func(row *UploadRow) int64 { return row.ID },
	Name:    func(row *UploadRow) string { return text(row.Filename) },
	Decorate: func(ctx context.Context, rows []*UploadRow) ([]*UploadRow, error) {
		for _, row := range rows {
			row.fillDates()
		}

		return rows, nil
	},
}

// UploadFile carries the multipart upload bytes without binding to web.Upload.
type UploadFile struct {
	Path        string
	Name        string
	Size        int64
	ContentType string
	Extension   string
	Open        func() (*os.File, error)
}

// VerifyAdminPassword checks the submitted password against the sys_admin
// bcrypt hash, like the PHP password_verify in FilesController::destroy.
func VerifyAdminPassword(ctx context.Context, uid int64, password string) bool {
	hash, err := FindAdminPassword(ctx, uid)
	if err != nil || hash == "" {
		return false
	}

	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// RemoveWithStorage mirrors UploadService::removeWithStorage: the rows
// hard-delete, then the physical objects purge after the fact with failures
// logged and swallowed (so a stale record never outlives its file).
func RemoveWithStorage(ctx context.Context, ids []int64) ([]string, error) {
	records, err := ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	deleted := make([]string, 0, len(records))
	for _, row := range records {
		if err := DeleteByID(ctx, row.ID); err != nil {
			return nil, err
		}

		deleted = append(deleted, strconv.FormatInt(row.ID, 10))
	}

	for i := range records {
		purgeStorageObject(&records[i])
	}

	return deleted, nil
}

// ServiceUpload mirrors UploadService::upload: the sys_config upload mode and
// driver row decide the storage backend (local/oss/cos/qiniu/s3), the md5
// names the file, and the hash+platform+space+source dedupe returns the
// existing row only when both its record and its object are still present.
func ServiceUpload(ctx context.Context, file UploadFile, subDir, defaultSub, host string, uid int64) (*UploadRow, error) {
	if file.Open == nil {
		return nil, errors.New("未找到符合条件的文件资源")
	}

	uploadCfg := fetchConfigMap(ctx, "upload")
	if len(uploadCfg) == 0 {
		return nil, errors.New("缺少上传配置信息")
	}

	mode := strings.TrimSpace(textOf(uploadCfg["mode"]))
	driver, err := newStorageDriver(ctx, mode, host)
	if err != nil {
		return nil, err
	}
	mode = driver.Mode()
	space, source := driver.Space(), "default"

	rootDir := driver.Dirname()
	if mode == "local" && rootDir == "" {
		rootDir = "upload"
	}

	sub := strings.Trim(subDir, "/\\")
	if sub == "" {
		sub = defaultSub
	}
	if hasTraversalSegment(sub) {
		return nil, errors.New("子目录路径非法")
	}

	content, err := readUploadBytes(file)
	if err != nil {
		return nil, err
	}
	digest := md5.Sum(content)
	hash := hex.EncodeToString(digest[:])

	ext := strings.ToLower(file.Extension)
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(file.Name), "."))
	}
	if ext == "" {
		return nil, errors.New("未找到符合条件的文件资源")
	}

	saveFilename := hash + "." + ext
	relative := joinObjectKey(rootDir, sub, saveFilename)

	existing, stale, err := checkDedupe(ctx, driver, hash, mode, space, source)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return WrapRow(existing), nil
	}

	if err := driver.Put(ctx, relative, content, file.ContentType); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	data := db.Values{
		"url":               driver.PublicURL(relative),
		"size":              file.Size,
		"size_info":         formatBytes(file.Size),
		"hash":              hash,
		"filename":          saveFilename,
		"original_filename": file.Name,
		"base_path":         "/" + relative,
		"path":              driver.ObjectPath(relative),
		"ext":               ext,
		"content_type":      file.ContentType,
		"platform":          mode,
		"space":             space,
		"source":            source,
		"created_at":        now,
		"updated_at":        now,
	}
	if uid != 0 {
		data["created_by"] = uid
		data["updated_by"] = uid
	}

	return persistUpload(ctx, stale, data)
}

// checkDedupe resolves a dedupe hit in two halves: the sys_upload row must
// exist AND its physical/remote object must still be present. When the row
// exists but the object is gone, it returns the row as stale so the upload
// can re-land the object and repair that row in place (preserving its ID)
// instead of being permanently blocked by a ghost record.
func checkDedupe(ctx context.Context, driver StorageDriver, hash, mode, space, source string) (existing, stale *models.Upload, err error) {
	row, found, err := FindDedupe(ctx, hash, mode, space, source)
	if err != nil || !found || row.ID == 0 {
		return nil, nil, err
	}

	key := cloudObjectKey(row)
	if mode == "local" {
		root := filepath.ToSlash(filepath.Clean(StorageRoot)) + "/"
		key = strings.TrimPrefix(key, root)
	}
	if key == "" {
		return nil, row, nil
	}

	ok, err := driver.Exists(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	if ok {
		return row, nil, nil
	}
	return nil, row, nil
}

// persistUpload inserts a fresh row or repairs a stale dedupe row in place.
func persistUpload(ctx context.Context, stale *models.Upload, data db.Values) (*UploadRow, error) {
	now := time.Now().Unix()
	if stale != nil && stale.ID != 0 {
		update := make(db.Values, len(data))
		for key, value := range data {
			if key != "id" && key != "created_at" && key != "created_by" {
				update[key] = value
			}
		}
		update["updated_at"] = now
		if err := UpdateByID(ctx, stale.ID, update); err != nil {
			return nil, err
		}
		row, found, err := FindByID(ctx, stale.ID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, errors.New("数据未找到")
		}
		return WrapRow(row), nil
	}

	data["id"] = snowflake.Next()
	if err := Insert(ctx, data); err != nil {
		return nil, err
	}
	row, found, err := FindByID(ctx, data["id"])
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("数据未找到")
	}
	return WrapRow(row), nil
}

// SaveNetworkImage mirrors UploadService::saveNetworkImage: fetch with the
// SSRF guards, dedupe by hash+platform+space+source, land via the active
// storage driver, and record the row — whose url column keeps the relative
// path, unlike upload() (saveNetworkImage never passes full_url).
func SaveNetworkImage(ctx context.Context, rawURL, subDir string, uid int64) (*UploadRow, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, errors.New("图片地址不能为空")
	}

	fetched, err := fetchRemoteImage(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer os.Remove(fetched.path)

	uploadCfg := fetchConfigMap(ctx, "upload")
	driver, err := newStorageDriver(ctx, textOf(uploadCfg["mode"]), "")
	if err != nil {
		return nil, err
	}
	mode, space, source := driver.Mode(), driver.Space(), "default"

	rootDir := driver.Dirname()
	if mode == "local" && rootDir == "" {
		rootDir = "upload"
	}

	sub := strings.Trim(subDir, "/\\")
	if hasTraversalSegment(sub) {
		return nil, errors.New("子目录路径非法")
	}

	saveFilename := fetched.hash + "." + fetched.ext
	relative := joinObjectKey(rootDir, sub, saveFilename)

	existing, stale, err := checkDedupe(ctx, driver, fetched.hash, mode, space, source)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return WrapRow(existing), nil
	}

	if err := driver.Put(ctx, relative, fetched.data, fetched.contentType); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	data := db.Values{
		"platform":          mode,
		"space":             space,
		"source":            source,
		"original_filename": originalName(rawURL),
		"filename":          saveFilename,
		"hash":              fetched.hash,
		"content_type":      fetched.contentType,
		"base_path":         "/" + relative,
		"path":              relative,
		"ext":               fetched.ext,
		"size":              int64(len(fetched.data)),
		"size_info":         formatBytes(int64(len(fetched.data))),
		"url":               relative,
		"created_at":        now,
		"updated_at":        now,
	}
	if uid != 0 {
		data["created_by"] = uid
	}

	return persistUpload(ctx, stale, data)
}

// FindUploadByID returns the upload row for a download-by-id request.
func FindUploadByID(ctx context.Context, id int64) (*models.Upload, bool, error) {
	return FindByID(ctx, id)
}

// FindUploadByHash returns the upload row for a download-by-hash request.
func FindUploadByHash(ctx context.Context, hash string) (*models.Upload, bool, error) {
	return FindByHash(ctx, hash)
}

// fetchedImage carries one remote fetch: the bytes, the sniffed extension
// and content type, and the md5 used as both hash and save name.
type fetchedImage struct {
	data        []byte
	ext         string
	contentType string
	hash        string
	path        string
}

// remoteClient fetches remote images with the HttpUrlGuard semantics:
// http/https only, at most three redirects, and every hop's host must
// resolve to a public address.
var remoteClient = &http.Client{
	Timeout: remoteTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= remoteMaxRedirects {
			return errors.New("重定向次数过多")
		}

		return assertPublicHost(req.URL)
	},
}

// fetchRemoteImage mirrors RemoteImageFetcher::fetchImage: validate the URL
// against the SSRF guards, enforce the size cap, and accept only the four
// allowed image formats by their magic numbers (the Go port skips the GD
// re-encode — the bytes stay as received).
func fetchRemoteImage(ctx context.Context, rawURL string) (*fetchedImage, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("图片地址不合法")
	}

	if err := assertPublicHost(parsed); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, errors.New("图片地址不合法")
	}

	resp, err := remoteClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("远程图片拉取失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("远程图片拉取失败")
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, remoteImageMaxSize+1))
	if err != nil {
		return nil, errors.New("远程图片拉取失败")
	}
	if len(data) > remoteImageMaxSize {
		return nil, errors.New("图片大小超过限制")
	}

	ext, contentType := sniffImage(data)
	if ext == "" {
		return nil, errors.New("远程地址返回的内容不是受支持的图片格式")
	}

	digest := md5.Sum(data)

	temp, err := os.CreateTemp("", "laravel-image-*")
	if err != nil {
		return nil, err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		os.Remove(temp.Name())

		return nil, err
	}
	if err := temp.Close(); err != nil {
		os.Remove(temp.Name())

		return nil, err
	}

	return &fetchedImage{
		data:        data,
		ext:         ext,
		contentType: contentType,
		hash:        hex.EncodeToString(digest[:]),
		path:        temp.Name(),
	}, nil
}

// assertPublicHost rejects hosts resolving to loopback, private, link-local,
// multicast, or unspecified addresses — the SSRF half of HttpUrlGuard.
func assertPublicHost(parsed *url.URL) error {
	host := parsed.Hostname()
	if host == "" {
		return errors.New("图片地址不合法")
	}

	ips, err := net.LookupIP(host)
	if err != nil {
		return errors.New("图片地址不合法")
	}

	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return errors.New("图片地址不合法")
		}
	}

	return nil
}

// sniffImage maps the four magic numbers the PHP fetcher accepts onto their
// extension/content-type pairs.
func sniffImage(data []byte) (string, string) {
	switch {
	case bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return "png", "image/png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg", "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "gif", "image/gif"
	case len(data) > 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "webp", "image/webp"
	}

	return "", ""
}

// purgeStorageObject mirrors UploadService::purgeStorageObject: path is the
// object key (or absolute local path) with base_path as the fallback; a
// rejected or missing key only logs.
func purgeStorageObject(row *models.Upload) {
	platform := strings.TrimSpace(text(row.Platform))
	if platform == "" {
		return
	}

	if platform != "local" {
		object := cloudObjectKey(row)
		if object == "" {
			return
		}
		ctx := context.Background()
		driver, err := newStorageDriver(ctx, platform, "")
		if err != nil {
			log.Printf("附件云端驱动初始化失败 id=%d platform=%s key=%s error=%v", row.ID, platform, object, err)
			return
		}
		if err := driver.Delete(ctx, object); err != nil {
			log.Printf("附件云端对象删除失败 id=%d platform=%s key=%s error=%v", row.ID, platform, object, err)
		}
		return
	}

	key := strings.TrimSpace(OrString(row.Path, row.BasePath))
	if key == "" {
		return
	}

	resolved := ResolveLocalPath(key)
	if resolved == "" {
		log.Printf("附件物理资源不存在或已删除 id=%d platform=%s key=%s", row.ID, platform, key)

		return
	}

	if err := os.Remove(resolved); err != nil && !os.IsNotExist(err) {
		log.Printf("附件物理资源删除失败 id=%d platform=%s key=%s error=%v", row.ID, platform, resolved, err)
	}
}

// cloudObjectKey derives the object key from sys_upload.base_path (preferred)
// or the "<mode>://<bucket>/<key>" path fallback; it drives both dedupe
// existence checks and cloud object deletion.
func cloudObjectKey(row *models.Upload) string {
	key := strings.TrimSpace(text(row.BasePath))
	if key == "" {
		key = strings.TrimSpace(text(row.Path))
		if index := strings.Index(key, "://"); index >= 0 {
			rest := key[index+3:]
			if slash := strings.Index(rest, "/"); slash >= 0 {
				key = rest[slash+1:]
			} else {
				key = ""
			}
		}
	}
	key = strings.TrimPrefix(strings.ReplaceAll(key, "\\", "/"), "/")
	if hasTraversalSegment(key) {
		return ""
	}
	return key
}

// AbsolutePath resolves a storage-relative path against the process working
// directory (where the uploads landed), so web.Download keeps the same file
// the writer created.
func AbsolutePath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}

	return path
}

// ResolveLocalPath mirrors Local::resolveLocalPath: keys may be absolute
// filesystem paths, root-relative paths (storage/app/public/...), or "/..."
// root-prefixed forms; anything landing outside the storage root is
// rejected, ".." never survives the clean.
func ResolveLocalPath(key string) string {
	root := filepath.ToSlash(filepath.Clean(StorageRoot))

	key = strings.TrimSpace(strings.ReplaceAll(key, "\\", "/"))
	if key == "" {
		return ""
	}

	candidates := []string{key}
	if strings.HasPrefix(key, "/") {
		candidates = append(candidates, root+key)
	}

	for _, candidate := range candidates {
		clean := filepath.ToSlash(filepath.Clean(candidate))
		if clean == root || strings.HasPrefix(clean, root+"/") {
			return clean
		}
	}

	return ""
}

// fetchConfigMap reads one sys_config row by code (enabled rows only, like
// the PHP ConfigService::config) with its JSON content decoded.
func fetchConfigMap(ctx context.Context, code string) map[string]any {
	content, err := FindEnabledConfigContent(ctx, code)
	if err != nil || content == nil || *content == "" {
		return map[string]any{}
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(*content), &decoded); err != nil || decoded == nil {
		return map[string]any{}
	}

	return decoded
}

// fullURL applies the PHP full_url semantics: absolute URLs and data URIs
// pass through; local mode has no CDN, so the site host prefixes the rest
// as a protocol-relative URL.
func fullURL(host, value string) string {
	if absoluteURLPattern.MatchString(value) {
		return value
	}

	return "//" + host + value
}

// formatBytes mirrors the PHP helper: 1024 stays B, sizes divide until they
// fit, and the rounded value formats without trailing zeros.
func formatBytes(size int64) string {
	value := float64(size)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	index := 0
	for value > 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}

	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64) + " " + units[index]
}

// originalName mirrors basename(parse_url($url, PHP_URL_PATH) ?: 'image'):
// the last URL path segment, falling back to "image" when empty.
func originalName(rawURL string) string {
	name := ""
	if parsed, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
		name = filepath.Base(strings.ReplaceAll(parsed.Path, "\\", "/"))
	}

	if name == "" || name == "." || name == "/" {
		return "image"
	}

	return name
}

// --- ExportPathGuard -------------------------------------------------------

// driveLetterPattern rejects C:/-style absolute paths (Windows).
var driveLetterPattern = regexp.MustCompile(`^[A-Za-z]:`)

// absoluteURLPattern matches the URLs full_url passes through untouched.
var absoluteURLPattern = regexp.MustCompile(`(?i)^(https?://|([a-z]+:)?//|data:image/)`)

// dotRunPattern collapses ".." runs inside download names.
var dotRunPattern = regexp.MustCompile(`\.{2,}`)

// NormalizeExportPath mirrors ExportPathGuard::normalize: relative paths
// only, rooted at exports/, .xlsx files at most 255 chars with no control
// characters, no drive letters or URL schemes, and no traversal segments.
func NormalizeExportPath(raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" || len(path) > 255 || hasControlChar(path) {
		return "", errors.New("非法的导出文件路径")
	}

	normalized := strings.ReplaceAll(path, "\\", "/")
	if strings.Contains(normalized, "://") || driveLetterPattern.MatchString(normalized) {
		return "", errors.New("非法的导出文件路径")
	}

	segments := strings.Split(strings.TrimPrefix(normalized, "/"), "/")
	if len(segments) < 2 || segments[0] != "exports" {
		return "", errors.New("非法的导出文件路径")
	}

	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." || strings.Contains(segment, "..") {
			return "", errors.New("非法的导出文件路径")
		}
	}

	filename := segments[len(segments)-1]
	if strings.ToLower(filepath.Ext(filename)) != ".xlsx" || len(filename) > 200 {
		return "", errors.New("非法的导出文件路径")
	}

	return strings.Join(segments, "/"), nil
}

// ResolveExportPath mirrors ExportPathGuard::resolve: the export root must
// exist, the candidate must be a regular file inside it (the clean collapses
// ".." first, then the rooted-prefix compare rejects escapes).
func ResolveExportPath(safe string) (string, error) {
	root := filepath.ToSlash(filepath.Clean(ExportRoot))

	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", errors.New("导出目录不可用")
	}

	inner := strings.TrimPrefix(safe, "exports/")
	candidate := filepath.ToSlash(filepath.Clean(root + "/" + inner))
	if !strings.HasPrefix(candidate, root+"/") {
		return "", errors.New("导出文件路径越界")
	}

	info, err = os.Stat(candidate)
	if err != nil || info.IsDir() {
		return "", errors.New("导出文件不存在")
	}

	return candidate, nil
}

// SanitizeDownloadName mirrors ExportPathGuard::sanitizeDownloadName: strip
// control characters, path separators, and dot runs before the name rides
// the response header.
func SanitizeDownloadName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}

		return r
	}, name)
	name = strings.NewReplacer("/", "", "\\", "").Replace(name)
	name = dotRunPattern.ReplaceAllString(name, ".")
	name = strings.TrimSpace(name)

	if name == "" || name == "." {
		return "export.xlsx"
	}

	return runeTruncate(name, 180)
}

// hasTraversalSegment rejects any ".." fragment inside a sub-dir request.
func hasTraversalSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." || strings.Contains(segment, "..") {
			return true
		}
	}

	return false
}

func hasControlChar(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}

	return false
}

// runeTruncate cuts at rune boundaries so multibyte names never split.
func runeTruncate(value string, length int) string {
	runes := []rune(value)
	if len(runes) <= length {
		return value
	}

	return string(runes[:length])
}

func textOf(value any) string {
	if text, ok := value.(string); ok {
		return text
	}

	return ""
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

// TextPtr returns the string value of a nullable string pointer.
func TextPtr(value *string) string {
	return text(value)
}

// OrString returns the first non-blank pointer value (path before base_path
// in the purge and download chains).
func OrString(values ...*string) string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return *value
		}
	}

	return ""
}

package plugin

import (
	"archive/zip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"io"
	"madong/core/foundation/snowflake"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The remote-market surface mirrors the PHP PluginRemoteService: HMAC-SHA256
// signed GETs against the market host, degrading to empty results whenever
// the credentials are missing or the call fails (the list stays local).
// PluginDownloadService's download/extract contract (300s sink, temp
// directory, single-root detection) is preserved too.

// MarketConfig is the madong delegation settings, persisted in the
// sys_config 'madong' row (content JSON) with MADONG_* environment
// fallbacks.
type MarketConfig struct {
	CompanyName string `json:"company_name"`
	Domain      string `json:"domain"`
	AuthCode    string `json:"auth_code"`
	AuthSecret  string `json:"auth_secret"`
	MarketHost  string `json:"market_host"`
}

// LoadMarketConfig reads the sys_config row first, then the environment.
func LoadMarketConfig(ctx context.Context) MarketConfig {
	cfg := MarketConfig{
		MarketHost:  envFallback("MADONG_MARKET_HOST", "https://madong.tech"),
		CompanyName: envFallback("MADONG_COMPANY_NAME", "-"),
		Domain:      envFallback("MADONG_DOMAIN", "-"),
		AuthCode:    os.Getenv("MADONG_AUTH_CODE"),
		AuthSecret:  os.Getenv("MADONG_AUTH_SECRET"),
	}

	row, err := db.Table("sys_config").WhereEq("code", "madong").First[sysConfigRow](ctx)
	if err != nil || row.Content == nil {
		return cfg
	}

	var stored MarketConfig
	if json.Unmarshal([]byte(*row.Content), &stored) == nil {
		if stored.CompanyName != "" {
			cfg.CompanyName = stored.CompanyName
		}

		if stored.Domain != "" {
			cfg.Domain = stored.Domain
		}

		if stored.AuthCode != "" {
			cfg.AuthCode = stored.AuthCode
		}

		if stored.AuthSecret != "" {
			cfg.AuthSecret = stored.AuthSecret
		}

		if stored.MarketHost != "" {
			cfg.MarketHost = stored.MarketHost
		}
	}

	return cfg
}

// SaveMarketConfig upserts the sys_config 'madong' row so changes take
// effect without a restart (the PHP wrote config/madong.php instead).
func SaveMarketConfig(ctx context.Context, cfg MarketConfig) error {
	raw, err := json.Marshal(map[string]string{
		"company_name": cfg.CompanyName,
		"domain":       cfg.Domain,
		"auth_code":    cfg.AuthCode,
		"auth_secret":  cfg.AuthSecret,
		"market_host":  cfg.MarketHost,
	})
	if err != nil {
		return err
	}

	content := string(raw)
	now := time.Now().Unix()

	existing, fetchErr := db.Table("sys_config").WhereEq("code", "madong").First[sysConfigRow](ctx)
	if fetchErr == nil && existing.ID > 0 {
		_, err = db.Table("sys_config").WhereEq("id", existing.ID).Update(ctx, db.Values{
			"content":    content,
			"updated_at": now,
		})

		return err
	}

	return db.Table("sys_config").Insert(ctx, db.Values{
		"id":         snowflake.Next(),
		"source":     "system",
		"group_code": "system",
		"code":       "madong",
		"name":       "授权配置",
		"content":    content,
		"is_sys":     1,
		"enabled":    1,
		"sort":       0,
		"created_at": now,
		"updated_at": now,
	})
}

// marketSignedURL builds the signed market URL: the PHP default signing is
// md5(authCode+authSecret+time) with an hmac-sha256 option; the Go port
// always uses HMAC-SHA256.
func marketSignedURL(cfg MarketConfig, path string, extra map[string]string) string {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(cfg.AuthSecret))
	mac.Write([]byte(cfg.AuthCode + cfg.AuthSecret + timestamp))
	sign := hex.EncodeToString(mac.Sum(nil))

	params := url.Values{}
	params.Set("auth_code", cfg.AuthCode)
	params.Set("timestamp", timestamp)
	params.Set("sign", sign)
	for key, value := range extra {
		params.Set(key, value)
	}

	return strings.TrimRight(cfg.MarketHost, "/") + path + "?" + params.Encode()
}

// marketRequest performs a signed GET with the Guzzle-ish defaults (60s
// timeout, JSON accept) and decodes the {code,msg,data} envelope.
func marketRequest(ctx context.Context, endpoint string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}

	request.Header.Set("User-Agent", "madong-app-plugin")
	request.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return classifyMarketError(err)
	}
	defer response.Body.Close()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}

	var envelope struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return fmt.Errorf("响应解析失败")
	}

	if envelope.Code != 0 {
		return errors.New(envelope.Msg)
	}

	if target != nil && len(envelope.Data) > 0 {
		return json.Unmarshal(envelope.Data, target)
	}

	return nil
}

// classifyMarketError matches the PHP ConnectException wording.
func classifyMarketError(err error) error {
	message := err.Error()
	switch {
	case strings.Contains(message, "no such host"), strings.Contains(message, "dns"):
		return errors.New("无法连接到授权服务器（域名解析失败）")
	case strings.Contains(message, "timeout"), strings.Contains(message, "deadline exceeded"):
		return errors.New("连接授权服务器超时")
	case strings.Contains(message, "connection refused"):
		return errors.New("授权服务器连接被拒绝")
	default:
		return fmt.Errorf("远程授权服务器连接失败：%s", message)
	}
}

// PurchasedModules fetches the market listing; every failure degrades to an
// empty slice like the PHP getPurchasedModules.
func PurchasedModules(ctx context.Context, cfg MarketConfig, page, limit int, keyword string) []map[string]any {
	if cfg.AuthCode == "" || cfg.AuthSecret == "" {
		return []map[string]any{}
	}

	extra := map[string]string{
		"page":  strconv.Itoa(page),
		"limit": strconv.Itoa(limit),
	}
	if keyword != "" {
		extra["name"] = keyword
	}

	items := []map[string]any{}
	if err := marketRequest(ctx, marketSignedURL(cfg, "/api/madong/apps", extra), &items); err != nil {
		return []map[string]any{}
	}

	return items
}

// VerifyAuthorization calls the market verify endpoint; the error text
// matches the PHP doVerifyRemoteAuthorization classification.
func VerifyAuthorization(ctx context.Context, cfg MarketConfig) error {
	if cfg.AuthCode == "" || cfg.AuthSecret == "" {
		return errors.New("授权码和授权密钥不能为空")
	}

	return marketRequest(ctx, marketSignedURL(cfg, "/api/madong/authorization/verify", nil), nil)
}

// RemoteUpdateLogs fetches the update log list, degrading to empty.
func RemoteUpdateLogs(ctx context.Context, cfg MarketConfig, code string) []map[string]any {
	if cfg.AuthCode == "" || cfg.AuthSecret == "" {
		return []map[string]any{}
	}

	logs := []map[string]any{}
	endpoint := marketSignedURL(cfg, "/api/madong/apps/update-logs", map[string]string{
		"code":  code,
		"limit": "100",
	})
	if err := marketRequest(ctx, endpoint, &logs); err != nil {
		return []map[string]any{}
	}

	return logs
}

// RemoteDownloadURL asks the market for the plugin's zip URL.
func RemoteDownloadURL(ctx context.Context, cfg MarketConfig, key string) (string, error) {
	if cfg.AuthCode == "" || cfg.AuthSecret == "" {
		return "", errors.New("授权配置缺失，无法下载远程插件。请在配置中设置 madong.auth_code 和 madong.auth_secret")
	}

	var payload struct {
		URL string `json:"url"`
	}
	endpoint := marketSignedURL(cfg, "/api/madong/apps/download", map[string]string{"app_id": key})
	if err := marketRequest(ctx, endpoint, &payload); err != nil {
		return "", fmt.Errorf("获取下载链接失败：%s", err.Error())
	}

	if payload.URL == "" {
		return "", errors.New("获取下载链接失败：返回内容缺少下载地址")
	}

	return payload.URL, nil
}

// downloadRemote streams the market zip into plugins/{key}: temp download,
// extract, single-root move, cleanup — the PluginDownloadService pipeline.
func downloadRemote(ctx context.Context, p Paths, key string, send Sender) error {
	cfg := LoadMarketConfig(ctx)

	archiveURL, err := RemoteDownloadURL(ctx, cfg, key)
	if err != nil {
		return err
	}

	if err := sendProgress(send, "获取下载链接成功", 15, nil); err != nil {
		return err
	}

	if err := sendProgress(send, "开始下载并解压模块", 20, nil); err != nil {
		return err
	}

	target := p.pluginDir(key)
	if dirExists(target) {
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("旧插件目录清理失败: %w", err)
		}
	}

	tempRoot := filepath.Join(p.RuntimeDir(), "temp")
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		return err
	}

	zipPath := filepath.Join(tempRoot, key+".zip")
	extractDir := filepath.Join(tempRoot, key+"_"+strconv.FormatInt(time.Now().Unix(), 10))
	defer func() {
		_ = os.RemoveAll(extractDir)
		_ = os.Remove(zipPath)
	}()

	if err := downloadZip(ctx, archiveURL, zipPath); err != nil {
		return err
	}

	if err := unzip(zipPath, extractDir); err != nil {
		return fmt.Errorf("模块解压失败: %w", err)
	}

	if err := settleSingleRoot(extractDir, target); err != nil {
		return err
	}

	return sendProgress(send, "模块下载并解压完成", 30, nil)
}

// downloadZip sinks the archive with a 300s budget.
func downloadZip(ctx context.Context, archiveURL, zipPath string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL, nil)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 300 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("下载失败：%s", classifyMarketError(err).Error())
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败，HTTP状态码：%d", response.StatusCode)
	}

	file, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := io.Copy(file, response.Body); err != nil {
		return fmt.Errorf("下载失败：%w", err)
	}

	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return errors.New("下载的文件为空或不存在")
	}

	return nil
}

// unzip extracts the archive into destination.
func unzip(zipPath, destination string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if err := os.MkdirAll(destination, 0o755); err != nil {
		return err
	}

	for _, archive := range reader.File {
		name := filepath.Clean(archive.Name)
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue // zip-slip guard
		}

		target := filepath.Join(destination, name)
		if archive.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}

			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		source, err := archive.Open()
		if err != nil {
			return err
		}

		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, archive.Mode())
		if err != nil {
			source.Close()

			return err
		}

		_, copyErr := io.Copy(file, source)
		source.Close()
		file.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}

// settleSingleRoot moves the archive's single top-level directory into
// place, or the extraction root itself when the zip has none.
func settleSingleRoot(extracted, target string) error {
	entries, err := os.ReadDir(extracted)
	if err != nil {
		return err
	}

	dirs := 0
	single := ""
	for _, entry := range entries {
		if entry.IsDir() {
			dirs++
			single = entry.Name()
		}
	}

	if dirs == 1 && len(entries) == 1 {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		return os.Rename(filepath.Join(extracted, single), target)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	return os.Rename(extracted, target)
}

func envFallback(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

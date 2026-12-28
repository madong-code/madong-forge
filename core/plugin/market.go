package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"madong/config"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The market list re-implements the PHP PluginListService: local packages
// first, the remote market merged in (market fields sync over, install state
// never), then category/keyword filtering and paging.

// MarketFields are the remote-only fields the merge copies onto a local
// entry (never touching install state).
var MarketFields = []string{
	"title", "purchased", "price", "cover", "poster", "description",
	"detail_description", "author", "downloads", "rating", "category",
	"category_name", "tags", "is_new", "is_hot", "update_time", "update_logs",
}

// ScanLocalModules reads every plugin/*/config/plugin.json package.
func ScanLocalModules(p Paths, authCode string) []map[string]any {
	modules := []map[string]any{}

	root := anchored(p.Base, config.Get().Plugin.Root)
	entries, err := os.ReadDir(root)
	if err != nil {
		return modules
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		manifest, err := LoadManifest(p, name)
		if err != nil {
			continue // not a madong package; the PHP getLocalModules skipped too
		}

		modules = append(modules, buildLocalModule(p, manifest, authCode))
	}

	return modules
}

// buildLocalModule mirrors the PHP getLocalModules row shape.
func buildLocalModule(p Paths, manifest *Manifest, authCode string) map[string]any {
	installed, isInstalled := LoadInstalled(p, manifest.Key)
	installedAt := int64(0)
	if isInstalled {
		installedAt = parseStamp(installed.InstalledAt)
	}

	icon, cover := readPackageImages(p, manifest.Key)
	release, hasRelease := LoadRelease(p, manifest.Key)

	return map[string]any{
		"id":           manifest.Key,
		"code":         manifest.Key,
		"name":         manifest.Key,
		"type":         manifest.Type,
		"version":      manifest.Version,
		"status":       boolToInt(isInstalled),
		"description":  manifest.Description,
		"author":       manifest.Author,
		"price":        0,
		"cover":        cover,
		"poster":       "",
		"icon":         icon,
		"downloads":    0,
		"rating":       0,
		"auth_code":    authCode,
		"is_installed": isInstalled,
		"installed_at": installedAt,
		"is_local":     1,
		"undeletable":  boolToInt(manifest.Uninstall.Undeletable),
		"has_release":  boolToInt(hasRelease),
		"release":      release,
	}
}

// MarketList builds the merged, filtered, paged listing.
func MarketList(ctx context.Context, p Paths, cfg MarketConfig, category, typeFilter, keyword string, page, limit int) map[string]any {
	local := ScanLocalModules(p, cfg.AuthCode)
	remote := PurchasedModules(ctx, cfg, 1, 999, keyword)

	all := mergeModules(local, remote)
	installedMap := map[string]bool{}
	for _, module := range local {
		installedMap[module["code"].(string)] = module["is_installed"].(bool)
	}

	filtered := []map[string]any{}
	for _, module := range all {
		code, _ := module["code"].(string)
		installed := installedMap[code]
		hasRemote, _ := module["_has_remote"].(bool)

		switch category {
		case "installed":
			if !installed {
				continue
			}
		case "un_installed":
			if installed {
				continue
			}
		case "purchased":
			if !hasRemote {
				continue
			}
		case "updatable":
			versionInfo, _ := module["version_info"].(map[string]any)
			comparison, _ := versionInfo["comparison"].(map[string]any)
			needsUpdate, _ := comparison["needs_update"].(bool)
			if !needsUpdate {
				continue
			}
		}

		if typeFilter != "" {
			status, _ := module["status"].(int)
			if strconv.Itoa(status) != typeFilter {
				continue
			}
		}

		if !matchesKeyword(module, keyword) {
			continue
		}

		filtered = append(filtered, module)
	}

	total := len(filtered)
	start := (page - 1) * limit
	if start > total {
		start = total
	}

	end := start + limit
	if end > total {
		end = total
	}

	items := []map[string]any{}
	for _, module := range filtered[start:end] {
		items = append(items, publicModuleItem(module))
	}

	return map[string]any{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	}
}

// MarketDetail merges one plugin's local manifest with its remote listing.
func MarketDetail(ctx context.Context, p Paths, cfg MarketConfig, key string) (map[string]any, error) {
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return nil, fmt.Errorf("插件不存在：%s", key)
	}

	module := buildLocalModule(p, manifest, cfg.AuthCode)
	remote := PurchasedModules(ctx, cfg, 1, 999, "")
	for _, item := range remote {
		code, _ := item["code"].(string)
		if code == "" {
			code, _ = item["name"].(string)
		}

		if code == key {
			syncMarketFields(module, item)
		}
	}

	return publicModuleItem(module), nil
}

// SelectList renders the dropdown pairs (the PHP getSelectList).
func SelectList(p Paths, keyword string) []map[string]any {
	modules := ScanLocalModules(p, "")
	list := []map[string]any{}
	for _, module := range modules {
		name, _ := module["name"].(string)
		if keyword != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(keyword)) {
			continue
		}

		list = append(list, map[string]any{"label": name, "value": name})
	}

	return list
}

// mergeModules keeps local entries first, syncs remote market fields onto
// matching codes, and appends remote-only entries.
func mergeModules(local, remote []map[string]any) []map[string]any {
	remoteByCode := map[string]map[string]any{}
	for _, item := range remote {
		code, _ := item["code"].(string)
		if code == "" {
			code, _ = item["name"].(string)
		}

		if code != "" {
			remoteByCode[code] = item
		}
	}

	all := make([]map[string]any, 0, len(local)+len(remoteByCode))
	for _, module := range local {
		code, _ := module["code"].(string)
		if item, ok := remoteByCode[code]; ok {
			syncMarketFields(module, item)
			delete(remoteByCode, code)
		}

		all = append(all, module)
	}

	for _, item := range remoteByCode {
		module := map[string]any{
			"code":         item["code"],
			"name":         item["name"],
			"type":         orAny(item["type"], "madong:app"),
			"version":      orAny(item["version"], "1.0.0"),
			"status":       0,
			"is_installed": false,
			"installed_at": int64(0),
			"is_local":     0,
			"undeletable":  0,
		}
		syncMarketFields(module, item)
		all = append(all, module)
	}

	sort.SliceStable(all, func(i, j int) bool {
		leftLocal, _ := all[i]["is_local"].(int)
		rightLocal, _ := all[j]["is_local"].(int)

		return leftLocal > rightLocal
	})

	return all
}

// syncMarketFields copies the market-only fields plus the computed flags
// (has_update/is_purchased/is_downloaded/can_uninstall/version_info) the
// PHP buildModuleItem produced.
func syncMarketFields(module, remote map[string]any) {
	module["_has_remote"] = true
	for _, field := range MarketFields {
		if value, ok := remote[field]; ok {
			module[field] = value
		}
	}

	localVersion, _ := module["version"].(string)
	remoteVersion, _ := remote["version"].(string)
	if remoteVersion == "" {
		remoteVersion, _ = module["version"].(string)
	}

	needsUpdate := compareVersions(remoteVersion, localVersion) > 0
	price := 0.0
	switch value := remote["price"].(type) {
	case float64:
		price = value
	case int:
		price = float64(value)
	}

	isPurchased := needsRemote(remote) && (price == 0)
	module["is_purchased"] = isPurchased
	module["has_update"] = needsUpdate
	module["is_downloaded"] = module["is_installed"].(bool)
	code, _ := module["code"].(string)
	module["can_uninstall"] = module["is_installed"].(bool)
	_ = code

	module["version_info"] = map[string]any{
		"remote": map[string]any{
			"version":      remoteVersion,
			"release_date": orAny(remote["update_time"], ""),
		},
		"local": map[string]any{
			"version":      localVersion,
			"install_date": formatStamp(int64OfAny(module["installed_at"])),
		},
		"comparison": map[string]any{
			"needs_update":       needsUpdate,
			"is_latest":          !needsUpdate,
			"version_difference": versionDifference(localVersion, remoteVersion),
		},
	}
}

// publicModuleItem strips the merge bookkeeping key.
func publicModuleItem(module map[string]any) map[string]any {
	item := make(map[string]any, len(module))
	for key, value := range module {
		if key == "_has_remote" {
			continue
		}

		item[key] = value
	}

	return item
}

func needsRemote(remote map[string]any) bool {
	_, has := remote["code"]
	name, hasName := remote["name"].(string)

	return has || (hasName && name != "")
}

func matchesKeyword(module map[string]any, keyword string) bool {
	if keyword == "" {
		return true
	}

	needle := strings.ToLower(keyword)
	for _, field := range []string{"name", "description", "author"} {
		value, _ := module[field].(string)
		if strings.Contains(strings.ToLower(value), needle) {
			return true
		}
	}

	return false
}

// compareVersions is version_compare(a, b): -1 when a<b, 0 when equal, 1
// when a>b, comparing dot-separated parts numerically when possible.
func compareVersions(a, b string) int {
	left := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	right := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")

	for index := 0; index < len(left) || index < len(right); index++ {
		leftPart, rightPart := "", ""
		if index < len(left) {
			leftPart = left[index]
		}

		if index < len(right) {
			rightPart = right[index]
		}

		leftNum, leftErr := strconv.Atoi(leftPart)
		rightNum, rightErr := strconv.Atoi(rightPart)
		switch {
		case leftErr == nil && rightErr == nil:
			if leftNum != rightNum {
				return sign(leftNum - rightNum)
			}
		default:
			if leftPart != rightPart {
				return strings.Compare(leftPart, rightPart)
			}
		}
	}

	return 0
}

func versionDifference(local, remote string) string {
	switch compareVersions(remote, local) {
	case 0:
		return ""
	case 1:
		return remote + " > " + local
	default:
		return local + " > " + remote
	}
}

// readPackageImages reads the package's public/icon.png and cover.png as
// data URIs, the PHP getLocalModules behavior.
func readPackageImages(p Paths, key string) (string, string) {
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(p.pluginDir(key), "public", name))
		if err != nil {
			return ""
		}

		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
	}

	return read("icon.png"), read("cover.png")
}

// dependencyStatusReport is the PluginDependencyService::status payload.
func dependencyStatusReport(p Paths, key string) (map[string]any, error) {
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return nil, fmt.Errorf("插件不存在：%s", key)
	}

	endpoints := map[string]any{
		"composer": map[string]any{},
		"admin":    map[string]any{},
		"web":      map[string]any{},
	}

	updated := ""
	installed, isInstalled := LoadInstalled(p, key)
	overall := "none"
	if isInstalled {
		overall = installed.DependencyStatus
		updated = installed.DependencyUpdatedAt

		for endpoint, packages := range installed.Dependencies {
			endpoints[endpoint] = packages
		}
	} else {
		endpoints["composer"] = ComposerStatuses(manifest)
	}

	return map[string]any{
		"plugin":     key,
		"installed":  isInstalled,
		"status":     overall,
		"updated_at": updated,
		"endpoints":  endpoints,
		"declared":   declaredDependencies(manifest),
	}, nil
}

// declaredDependencies exposes the manifest's raw declarations so the front
// end can show what the package wants even before any install ran.
func declaredDependencies(manifest *Manifest) map[string]any {
	return map[string]any{
		"composer": manifest.Require.Composer,
		"admin":    manifest.NpmRequire.Admin,
		"web":      manifest.NpmRequire.Web,
		"common":   manifest.NpmRequire.Common,
		"plugins":  manifest.Require.Plugins,
	}
}

// ReinstallDependencies merges the declarations again (the补装 endpoint):
// statuses refresh, nothing is downloaded, the marker persists the new
// states and the report returns.
func ReinstallDependencies(ctx context.Context, p Paths, key string, send Sender) (map[string]any, error) {
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return nil, err
	}

	installed, isInstalled := LoadInstalled(p, key)
	if !isInstalled {
		return nil, errors.New("插件尚未安装，无法补装依赖")
	}

	if err := sendProgress(send, "合并插件依赖", 10, nil); err != nil {
		return nil, err
	}

	if err := mergeDependencies(p, manifest, installed); err != nil {
		return nil, err
	}

	if err := installed.Save(p, key); err != nil {
		return nil, err
	}

	report, err := dependencyStatusReport(p, key)
	if err != nil {
		return nil, err
	}

	return report, nil
}

// DependencyStatus exposes the status payload for the handler layer.
func DependencyStatus(p Paths, key string) (map[string]any, error) {
	return dependencyStatusReport(p, key)
}

func boolToInt(value bool) int {
	if value {
		return 1
	}

	return 0
}

func sign(value int) int {
	switch {
	case value > 0:
		return 1
	case value < 0:
		return -1
	default:
		return 0
	}
}

func orAny(value, fallback any) any {
	if value == nil {
		return fallback
	}

	return value
}

func int64OfAny(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		parsed, _ := typed.Int64()

		return parsed
	default:
		return 0
	}
}

func formatStamp(unix int64) string {
	if unix <= 0 {
		return ""
	}

	return timeFromUnix(unix).Format("2006-01-02 15:04:05")
}

func parseStamp(stamp string) int64 {
	parsed, err := timeParseLocal(stamp)
	if err != nil {
		return 0
	}

	return parsed.Unix()
}

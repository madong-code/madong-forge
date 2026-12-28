// Package plugin answers the /plugin/* surface (the PHP PluginController):
// the market listing, the SSE install/uninstall/dependency streams, and the
// develop CRUD. Heavy lifting lives in core/plugin.
package plugin

import (
	"context"
	"go.laravel.com/config"
	"go.laravel.com/web"
	"madong/core/foundation/envelope"
	coreplugin "madong/core/plugin"
)

// paths resolves the engine locations from the request config.
func paths(r *web.Request) coreplugin.Paths {
	return coreplugin.ResolvePaths(config.From(r).App.BasePath)
}

// marketConfig reads the madong delegation settings for the listing merge.
func marketConfig(ctx context.Context) coreplugin.MarketConfig {
	return coreplugin.LoadMarketConfig(ctx)
}

// Index answers GET /plugin: the merged local/remote listing.
func Index(r *web.Request) *web.Response {
	var input struct {
		Page    int    `json:"page"`
		Limit   int    `json:"limit"`
		Type    string `json:"type"`
		Keyword string `json:"keyword"`
	}
	if err := r.QueryInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if input.Page <= 0 {
		input.Page = 1
	}

	if input.Limit <= 0 {
		input.Limit = 20
	}

	if input.Type == "" {
		input.Type = "all"
	}

	result := coreplugin.MarketList(
		r.Context(), paths(r), marketConfig(r.Context()),
		input.Type, "", input.Keyword, input.Page, input.Limit,
	)

	return envelope.SuccessMsg("ok", result)
}

// Select answers GET /plugin/select: the dropdown pairs.
func Select(r *web.Request) *web.Response {
	var input struct {
		Keyword string `json:"keyword"`
	}
	if err := r.QueryInto(&input); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", coreplugin.SelectList(paths(r), input.Keyword))
}

// Detail answers GET /plugin/{key}.
func Detail(r *web.Request) *web.Response {
	key := r.PathValue("key")

	module, err := coreplugin.MarketDetail(r.Context(), paths(r), marketConfig(r.Context()), key)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", module)
}

// Download answers GET /plugin/{key}/download: the PluginDownloadService
// getDownloadInfo shape.
func Download(r *web.Request) *web.Response {
	key := r.PathValue("key")
	engine := paths(r)

	payload := map[string]any{
		"plugin_code":  key,
		"downloaded":   engine.Exists(key),
		"download_url": "/adminapi/plugin/" + key + "/export",
		"export_url":   "/adminapi/plugin/" + key + "/export",
	}
	if engine.Exists(key) {
		payload["source"] = "local"
		if manifest, err := coreplugin.LoadManifest(engine, key); err == nil {
			payload["version"] = manifest.Version
		} else {
			payload["version"] = "1.0.0"
		}
	} else {
		payload["source"] = "remote"
	}
	if release, ok := coreplugin.LoadRelease(engine, key); ok {
		payload["zip_path"] = release.ZipPath
		payload["sha256"] = release.SHA256
		payload["published_at"] = release.BuiltAt
		if _, hasVersion := payload["version"]; !hasVersion {
			payload["version"] = release.Version
		}
	}

	return envelope.SuccessMsg("ok", payload)
}

// ReleaseShow answers GET /plugin/{key}/release with the published artifact.
func ReleaseShow(r *web.Request) *web.Response {
	release, ok := coreplugin.LoadRelease(paths(r), r.PathValue("key"))
	if !ok {
		return envelope.FailMsg("发布包不存在")
	}

	return envelope.SuccessMsg("ok", release)
}

// UpgradeLogs answers GET /plugin/{key}/upgrade-logs.
func UpgradeLogs(r *web.Request) *web.Response {
	key := r.PathValue("key")

	return envelope.SuccessMsg("ok", coreplugin.RemoteUpdateLogs(r.Context(), marketConfig(r.Context()), key))
}

// CheckEnvironment answers GET /plugin/check-environment: the
// installCheck rows reshaped into paths[].
func CheckEnvironment(r *web.Request) *web.Response {
	var input struct {
		Code string `json:"code"`
	}
	if err := r.QueryInto(&input); err != nil {
		return envelope.Fail(err)
	}

	if input.Code == "" {
		input.Code = r.PathValue("key")
	}
	if input.Code == "" {
		return envelope.FailMsg("插件标识不能为空")
	}

	report := coreplugin.CheckInstall(r.Context(), paths(r), input.Code)

	pathsList := []map[string]string{}
	for _, check := range report.Checks {
		requirement := "readable"
		switch check.Type {
		case "writable":
			requirement = "writable"
		case "exists", "installed", "dependency", "version":
			requirement = "readable"
		}

		pathsList = append(pathsList, map[string]string{
			"path":        check.Path,
			"requirement": requirement,
			"status":      check.Status,
		})
	}

	return envelope.SuccessMsg("ok", map[string]any{"paths": pathsList})
}

// Dependencies answers GET /plugin/{key}/dependencies.
func Dependencies(r *web.Request) *web.Response {
	key := r.PathValue("key")

	report, err := coreplugin.DependencyStatus(paths(r), key)
	if err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("ok", report)
}

// Destroy answers DELETE /plugin/{key}: the synchronous delete.
func Destroy(r *web.Request) *web.Response {
	key := r.PathValue("key")

	if err := coreplugin.Delete(r.Context(), paths(r), key); err != nil {
		return envelope.Fail(err)
	}

	return envelope.SuccessMsg("删除成功", nil)
}

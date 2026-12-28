package plugin

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.laravel.com/web"
	svcplugin "madong/apps/admin/services/plugin"
	"madong/apps/shared"
	"madong/core/foundation/envelope"
	coreplugin "madong/core/plugin"
)

type batchInput struct {
	Keys   []string `json:"keys"`
	IDs    []int64  `json:"ids"`
	Source string   `json:"source"`
	File   string   `json:"file"`
}

// readBatchInput accepts JSON body, comma-separated ?keys=a,b and ?ids=1,2,
// so both button payloads and direct links work.
func readBatchInput(r *web.Request) (batchInput, error) {
	var input batchInput
	var query struct {
		Keys   string `json:"keys"`
		IDs    string `json:"ids"`
		Source string `json:"source"`
		File   string `json:"file"`
	}
	if err := r.QueryInto(&query); err == nil {
		for _, key := range strings.Split(query.Keys, ",") {
			if key = strings.TrimSpace(key); key != "" {
				input.Keys = append(input.Keys, key)
			}
		}
		for _, raw := range strings.Split(query.IDs, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
				input.IDs = append(input.IDs, id)
			}
		}
		input.Source = query.Source
		input.File = query.File
	}

	peeked, err := r.PeekBody(1)
	if err != nil {
		return input, err
	}
	if len(peeked) > 0 {
		var body batchInput
		if err := r.JSONInto(&body); err != nil {
			return input, err
		}
		input.Keys = append(input.Keys, body.Keys...)
		input.IDs = append(input.IDs, body.IDs...)
		if body.Source != "" {
			input.Source = body.Source
		}
		if body.File != "" {
			input.File = body.File
		}
	}
	return input, nil
}

// resolveBatchKeys turns an optional mix of key strings and develop row IDs
// into validated plugin keys (empty means all local plugins).
func resolveBatchKeys(r *web.Request, input batchInput) ([]string, error) {
	keys := append([]string{}, input.Keys...)
	if len(input.IDs) > 0 {
		ctx := r.Context()
		for _, id := range input.IDs {
			row, err := svcplugin.DevelopRow(ctx, id)
			if err != nil {
				return nil, err
			}
			keys = append(keys, row.Key)
		}
	}
	return coreplugin.ResolveKeys(paths(r), keys)
}

// SyncSource answers POST /plugin/sync: mirror local plugin manifests into
// sys_plugin, optionally narrowed to specific keys.
func SyncSource(r *web.Request) *web.Response {
	input, err := readBatchInput(r)
	if err != nil {
		return envelope.Fail(err)
	}
	keys, err := coreplugin.SyncSource(r.Context(), paths(r), input.Keys)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"synced": len(keys),
		"keys":   keys,
	})
}

// Export answers GET /plugin/{key}/export with the plugin zip as an attachment.
func Export(r *web.Request) *web.Response {
	key := r.PathValue("key")
	zipPath, _, err := coreplugin.ExportZip(paths(r), key)
	if err != nil {
		return envelope.Fail(err)
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		return envelope.Fail(err)
	}
	name := key + ".zip"
	res := &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":        []string{"application/zip"},
			"Content-Disposition": []string{fmt.Sprintf(`attachment; filename="%s"`, name)},
			"Content-Length":      []string{strconv.Itoa(len(raw))},
		},
		Body: raw,
	}
	return res
}

// BatchBuild answers POST /plugin/develop/batch-build and POST /plugin/batch-build:
// publish each selected plugin and pack all of them into one combined zip.
func BatchBuild(r *web.Request) *web.Response {
	input, err := readBatchInput(r)
	if err != nil {
		return envelope.Fail(err)
	}
	keys, err := resolveBatchKeys(r, input)
	if err != nil {
		return envelope.Fail(err)
	}
	release, err := coreplugin.BatchBuild(r.Context(), paths(r), keys)
	if err != nil {
		return envelope.Fail(err)
	}
	return envelope.SuccessMsg("ok", map[string]any{
		"keys":         release.Keys,
		"zip_path":     release.ZipPath,
		"file":         release.File,
		"files":        release.Files,
		"size":         release.Size,
		"built_at":     release.BuiltAt,
		"download_url": "/adminapi/plugin/batch-download?file=" + release.File,
	})
}

// BatchDownload answers GET /plugin/batch-download?file=batch_*.zip with a
// strictly bounded download from storage/plugin.
func BatchDownload(r *web.Request) *web.Response {
	input, err := readBatchInput(r)
	if err != nil {
		return envelope.Fail(err)
	}
	file := filepath.Base(strings.TrimSpace(input.File))
	if file == "" || file == "." || !strings.HasPrefix(file, "batch_") || !strings.HasSuffix(file, ".zip") || !shared.SafeRelative(file) {
		return envelope.FailMsg("非法的打包文件名")
	}
	dir := paths(r).RuntimeDir()
	zipPath := filepath.Join(dir, file)
	if !shared.IsInside(zipPath, dir) || !shared.IsRegularFile(zipPath) {
		return envelope.FailMsg("打包文件不存在")
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		return envelope.Fail(err)
	}
	return (&web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":        []string{"application/zip"},
			"Content-Disposition": []string{fmt.Sprintf(`attachment; filename="%s"`, file)},
			"Content-Length":      []string{strconv.Itoa(len(raw))},
		},
		Body: raw,
	})
}

// BatchInstall answers POST /plugin/batch-install as an SSE pipeline.
func BatchInstall(r *web.Request) *web.Response {
	input, err := readBatchInput(r)
	if err != nil {
		return envelope.Fail(err)
	}
	engine := paths(r)
	return stream(r, func(send coreplugin.Sender) error {
		return coreplugin.BatchInstall(r.Context(), engine, input.Keys, input.Source, send)
	})
}

// BatchUninstall answers POST /plugin/batch-uninstall as an SSE pipeline.
func BatchUninstall(r *web.Request) *web.Response {
	input, err := readBatchInput(r)
	if err != nil {
		return envelope.Fail(err)
	}
	engine := paths(r)
	return stream(r, func(send coreplugin.Sender) error {
		return coreplugin.BatchUninstall(r.Context(), engine, input.Keys, send)
	})
}

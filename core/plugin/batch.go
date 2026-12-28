package plugin

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"madong/core/foundation/sse"
)

// BatchRelease describes a combined zip created from selected plugin packages.
type BatchRelease struct {
	Keys    []string `json:"keys"`
	ZipPath string   `json:"zip_path"`
	File    string   `json:"file"`
	Files   int      `json:"files"`
	Size    int64    `json:"size"`
	BuiltAt string   `json:"built_at"`
}

// ResolveKeys validates requested plugin keys against local packages. An empty
// list resolves to all local plugins (the "select all" batch case).
func ResolveKeys(p Paths, keys []string) ([]string, error) {
	available := map[string]bool{}
	for _, module := range ScanLocalModules(p, "") {
		if code, _ := module["code"].(string); code != "" {
			available[code] = true
		}
	}
	if len(keys) == 0 {
		out := make([]string, 0, len(available))
		for key := range available {
			out = append(out, key)
		}
		sort.Strings(out)
		return out, nil
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	missing := []string{}
	for _, raw := range keys {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if !available[key] {
			missing = append(missing, key)
			continue
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("插件不存在: %s", strings.Join(missing, ", "))
	}
	if len(out) == 0 {
		return nil, errors.New("请选择要操作的插件")
	}
	return out, nil
}

// SyncSource synchronizes local plugin manifests into sys_plugin. When keys is
// empty every scanned local module is synced; otherwise the requested keys must
// exist locally, and the returned list is the keys actually synced.
func SyncSource(ctx context.Context, p Paths, keys []string) ([]string, error) {
	synced, err := ResolveKeys(p, keys)
	if err != nil {
		return nil, err
	}
	if err := SyncPlugins(ctx, p); err != nil {
		return nil, err
	}
	return synced, nil
}

// ExportZip packs the current plugin source into storage/plugin/{key}.zip and
// returns the zip path plus packed file count. It does not mutate the database.
func ExportZip(p Paths, key string) (string, int, error) {
	if _, err := LoadManifest(p, key); err != nil {
		return "", 0, err
	}
	return BuildZip(p, key)
}

// BatchBuild publishes each selected plugin (individual release zip and
// sys_plugin row) and additionally packs every selected package into one
// combined zip under storage/plugin/batch_<timestamp>.zip.
func BatchBuild(ctx context.Context, p Paths, keys []string) (*BatchRelease, error) {
	resolved, err := ResolveKeys(p, keys)
	if err != nil {
		return nil, err
	}
	if err := p.EnsureDirs(); err != nil {
		return nil, err
	}
	for _, key := range resolved {
		if _, err := Publish(ctx, p, key); err != nil {
			return nil, err
		}
	}

	name := "batch_" + time.Now().Format("20060102_150405") + ".zip"
	zipPath := filepath.Join(p.RuntimeDir(), name)
	file, err := os.Create(zipPath)
	if err != nil {
		return nil, err
	}
	archive := zip.NewWriter(file)
	count := 0

	for _, key := range resolved {
		root := p.PluginDir(key)
		ignore := LoadIgnore(p, key)
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if IsIgnored(rel, ignore) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			writer, err := archive.Create(key + "/" + filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			if _, err := writer.Write(raw); err != nil {
				return err
			}
			count++
			return nil
		})
		if err != nil {
			_ = archive.Close()
			_ = file.Close()
			_ = os.Remove(zipPath)
			return nil, err
		}
	}

	if err := archive.Close(); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	info, err := os.Stat(zipPath)
	if err != nil {
		return nil, err
	}

	return &BatchRelease{
		Keys:    resolved,
		ZipPath: zipPath,
		File:    name,
		Files:   count,
		Size:    info.Size(),
		BuiltAt: time.Now().Format("2006-01-02 15:04:05"),
	}, nil
}

// BatchInstall runs the install pipeline sequentially over selected plugins and
// emits a single terminal completed event for the whole batch.
func BatchInstall(ctx context.Context, p Paths, keys []string, source string, send Sender) error {
	resolved, err := ResolveKeys(p, keys)
	if err != nil {
		return sendError(send, err.Error(), nil)
	}
	if source == "" {
		source = "local"
	}
	total := len(resolved)
	for i, key := range resolved {
		percent := 5 + i*90/total
		if err := sendProgress(send, fmt.Sprintf("开始安装插件「%s」(%d/%d)", key, i+1, total), percent, map[string]any{"key": key}); err != nil {
			return err
		}
		step := batchSender(send, key, 5+(i+1)*90/total)
		if source == "release" {
			err = InstallFromRelease(ctx, p, key, step)
		} else {
			err = Install(ctx, p, key, source, step)
		}
		if err != nil {
			return err
		}
	}
	return sendCompleted(send, fmt.Sprintf("批量安装完成，共 %d 个插件", total), map[string]any{"keys": resolved})
}

// BatchUninstall runs the uninstall pipeline sequentially over selected plugins
// and emits a single terminal completed event for the whole batch.
func BatchUninstall(ctx context.Context, p Paths, keys []string, send Sender) error {
	resolved, err := ResolveKeys(p, keys)
	if err != nil {
		return sendError(send, err.Error(), nil)
	}
	total := len(resolved)
	for i, key := range resolved {
		percent := 5 + i*90/total
		if err := sendProgress(send, fmt.Sprintf("开始卸载插件「%s」(%d/%d)", key, i+1, total), percent, map[string]any{"key": key}); err != nil {
			return err
		}
		if err := Uninstall(ctx, p, key, batchSender(send, key, 5+(i+1)*90/total)); err != nil {
			return err
		}
	}
	return sendCompleted(send, fmt.Sprintf("批量卸载完成，共 %d 个插件", total), map[string]any{"keys": resolved})
}

// batchSender converts each per-plugin completed frame into a progress frame so
// the shared SSE frontend only ends on the final batch completed event.
func batchSender(send Sender, key string, progress int) Sender {
	return func(ev sse.Event) error {
		if ev.Name == "completed" {
			return sendProgress(send, "插件「"+key+"」处理完成", progress, map[string]any{"key": key})
		}
		return send(ev)
	}
}

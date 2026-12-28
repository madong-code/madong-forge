package plugin

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"io/fs"
	"madong/core/foundation/snowflake"
	"os"
	"path/filepath"
	"time"
)

// Release describes a built, publishable plugin zip under storage/plugin.
// The shared admin develop page reads zip_path and has_frontend from the
// build response; the extra fields make the published artifact verifiable.
type Release struct {
	PluginKey   string `json:"plugin_key"`
	Version     string `json:"version"`
	ZipPath     string `json:"zip_path"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	Files       int    `json:"files"`
	HasFrontend bool   `json:"has_frontend"`
	BuiltAt     string `json:"built_at"`
}

// Publish packs plugin/{key} into storage/plugin/{key}.zip, writes the
// release descriptor, and registers/refreshes the sys_plugin row. It is the
// shared backend of POST /plugin/develop/{id}/build and /publish.
func Publish(ctx context.Context, p Paths, key string) (*Release, error) {
	manifest, err := LoadManifest(p, key)
	if err != nil {
		return nil, err
	}

	zipPath, files, err := BuildZip(p, key)
	if err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(zipPath)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)

	release := &Release{
		PluginKey:   key,
		Version:     manifest.Version,
		ZipPath:     zipPath,
		SHA256:      hex.EncodeToString(digest[:]),
		Size:        int64(len(raw)),
		Files:       files,
		HasFrontend: dirHasFiles(p.AdminSourceDir(key)) || dirHasFiles(p.WebSourceDir(key)),
		BuiltAt:     time.Now().Format("2006-01-02 15:04:05"),
	}

	if err := p.EnsureDirs(); err != nil {
		return nil, err
	}
	meta, err := json.MarshalIndent(release, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(p.ReleasePath(key), meta, 0o644); err != nil {
		return nil, err
	}

	if err := upsertSysPlugin(ctx, manifest, ""); err != nil {
		return nil, err
	}
	_ = logPluginAction(ctx, key, "publish", "", manifest.Version)

	return release, nil
}

// LoadRelease reads the published artifact descriptor when present.
func LoadRelease(p Paths, key string) (*Release, bool) {
	raw, err := os.ReadFile(p.ReleasePath(key))
	if err != nil {
		return nil, false
	}

	var release Release
	if json.Unmarshal(raw, &release) != nil {
		return nil, false
	}
	if release.ZipPath == "" {
		release.ZipPath = p.ZipPath(key)
	}

	return &release, true
}

// RemoveRelease deletes the built zip and descriptor (package deletion step).
func RemoveRelease(p Paths, key string) {
	_ = os.Remove(p.ZipPath(key))
	_ = os.Remove(p.ReleasePath(key))
}

// InstallFromRelease installs the published zip as the package source:
// unpack into plugin/{key} when missing or behind the release version, then
// run the standard local install pipeline.
func InstallFromRelease(ctx context.Context, p Paths, key string, send Sender) error {
	release, ok := LoadRelease(p, key)
	if !ok {
		return sendError(send, "发布包不存在，请先在插件开发页打包发布", nil)
	}
	if _, err := os.Stat(release.ZipPath); err != nil {
		return sendError(send, "发布包文件不存在，请重新打包发布", nil)
	}

	needsUnpack := !p.Exists(key)
	if !needsUnpack {
		if manifest, err := LoadManifest(p, key); err == nil {
			needsUnpack = compareVersions(release.Version, manifest.Version) > 0
		}
	}

	if needsUnpack {
		if err := sendProgress(send, "解包发布包", 8, nil); err != nil {
			return err
		}
		if err := unpackRelease(p, key, release.ZipPath); err != nil {
			return sendError(send, err.Error(), nil)
		}
	}

	return Install(ctx, p, key, "local", send)
}

// BuildZip archives the plugin package into storage/plugin/{key}.zip while
// skipping the plugin's .gitignore list (including config/installed.json),
// and returns the path plus the number of regular files packed.
func BuildZip(p Paths, key string) (string, int, error) {
	if err := p.EnsureDirs(); err != nil {
		return "", 0, err
	}
	zipPath := p.ZipPath(key)

	file, err := os.Create(zipPath)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()

	archive := zip.NewWriter(file)
	defer archive.Close()

	root := p.PluginDir(key)
	ignore := LoadIgnore(p, key)
	count := 0
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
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

		writer, err := archive.Create(filepath.ToSlash(rel))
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
		return "", 0, err
	}

	return zipPath, count, nil
}

func unpackRelease(p Paths, key, zipPath string) error {
	tempRoot := filepath.Join(p.TempDir(), key+"_release_"+fmt.Sprint(time.Now().UnixNano()))
	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(tempRoot)

	if err := unzip(zipPath, tempRoot); err != nil {
		return fmt.Errorf("发布包解压失败: %w", err)
	}

	target := p.pluginDir(key)
	if dirExists(target) {
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("旧插件目录清理失败: %w", err)
		}
	}

	return settleSingleRoot(tempRoot, target)
}

func dirHasFiles(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.Type().IsRegular() {
			found = true
			return fs.SkipAll
		}
		return nil
	})

	return found
}

func logPluginAction(ctx context.Context, key, action, fromVersion, toVersion string) error {
	now := time.Now().Unix()
	values := db.Values{
		"id":                   snowflake.Next(),
		"action":               action,
		"key":                  key,
		"pre_upgrade_version":  fromVersion,
		"post_upgrade_version": toVersion,
		"created_at":           now,
		"updated_at":           now,
	}
	if err := db.Table("sys_plugin_log").Insert(ctx, values); err != nil {
		return errors.New("插件操作日志写入失败: " + err.Error())
	}
	return nil
}

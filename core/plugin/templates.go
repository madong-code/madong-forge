package plugin

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Template deployment mirrors the PHP TemplateTrait: the package's admin/
// and web/ trees land under the frontend projects (template/admin/src/plugin/
// {key}, template/web/app/plugin/{key}). A pre-existing target directory is
// quarantined into runtime trash first; after copying, the target file count
// must reach the source count or templates_pending flags the half-written
// state for the next install pass to redeploy (the self-heal path).

// TemplateResult reports one endpoint's deployment outcome.
type TemplateResult struct {
	Endpoint string
	Target   string
	Copied   bool
	Pending  bool // file-count verification failed
}

// CopyTemplates deploys every frontend tree the package ships. The dev
// server restart and watch-pause sentinels of the PHP original are a
// frontend-process concern the Go backend cannot manage and are omitted.
func CopyTemplates(p Paths, key string) ([]TemplateResult, error) {
	// In binary mode pages are already baked into public/admin; there is no
	// template source project to deploy into, so nothing is copied or flagged.
	if p.IsBinary() {
		return []TemplateResult{}, nil
	}

	results := []TemplateResult{}

	manifest, _ := LoadManifest(p, key)
	plan := []struct {
		endpoint string
		source   string
		target   string
	}{
		{"admin", p.TemplateSourceDir(key, "admin", manifest), p.TemplateTargetDir(key, "admin", manifest)},
		{"web", p.TemplateSourceDir(key, "web", manifest), p.TemplateTargetDir(key, "web", manifest)},
	}

	for _, item := range plan {
		if !dirExists(item.source) {
			continue
		}

		if err := quarantine(p, item.target, item.endpoint, key); err != nil {
			return results, err
		}

		if err := copyDir(item.source, item.target); err != nil {
			return results, fmt.Errorf("模板落盘失败 [%s]: %w", item.endpoint, err)
		}

		result := TemplateResult{Endpoint: item.endpoint, Target: item.target, Copied: true}
		sourceCount, _ := countFiles(item.source)
		targetCount, _ := countFiles(item.target)
		if targetCount < sourceCount {
			result.Pending = true
		}

		results = append(results, result)
	}

	return results, nil
}

// DeleteTemplates removes the deployed trees (uninstall step). A missing
// directory is fine.
func DeleteTemplates(p Paths, key string) error {
	if p.IsBinary() {
		return nil
	}

	manifest, _ := LoadManifest(p, key)
	for _, endpoint := range []string{"admin", "web"} {
		target := p.TemplateTargetDir(key, endpoint, manifest)
		if dirExists(target) {
			if err := os.RemoveAll(target); err != nil {
				return fmt.Errorf("模板目录清理失败 [%s]: %w", target, err)
			}
		}
	}

	return nil
}

// quarantine moves an existing target directory into the runtime trash
// (renamed, never deleted, so a failed install can be recovered by hand),
// mirroring the PHP quarantineDir.
func quarantine(p Paths, target, endpoint, key string) error {
	if !dirExists(target) {
		return nil
	}

	_ = p.EnsureDirs()
	stamp := time.Now().Format("20060102-150405")
	trashName := fmt.Sprintf("%s_%s_%s", key, endpoint, stamp)
	trashPath := filepath.Join(p.TrashDir(), trashName)

	if renameDir(target, trashPath) == nil {
		return nil
	}

	// Rename can fail across devices; fall back to copy-then-delete.
	if err := copyDir(target, trashPath); err != nil {
		return fmt.Errorf("旧模板隔离失败 [%s]: %w", target, err)
	}

	return os.RemoveAll(target)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// renameDir retries the rename a few times — on Windows a running dev
// server holds directory handles briefly.
func renameDir(from, to string) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}

		time.Sleep(250 * time.Millisecond)
	}

	return err
}

func copyDir(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}

		destination := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}

		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}

		return os.WriteFile(destination, raw, 0o644)
	})
}

// countFiles walks a tree counting regular files.
func countFiles(root string) (int, error) {
	count := 0
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.Type().IsRegular() {
			count++
		}

		return nil
	})

	return count, err
}

package support

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	aicfg "madong/plugin/ai/internal/config"
)

// ArtifactStorage is the local disk seam for AI artifacts and uploaded files,
// mirroring PHP app/support/ArtifactStorage.php.
type ArtifactStorage struct{}

func (ArtifactStorage) Driver() string {
	d := strings.ToLower(strings.TrimSpace(aicfg.Static().ArtifactStorageDriver))
	if d == "" {
		return "local"
	}
	return d
}

func basePath() string {
	if cwd, err := os.Getwd(); err == nil {
		clean := filepath.Clean(cwd)
		// When running from backend/plugin/ai or backend, resolve to backend/.
		for i := 0; i < 4; i++ {
			if _, err := os.Stat(filepath.Join(clean, "config", "app.php")); err == nil {
				return clean
			}
			if _, err := os.Stat(filepath.Join(clean, "config", "app.json")); err == nil {
				return clean
			}
			parent := filepath.Dir(clean)
			if parent == clean {
				break
			}
			clean = parent
		}
		return cwd
	}
	return "."
}

func (ArtifactStorage) Abs(rel string) string {
	parts := []string{}
	for _, seg := range strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/") {
		switch seg {
		case "", ".":
			continue
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, seg)
		}
	}
	return filepath.Join(append([]string{basePath()}, parts...)...)
}

func (ArtifactStorage) Exists(rel string) bool {
	info, err := os.Stat((ArtifactStorage{}).Abs(rel))
	return err == nil && info.Mode().IsRegular()
}

func (ArtifactStorage) Put(rel string, content []byte) error {
	abs := (ArtifactStorage{}).Abs(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, content, 0o644)
}

func (ArtifactStorage) MoveIn(tmpAbs, rel string) error {
	abs := (ArtifactStorage{}).Abs(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpAbs, abs); err == nil {
		return nil
	}
	raw, err := os.ReadFile(tmpAbs)
	if err != nil {
		return err
	}
	return os.WriteFile(abs, raw, 0o644)
}

func (ArtifactStorage) Read(rel string) ([]byte, error) {
	return os.ReadFile((ArtifactStorage{}).Abs(rel))
}

func (ArtifactStorage) Copy(srcRel, dstRel string) error {
	raw, err := (ArtifactStorage{}).Read(srcRel)
	if err != nil {
		return err
	}
	return (ArtifactStorage{}).Put(dstRel, raw)
}

func (ArtifactStorage) Delete(rel string) {
	_ = os.Remove((ArtifactStorage{}).Abs(rel))
}

func (ArtifactStorage) VersionRel(rel string, version int) string {
	dir, file := filepath.Split(strings.ReplaceAll(rel, "\\", "/"))
	return strings.TrimSuffix(dir, "/") + "/versions/v" + strconv.Itoa(version) + "_" + file
}

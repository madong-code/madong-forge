package plugin

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// AlwaysIgnore are runtime state files that must never be packed into a
// release zip, even when the plugin omits its .gitignore.
var AlwaysIgnore = []string{
	"config/installed.json",
	"installed.json",
}

// LoadIgnore reads the plugin's .gitignore ignore list and appends the
// mandatory runtime exclusions. Both git and release packing use this list,
// so installed.json is never committed or built into a published package.
func LoadIgnore(p Paths, key string) []string {
	patterns := append([]string{}, AlwaysIgnore...)
	raw, err := os.ReadFile(p.IgnorePath(key))
	if err != nil {
		return patterns
	}

	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "/")
		line = strings.TrimSuffix(line, "/")
		if line != "" {
			patterns = append(patterns, line)
		}
	}

	return patterns
}

// IsIgnored reports whether rel (a slash-separated path relative to the
// plugin root) matches any ignore pattern. A pattern can be an exact relative
// path, a directory name/prefix, or a path.Match glob.
func IsIgnored(rel string, patterns []string) bool {
	rel = filepath.ToSlash(strings.TrimPrefix(rel, "/"))
	if rel == "" || rel == "." {
		return false
	}
	segments := strings.Split(rel, "/")

	for _, pattern := range patterns {
		pattern = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(pattern), "/"))
		if pattern == "" {
			continue
		}

		// Exact file or directory path, including any ancestor directory.
		if pattern == rel {
			return true
		}
		for i := 1; i < len(segments); i++ {
			if pattern == strings.Join(segments[:i], "/") {
				return true
			}
		}
		// Glob against the whole relative path...
		if matched, _ := path.Match(pattern, rel); matched {
			return true
		}
		// ...or against a single path segment (e.g. "*.tmp", ".DS_Store").
		if !strings.Contains(pattern, "/") {
			for _, segment := range segments {
				if matched, _ := path.Match(pattern, segment); matched {
					return true
				}
			}
		}
	}

	return false
}

// Package cmdutil holds small helpers shared by the framework command groups.
package cmdutil

import (
	"os"

	"madong/core/plugin"
)

// Contains reports whether args contains want.
func Contains(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

// WriteFile writes content to path with 0644 permissions.
func WriteFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// PluginPaths resolves the local plugin root relative to the working dir.
func PluginPaths() plugin.Paths {
	return plugin.ResolvePaths(".")
}

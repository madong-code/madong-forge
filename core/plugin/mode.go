package plugin

import (
	"madong/config"
	"path/filepath"
	"strings"
)

// Mode selects whether the plugin engine deploys frontend source templates
// (source) or relies on assets prebuilt into public/admin (binary).
type Mode string

const (
	ModeAuto   Mode = "auto"
	ModeSource Mode = "source"
	ModeBinary Mode = "binary"
)

// Mode resolves the active runtime mode. Explicit configuration wins; auto
// detects the sibling template/admin and template/web projects of the source
// workspace. A standalone binary deployment has neither and lands in binary.
func (p Paths) Mode() Mode {
	switch strings.ToLower(strings.TrimSpace(config.Get().Plugin.Mode)) {
	case string(ModeBinary):
		return ModeBinary
	case string(ModeSource):
		return ModeSource
	default:
		if dirExists(filepath.Join(p.Project, "template", "admin")) &&
			dirExists(filepath.Join(p.Project, "template", "web")) {
			return ModeSource
		}
		return ModeBinary
	}
}

// IsBinary reports whether the engine should skip template source deployment
// and npm dependency merging.
func (p Paths) IsBinary() bool {
	return p.Mode() == ModeBinary
}

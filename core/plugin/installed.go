package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// DepStatus is one merged package's install state inside installed.json —
// the shape the PHP ConfigTrait::saveDependencyState persisted.
type DepStatus struct {
	Status    string `json:"status"` // installed / pending / failed / existing
	Version   string `json:"version"`
	Error     string `json:"error"`
	UpdatedAt string `json:"updated_at"`
}

// Installed is plugin/{key}/config/installed.json: the install marker the PHP
// build wrote as config/installed.php (legacy root installed.json is still
// read). The engine never needs the database to know whether a plugin is installed.
type Installed struct {
	Name                string                          `json:"name"`
	Version             string                          `json:"version"`
	InstalledAt         string                          `json:"installed_at"` // Y-m-d H:i:s
	Status              string                          `json:"status"`       // "installed"
	TemplatesPending    bool                            `json:"templates_pending"`
	Dependencies        map[string]map[string]DepStatus `json:"dependencies"`
	AddedDependencies   map[string][]string             `json:"added_dependencies"`
	DependencyStatus    string                          `json:"dependency_status"` // none/installed/pending/failed
	DependencyUpdatedAt string                          `json:"dependency_updated_at"`
}

// NewInstalled seeds a fresh marker for a just-installed plugin.
func NewInstalled(manifest *Manifest) *Installed {
	return &Installed{
		Name:              manifest.Key,
		Version:           manifest.Version,
		InstalledAt:       nowStamp(),
		Status:            "installed",
		Dependencies:      map[string]map[string]DepStatus{},
		AddedDependencies: map[string][]string{},
		DependencyStatus:  "none",
	}
}

// LoadInstalled reads the marker; ok=false means the plugin is not installed.
func LoadInstalled(p Paths, key string) (*Installed, bool) {
	raw, err := os.ReadFile(p.InstalledPath(key))
	if err != nil {
		return nil, false
	}

	var installed Installed
	if json.Unmarshal(raw, &installed) != nil {
		return nil, false
	}

	return &installed, true
}

// Save writes the marker atomically (tmp + rename), like the PHP
// writeWatchPauseState helper.
func (i *Installed) Save(p Paths, key string) error {
	raw, err := json.MarshalIndent(i, "", "  ")
	if err != nil {
		return err
	}

	target := p.InstalledPath(key)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}

	return os.Rename(tmp, target)
}

// Remove deletes the marker (uninstall step '删除安装配置').
func RemoveInstalled(p Paths, key string) error {
	err := os.Remove(p.InstalledPath(key))
	if os.IsNotExist(err) {
		return nil
	}

	return err
}

// SetDependency merges one endpoint's package states and recomputes the
// overall status exactly like the PHP resolveOverallStatus: failed beats
// pending beats installed; no rows means none.
func (i *Installed) SetDependency(endpoint string, statuses map[string]DepStatus) {
	if i.Dependencies == nil {
		i.Dependencies = map[string]map[string]DepStatus{}
	}

	if len(statuses) == 0 {
		delete(i.Dependencies, endpoint)
	} else {
		i.Dependencies[endpoint] = statuses
	}

	i.refreshStatus()
}

func (i *Installed) refreshStatus() {
	hasFailed, hasPending, hasRow := false, false, false
	for _, endpoint := range i.Dependencies {
		for _, status := range endpoint {
			hasRow = true
			switch status.Status {
			case "failed":
				hasFailed = true
			case "pending":
				hasPending = true
			}
		}
	}

	switch {
	case !hasRow:
		i.DependencyStatus = "none"
	case hasFailed:
		i.DependencyStatus = "failed"
	case hasPending:
		i.DependencyStatus = "pending"
	default:
		i.DependencyStatus = "installed"
	}

	i.DependencyUpdatedAt = nowStamp()
}

func nowStamp() string { return time.Now().Format("2006-01-02 15:04:05") }

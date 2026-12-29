package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Manifest is the declarative plugin package descriptor (config/info.json),
// the Go counterpart of the PHP config/info.php. Field names mirror the plan's
// section 6 package format.
type Manifest struct {
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Author      string          `json:"author"`
	Version     string          `json:"version"`
	Type        string          `json:"type"`
	Icon        string          `json:"icon"`
	Cover       string          `json:"cover"`
	SupportApp  json.RawMessage `json:"support_app"`
	// Template overrides the frontend deployment base per endpoint
	// (e.g. {"admin": "template/standalone/plugin"}), relative to the
	// project root. The plugin key directory is appended to the base.
	Template map[string]string `json:"template,omitempty"`
	// StandaloneTemplates maps a client endpoint to a project-relative target
	// directory where its whole tree is deployed (e.g. "ai-client" =>
	// "template/ai-client"), mirroring PHP config/info.php standalone_templates.
	// Unlike Template, the plugin key is not appended to the target.
	StandaloneTemplates map[string]string `json:"standalone_templates,omitempty"`
	// Resource overrides plugin-local asset roots; template defaults to
	// "resource/template" (mirrors PHP core/business/config/plugin.php).
	Resource struct {
		Template string `json:"template,omitempty"`
	} `json:"resource,omitempty"`
	Require struct {
		Composer map[string]string `json:"composer"`
		Plugins  []string          `json:"plugins"`
	} `json:"require"`
	NpmRequire struct {
		Admin  map[string]string `json:"admin"`
		Web    map[string]string `json:"web"`
		Common map[string]string `json:"common"`
	} `json:"npm_require"`
	Uninstall struct {
		DropTables    bool  `json:"drop_tables"`
		RemoveDeps    bool  `json:"remove_dependencies"`
		Undeletable   bool  `json:"undeletable"`
		RemoveUploads *bool `json:"remove_upload"`
	} `json:"uninstall"`
}

// LoadManifest reads and validates plugin/{key}/config/info.json (with legacy
// config/plugin.json and plugin/{key}/plugin.json fallbacks). The type field
// must carry the madong prefix (madong or madong:*) like the PHP
// PluginService::getLocalModules guard.
func LoadManifest(p Paths, key string) (*Manifest, error) {
	raw, err := os.ReadFile(p.ManifestPath(key))
	if err != nil {
		return nil, fmt.Errorf("插件配置文件不存在: %w", err)
	}

	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("插件配置文件格式错误: %w", err)
	}

	if manifest.Key == "" {
		manifest.Key = key
	}

	if manifest.Key != key {
		return nil, fmt.Errorf("插件标识不一致: 配置为 %q, 目录为 %q", manifest.Key, key)
	}

	if manifest.Version == "" {
		manifest.Version = "1.0.0"
	}

	if manifest.Type == "" {
		manifest.Type = "madong:app"
	}

	if !strings.HasPrefix(manifest.Type, "madong") {
		return nil, fmt.Errorf("插件类型 %q 不是 madong 插件", manifest.Type)
	}

	return &manifest, nil
}

// StandaloneTargets returns validated standalone_templates mappings
// (endpoint -> project-relative target), skipping absolute or escaping paths
// the way PHP Install.php does.
func (m *Manifest) StandaloneTargets() map[string]string {
	out := map[string]string{}
	if m == nil {
		return out
	}
	for endpoint, target := range m.StandaloneTemplates {
		if !validEndpointName(endpoint) {
			continue
		}
		raw := strings.TrimSpace(target)
		if raw == "" || strings.Contains(raw, "..") ||
			strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") ||
			(len(raw) >= 2 && raw[1] == ':') {
			continue
		}
		target = strings.Trim(raw, "/\\")
		if target == "" {
			continue
		}
		out[endpoint] = target
	}
	return out
}

// SupportApps normalizes support_app (JSON array, single string, or a
// comma-separated string) into a deduplicated slice, mirroring the PHP
// normalizeSupportApps. Self references are kept: callers skip them.
func (m *Manifest) SupportApps() []string {
	fields := []string{}
	if len(m.SupportApp) > 0 {
		var single string
		if json.Unmarshal(m.SupportApp, &single) == nil {
			fields = splitCSV(single)
		} else {
			var list []string
			if json.Unmarshal(m.SupportApp, &list) == nil {
				fields = list
			}
		}
	}

	seen := map[string]bool{}
	out := []string{}
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" || seen[field] {
			continue
		}

		seen[field] = true
		out = append(out, field)
	}

	return out
}

// supportAppCSV renders support_app the way sys_plugin stores it: a
// comma-separated string.
func (m *Manifest) supportAppCSV() string {
	return strings.Join(m.SupportApps(), ",")
}

func splitCSV(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return r == ',' })
}

// Package config loads the AI plugin's static configuration (converted from
// PHP config/ai.php and config/process.php) and runtime settings stored in
// ai_setting, plus the MCP tool whitelist declared by other plugins.
package config

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/db"
	"madong/config"
)

// Config mirrors PHP plugin/ai/config/ai.php for static strategies.
type Config struct {
	Enable  bool             `json:"enable"`
	Debug   bool             `json:"debug"`
	Version string           `json:"version"`
	Tools   []map[string]any `json:"tools"`
	Context []map[string]any `json:"context"`
	MCP     struct {
		Enabled        bool     `json:"enabled"`
		Surfaces       []string `json:"surfaces"`
		Allow          []string `json:"allow"`
		Deny           []string `json:"deny"`
		ExcludeSources []string `json:"exclude_sources"`
	} `json:"mcp"`
	Queue struct {
		Agent   string `json:"agent"`
		Flow    string `json:"flow"`
		Sandbox string `json:"sandbox"`
	} `json:"queue"`
	Realtime struct {
		WSPath        string `json:"ws_path"`
		Transport     string `json:"transport"`
		PushChannel   string `json:"push_channel"`
		ChannelListen string `json:"channel_listen"`
		TicketTTLS    int    `json:"ticket_ttl_s"`
		AllowToken    bool   `json:"allow_token"`
		HeartbeatS    int    `json:"heartbeat_s"`
		IdleTimeoutS  int    `json:"idle_timeout_s"`
		StreamTTLS    int    `json:"stream_ttl_s"`
		StreamMax     int    `json:"stream_max"`
	} `json:"realtime"`
	Capability struct {
		VectorDriver string `json:"vector_driver"`
	} `json:"capability"`
	ArtifactStorageDriver string            `json:"artifact_storage_driver"`
	Limits                map[string]int    `json:"limits"`
	Defaults              map[string]string `json:"defaults"`
}

// Workers mirrors PHP plugin/ai/config/process.php for Go in-process workers.
type Workers struct {
	WS       WorkerEntry `json:"ai-ws"`
	Agent    WorkerEntry `json:"ai-agent-worker"`
	Flow     WorkerEntry `json:"ai-flow-worker"`
	Sandbox  WorkerEntry `json:"ai-sandbox-worker"`
	Schedule WorkerEntry `json:"ai-scheduler"`
}

type WorkerEntry struct {
	Path      string `json:"path"`
	Enabled   bool   `json:"enabled"`
	Count     int    `json:"count"`
	Queue     string `json:"queue"`
	Heartbeat string `json:"heartbeat_name"`
	IntervalS int    `json:"interval_s"`
}

var staticCfg Config

// Init loads the compiled-in static configuration and worker topology bytes
// embedded by the plugin root package.
func Init(raw, workers []byte) {
	staticCfg = Config{}
	_ = json.Unmarshal(raw, &staticCfg)
	_ = json.Unmarshal(workers, &workersCfg)
}

var workersCfg Workers

// Static returns the compiled-in static configuration.
func Static() Config { return staticCfg }

// LoadWorkers returns the compiled-in worker topology.
func LoadWorkers() (Workers, error) {
	return workersCfg, nil
}

// Limit returns a configured static limit with a fallback.
func Limit(name string, fallback int) int {
	if v, ok := staticCfg.Limits[name]; ok && v > 0 {
		return v
	}
	return fallback
}

var (
	settingsMu sync.RWMutex
	settings   map[string]string
)

// Settings returns ai_setting values merged over static defaults.
func Settings(ctx context.Context) map[string]string {
	settingsMu.RLock()
	if settings != nil {
		out := make(map[string]string, len(settings))
		for k, v := range settings {
			out[k] = v
		}
		settingsMu.RUnlock()
		return out
	}
	settingsMu.RUnlock()

	merged := make(map[string]string, len(staticCfg.Defaults))
	for k, v := range staticCfg.Defaults {
		merged[k] = v
	}
	rows, err := db.Select[struct {
		Key   string `db:"key"`
		Value string `db:"value"`
	}](ctx, "SELECT `key`, COALESCE(`value`, '') AS `value` FROM ai_setting WHERE deleted_at IS NULL")
	if err == nil {
		for _, row := range rows {
			merged[row.Key] = row.Value
		}
	}
	settingsMu.Lock()
	settings = merged
	settingsMu.Unlock()
	return Settings(ctx)
}

// FlushSettings clears the in-memory settings cache.
func FlushSettings() {
	settingsMu.Lock()
	settings = nil
	settingsMu.Unlock()
}

// Get returns one runtime setting with fallback to defaults.
func Get(ctx context.Context, key string) string {
	return Settings(ctx)[key]
}

// GetInt returns one runtime setting parsed as int.
func GetInt(ctx context.Context, key string, fallback int) int {
	v, err := strconv.Atoi(Get(ctx, key))
	if err != nil {
		return fallback
	}
	return v
}

// GetBool returns one runtime setting parsed as bool.
func GetBool(ctx context.Context, key string) bool {
	return Get(ctx, key) == "1" || strings.EqualFold(Get(ctx, key), "true")
}

var (
	mcpMu      sync.RWMutex
	mcpAllow   map[string]bool
	mcpDeny    []string
	mcpLoaded  bool
	allowPHPRe = regexp.MustCompile(`'allow'\s*=>\s*\[([^\]]*)\]`)
)

// MCPToolAllowed checks the global allow/deny policy and the mcp.allow
// declarations aggregated from other plugins' config/ai.php or config/ai.json.
func MCPToolAllowed(pluginKey, toolCode string) bool {
	mcpMu.RLock()
	if !mcpLoaded {
		mcpMu.RUnlock()
		loadMCPPolicy()
		mcpMu.RLock()
	}
	allowed := mcpAllow[toolCode]
	deny := append([]string(nil), mcpDeny...)
	mcpMu.RUnlock()

	if !staticCfg.MCP.Enabled {
		return false
	}
	for _, pattern := range deny {
		if matched, _ := filepath.Match(pattern, toolCode); matched {
			return false
		}
	}
	return allowed
}

// MCPAllowedNames returns the sorted, deduplicated whitelist aggregated from
// backend/config/ai.json, plugin/ai/config/ai.json and every business plugin's
// config/ai.json (or legacy config/ai.php), mirroring PHP AiPluginConfig::allow.
func MCPAllowedNames() []string {
	mcpMu.RLock()
	if !mcpLoaded {
		mcpMu.RUnlock()
		loadMCPPolicy()
		mcpMu.RLock()
	}
	out := make([]string, 0, len(mcpAllow))
	for name := range mcpAllow {
		out = append(out, name)
	}
	mcpMu.RUnlock()
	sort.Strings(out)
	return out
}

func loadMCPPolicy() {
	mcpMu.Lock()
	defer mcpMu.Unlock()
	if mcpLoaded {
		return
	}
	mcpAllow = map[string]bool{}
	mcpDeny = append([]string(nil), staticCfg.MCP.Deny...)
	for _, pattern := range staticCfg.MCP.Allow {
		mcpAllow[pattern] = true
	}

	cfg := config.Get()
	root := backendRoot()
	// Application-level allow may promote framework built-in tools past
	// exclude_sources, mirroring PHP backend/config/ai.php.
	collectMCPAllow(filepath.Join(root, "config", "ai.json"), mcpAllow)
	collectMCPAllow(filepath.Join(root, "config", "ai.php"), mcpAllow)

	pluginRoot := cfg.Plugin.Root
	if !filepath.IsAbs(pluginRoot) {
		pluginRoot = filepath.Join(root, pluginRoot)
	}
	entries, err := os.ReadDir(pluginRoot)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			key := entry.Name()
			// ai's own ai.json is the global strategy, not a business declaration.
			if key == "ai" {
				continue
			}
			excluded := false
			for _, skip := range staticCfg.MCP.ExcludeSources {
				if skip == "plugin/"+key {
					excluded = true
					break
				}
			}
			if excluded {
				continue
			}
			collectMCPAllow(filepath.Join(pluginRoot, key, "config", "ai.json"), mcpAllow)
			collectMCPAllow(filepath.Join(pluginRoot, key, "config", "ai.php"), mcpAllow)
		}
	}
	mcpLoaded = true
}

// backendRoot locates the backend directory that holds config/ and plugin/.
// It falls back to walking upwards from the current working directory so the
// policy also resolves when called from plugin subpackages or tests.
func backendRoot() string {
	cfg := config.Get()
	if cfg != nil && cfg.BasePath != "" {
		if _, err := os.Stat(filepath.Join(cfg.BasePath, "plugin")); err == nil {
			return cfg.BasePath
		}
	}
	if dir, err := os.Getwd(); err == nil {
		for cur := dir; ; cur = filepath.Dir(cur) {
			if _, err := os.Stat(filepath.Join(cur, "plugin", "ai", "config", "ai.json")); err == nil {
				return cur
			}
			if filepath.Dir(cur) == cur {
				break
			}
		}
	}
	if cfg != nil {
		return cfg.BasePath
	}
	return ""
}

func collectMCPAllow(file string, out map[string]bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return
	}
	if strings.HasSuffix(file, ".json") {
		var doc struct {
			MCP struct {
				Allow []string `json:"allow"`
			} `json:"mcp"`
		}
		if json.Unmarshal(raw, &doc) == nil {
			for _, item := range doc.MCP.Allow {
				if item = strings.TrimSpace(item); item != "" {
					out[item] = true
				}
			}
		}
		return
	}
	if m := allowPHPRe.FindStringSubmatch(string(raw)); len(m) == 2 {
		for _, item := range strings.Split(m[1], ",") {
			item = strings.Trim(strings.TrimSpace(item), "'\"")
			if item != "" {
				out[item] = true
			}
		}
	}
}

// FlushMCPPolicy clears the aggregated whitelist cache.
func FlushMCPPolicy() {
	mcpMu.Lock()
	mcpLoaded = false
	mcpMu.Unlock()
}

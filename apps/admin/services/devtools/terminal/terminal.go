// Package terminal holds the business logic for /terminal/*: the whitelisted
// command catalog, config persistence in sys_config, and command execution.
// Data access lives in services/terminal.
package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ConfigGroup = "terminal"
	ConfigCode  = "config"
	// execTimeout caps a single terminal command so a stream cannot hang forever.
	execTimeout = 5 * time.Minute
)

// commandSpec is one fixed, non-interactive argv vector. User input never
// reaches a shell; only catalog keys and a known package-manager token are
// substituted into a fixed template.
type commandSpec struct {
	Key         string
	Name        string
	Group       string
	Description string
	Args        []string // fixed argv (nil when PMOp is used)
	PMOp        string   // install / build, resolved through pmTemplates
	Cwd         string   // {backend_root} or {project_root}/...
}

// pmTemplates maps a known package manager + operation to a fixed argv vector.
var pmTemplates = map[string]map[string][]string{
	"npm": {
		"install": {"npm", "install"},
		"build":   {"npm", "run", "build:integrated"},
		"check":   {"npm", "--version"},
	},
	"cnpm": {
		"install": {"cnpm", "install"},
		"build":   {"cnpm", "run", "build:integrated"},
		"check":   {"cnpm", "--version"},
	},
	"pnpm": {
		"install": {"pnpm", "install"},
		"build":   {"pnpm", "run", "build:integrated"},
		"check":   {"pnpm", "--version"},
	},
	"yarn": {
		"install": {"yarn", "install"},
		"build":   {"yarn", "run", "build:integrated"},
		"check":   {"yarn", "--version"},
	},
}

// catalog is the complete set of commands this Go backend may execute.
// It intentionally has no PHP/Composer commands: server commands invoke the
// Go toolchain and this project's CLI, front-end commands invoke the configured
// Node package manager against the shared admin template.
var catalog = buildCatalog()

func buildCatalog() map[string]commandSpec {
	specs := []commandSpec{
		// test group: environment checks
		{Key: "check.go", Name: "检查Go版本", Group: "test", Description: "检查Go版本", Args: []string{"go", "version"}, Cwd: "{backend_root}"},
		{Key: "check.node", Name: "检查Node.js版本", Group: "test", Description: "检查Node.js版本", Args: []string{"node", "--version"}, Cwd: "{backend_root}"},
		{Key: "check.npm", Name: "检查NPM版本", Group: "test", Description: "检查NPM版本", Args: []string{"npm", "--version"}, Cwd: "{backend_root}"},
		{Key: "check.pnpm", Name: "检查PNPM版本", Group: "test", Description: "检查PNPM版本", Args: []string{"pnpm", "--version"}, Cwd: "{backend_root}"},

		// install group: Go module dependencies + admin frontend dependencies
		{Key: "install.server", Name: "安装Server后端依赖", Group: "install", Description: "安装Server后端依赖", Args: []string{"go", "mod", "download"}, Cwd: "{backend_root}"},
		{Key: "install.admin", Name: "安装Admin前端依赖", Group: "install", Description: "安装Admin前端依赖", PMOp: "install", Cwd: "{project_root}/template/admin"},

		// build group: Go build + admin frontend build
		{Key: "build.server", Name: "构建Server后端", Group: "build", Description: "构建Server后端", Args: []string{"go", "build", "./..."}, Cwd: "{backend_root}"},
		{Key: "build.admin", Name: "构建Admin前端", Group: "build", Description: "构建Admin前端", PMOp: "build", Cwd: "{project_root}/template/admin"},

		// custom group: diagnostics and Go CLI maintenance commands
		{Key: "custom.test", Name: "测试命令", Group: "custom", Description: "测试自定义命令", Args: []string{"echo", "Hello, World!"}, Cwd: "{backend_root}"},
		{Key: "custom.list-files", Name: "列出文件", Group: "custom", Description: "列出当前目录文件", Args: []string{"dir"}, Cwd: "{backend_root}"},
		{Key: "migrate.status", Name: "查看迁移状态", Group: "custom", Description: "查看数据库迁移状态", Args: []string{"go", "run", ".", "migrate:status"}, Cwd: "{backend_root}"},
		{Key: "cache.clear", Name: "清理缓存", Group: "custom", Description: "清理应用缓存", Args: []string{"go", "run", ".", "cache:clear"}, Cwd: "{backend_root}"},
		{Key: "lang.check", Name: "检查语言包", Group: "custom", Description: "校验框架翻译包", Args: []string{"go", "run", ".", "madong:lang:check"}, Cwd: "{backend_root}"},
	}

	if runtime.GOOS != "windows" {
		for i := range specs {
			switch specs[i].Key {
			case "custom.list-files":
				specs[i].Args = []string{"ls", "-la"}
			case "custom.test":
				specs[i].Args = []string{"echo", "Hello, World!"}
			}
		}
	}

	// Windows has no standalone echo binary; use a fixed cmd.exe argv.
	if runtime.GOOS == "windows" {
		for i := range specs {
			if specs[i].Key == "custom.test" {
				specs[i].Args = []string{"cmd", "/c", "echo Hello, World!"}
			}
		}
	}

	out := make(map[string]commandSpec, len(specs))
	for _, spec := range specs {
		if len(spec.Args) > 0 || spec.PMOp != "" {
			out[spec.Key] = spec
		}
	}

	return out
}

// Config is the persisted terminal configuration.
type Config struct {
	Enabled           bool                         `json:"enabled"`
	NpmPackageManager string                       `json:"npm_package_manager"`
	NpmRegistry       string                       `json:"npm_registry"`
	Timeout           int                          `json:"timeout"`
	Whitelist         []string                     `json:"whitelist"`
	PackageManagers   map[string]map[string]string `json:"package_managers"`
	FrontendPrograms  any                          `json:"frontend_programs"`
	Registries        map[string]any               `json:"registries"`
}

func defaultConfig() Config {
	keys := make([]string, 0, len(catalog))
	for key := range catalog {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	return Config{
		Enabled:           true,
		NpmPackageManager: "pnpm",
		NpmRegistry:       "npm",
		Timeout:           300,
		Whitelist:         keys,
		PackageManagers: map[string]map[string]string{
			"npm":  {"name": "NPM", "install": "npm install", "build": "npm run build", "check": "npm --version"},
			"cnpm": {"name": "CNPM", "install": "cnpm install", "build": "cnpm run build", "check": "cnpm --version"},
			"pnpm": {"name": "PNPM", "install": "pnpm install", "build": "pnpm run build", "check": "pnpm --version"},
			"yarn": {"name": "YARN", "install": "yarn install", "build": "yarn build", "check": "yarn --version"},
		},
		FrontendPrograms: []any{},
		Registries: map[string]any{
			"npm": map[string]string{"npm": "https://registry.npmjs.org/", "taobao": "https://registry.npmmirror.com/", "current": "npm"},
		},
	}
}

// LoadConfig reads the persisted terminal config, falling back to defaults.
func LoadConfig(ctx context.Context) (Config, error) {
	row, found, err := FindConfig(ctx, ConfigGroup, ConfigCode)
	if err != nil {
		return Config{}, err
	}
	if !found {
		return defaultConfig(), nil
	}

	cfg := defaultConfig()
	if row.Content != nil && *row.Content != "" {
		if err := json.Unmarshal([]byte(*row.Content), &cfg); err != nil {
			return Config{}, err
		}
	}
	if cfg.PackageManagers == nil {
		cfg.PackageManagers = defaultConfig().PackageManagers
	}
	if cfg.FrontendPrograms == nil {
		cfg.FrontendPrograms = []any{}
	}
	if cfg.Registries == nil {
		cfg.Registries = defaultConfig().Registries
	}
	if cfg.NpmPackageManager == "" {
		cfg.NpmPackageManager = defaultConfig().NpmPackageManager
	}
	// A whitelist persisted by an older catalog (PHP/Composer keys) must not
	// hide the current Go command set; reset only when stale keys are present.
	for _, key := range cfg.Whitelist {
		if _, ok := catalog[key]; !ok {
			cfg.Whitelist = defaultConfig().Whitelist
			break
		}
	}

	return cfg, nil
}

// SaveConfig applies the submitted body to the terminal config and persists
// it. bindBody is invoked after LoadConfig, preserving the original order.
func SaveConfig(ctx context.Context, uid int64, bindBody func() (map[string]any, error)) error {
	cfg, err := LoadConfig(ctx)
	if err != nil {
		return err
	}

	body, err := bindBody()
	if err != nil {
		return err
	}

	if value, ok := body["enabled"]; ok {
		cfg.Enabled, _ = value.(bool)
	}
	if value, ok := body["npm_package_manager"].(string); ok && value != "" {
		if _, known := pmTemplates[value]; !known {
			return errors.New("不支持的包管理器: " + value)
		}
		cfg.NpmPackageManager = value
	}
	if value, ok := body["npm_registry"].(string); ok && value != "" {
		cfg.NpmRegistry = value
	}
	if value, ok := body["package_managers"].(map[string]any); ok {
		parsed, err := convertStringMap(value)
		if err != nil {
			return errors.New("package_managers 格式错误")
		}
		cfg.PackageManagers = parsed
	}
	if raw, ok := body["whitelist"]; ok {
		allowed, ok := parseWhitelist(raw)
		if !ok {
			return errors.New("命令白名单包含不允许的命令")
		}
		cfg.Whitelist = allowed
	}

	return saveConfig(ctx, cfg, uid)
}

// commandGroups defines the terminal toolbar for the shared admin frontend.
// The four group ids/icons match the shared template; command keys are Go-native.
var commandGroups = []struct {
	ID       string
	Name     string
	Icon     string
	Commands []string
}{
	{
		ID: "test", Name: "测试", Icon: "ant-design:code-outlined",
		Commands: []string{"check.go", "check.node", "check.npm", "check.pnpm"},
	},
	{
		ID: "install", Name: "安装依赖", Icon: "ant-design:download-outlined",
		Commands: []string{"install.server", "install.admin"},
	},
	{
		ID: "build", Name: "重新发布", Icon: "ant-design:tag-outlined",
		Commands: []string{"build.server", "build.admin"},
	},
	{
		ID: "custom", Name: "自定义命令", Icon: "ant-design:code-square-outlined",
		Commands: []string{"custom.test", "custom.list-files", "migrate.status", "cache.clear", "lang.check"},
	},
}

// Commands answers GET /terminal/commands with the whitelisted catalog
// grouped in the frontend's command_groups shape.
func Commands(ctx context.Context) ([]map[string]any, error) {
	cfg, err := LoadConfig(ctx)
	if err != nil {
		return nil, err
	}

	allowed := make(map[string]bool, len(cfg.Whitelist))
	for _, key := range cfg.Whitelist {
		allowed[key] = true
	}

	out := make([]map[string]any, 0, len(commandGroups))
	for _, group := range commandGroups {
		commands := make([]map[string]any, 0, len(group.Commands))
		for _, key := range group.Commands {
			spec, ok := catalog[key]
			if !ok || !allowed[key] {
				continue
			}
			commands = append(commands, map[string]any{"key": spec.Key, "name": spec.Name})
		}
		out = append(out, map[string]any{
			"id":       group.ID,
			"name":     group.Name,
			"icon":     group.Icon,
			"commands": commands,
		})
	}

	return out, nil
}

// Resolved is a concrete, safe command ready to execute.
type Resolved struct {
	Key     string
	Name    string
	Display string
	Args    []string
	Dir     string
	Timeout time.Duration
}

// Resolve validates a command key (including the frontend's optional
// ".npm"/".pnpm"/".cnpm"/".yarn" suffix), builds its fixed argv, and resolves
// its working directory against the backend root.
func Resolve(ctx context.Context, key, backendRoot string) (Resolved, error) {
	cfg, err := LoadConfig(ctx)
	if err != nil {
		return Resolved{}, err
	}
	if !cfg.Enabled {
		return Resolved{}, errors.New("Terminal服务未启用")
	}

	baseKey := stripPackageManagerSuffix(key, cfg)
	allowed := make(map[string]bool, len(cfg.Whitelist))
	for _, item := range cfg.Whitelist {
		allowed[item] = true
	}
	spec, ok := catalog[baseKey]
	if !ok || !allowed[baseKey] {
		return Resolved{}, errors.New("错误：命令不允许执行或不存在: " + key)
	}

	args := append([]string(nil), spec.Args...)
	if spec.PMOp != "" {
		pm := cfg.NpmPackageManager
		if _, known := pmTemplates[pm]; !known {
			return Resolved{}, errors.New("未配置有效的包管理器: " + pm)
		}
		args = append([]string(nil), pmTemplates[pm][spec.PMOp]...)
	}
	if len(args) == 0 {
		return Resolved{}, errors.New("错误：命令不允许执行或不存在: " + key)
	}

	if backendRoot == "" {
		backendRoot, _ = os.Getwd()
	}
	backendRoot = filepath.Clean(backendRoot)
	projectRoot := filepath.Dir(backendRoot)
	dir := strings.NewReplacer(
		"{backend_root}", backendRoot,
		"{project_root}", projectRoot,
	).Replace(spec.Cwd)
	dir = filepath.FromSlash(dir)

	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return Resolved{}, fmt.Errorf("工作目录不存在: %s", dir)
	}

	timeout := time.Duration(cfg.Timeout) * time.Second
	if timeout <= 0 || timeout > execTimeout {
		timeout = execTimeout
	}

	return Resolved{
		Key:     baseKey,
		Name:    spec.Name,
		Display: strings.Join(args, " "),
		Args:    args,
		Dir:     dir,
		Timeout: timeout,
	}, nil
}

func stripPackageManagerSuffix(key string, cfg Config) string {
	parts := strings.Split(key, ".")
	if len(parts) < 3 {
		return key
	}
	last := parts[len(parts)-1]
	if _, known := cfg.PackageManagers[last]; !known {
		if _, known := pmTemplates[last]; !known {
			return key
		}
	}
	return strings.Join(parts[:len(parts)-1], ".")
}

// OutputSink receives incremental stdout/stderr chunks from a running command.
type OutputSink func(chunk string) error

// ExecResult is the captured output of a whitelisted command.
type ExecResult struct {
	Success  bool   `json:"success"`
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

// Execute resolves a whitelisted command key and executes its fixed argv,
// streaming output chunks to sink as they arrive.
func Execute(ctx context.Context, key, backendRoot string, sink OutputSink) (ExecResult, error) {
	resolved, err := Resolve(ctx, key, backendRoot)
	if err != nil {
		return ExecResult{}, err
	}
	return ExecuteResolved(ctx, resolved, sink)
}

// ExecuteResolved runs an already validated command, streaming output chunks
// to sink as they arrive.
func ExecuteResolved(ctx context.Context, resolved Resolved, sink OutputSink) (ExecResult, error) {
	runCtx, cancel := context.WithTimeout(ctx, resolved.Timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, resolved.Args[0], resolved.Args[1:]...)
	cmd.Dir = resolved.Dir

	var mu sync.Mutex
	var buf bytes.Buffer
	collect := func(data []byte) {
		mu.Lock()
		defer mu.Unlock()
		buf.Write(data)
	}
	writer := &sinkWriter{
		collect: collect,
		sink:    sink,
	}
	cmd.Stdout = writer
	cmd.Stderr = writer

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	mu.Lock()
	output := strings.TrimRight(buf.String(), "\r\n")
	mu.Unlock()
	if len(output) > 16000 {
		output = output[:16000]
	}
	message := "命令执行成功"
	if exitCode != 0 {
		message = "命令执行失败，代码: " + strconv.Itoa(exitCode)
	}

	return ExecResult{Success: exitCode == 0, Message: message, ExitCode: exitCode, Output: output}, nil
}

type sinkWriter struct {
	collect func([]byte)
	sink    OutputSink
}

func (w *sinkWriter) Write(p []byte) (int, error) {
	w.collect(p)
	if w.sink != nil && len(p) > 0 {
		if err := w.sink(string(p)); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// RunWhitelisted resolves a whitelisted command key and captures its output.
func RunWhitelisted(ctx context.Context, key string) (ExecResult, error) {
	return Execute(ctx, key, "", nil)
}

// --- sys_config persistence ----------------------------------------------

func saveConfig(ctx context.Context, cfg Config, uid int64) error {
	content, err := json.Marshal(cfg)
	if err != nil {
		return err
	}

	row, found, err := FindConfig(ctx, ConfigGroup, ConfigCode)
	if err != nil {
		return err
	}

	values := db.Values{
		"content":    string(content),
		"updated_at": time.Now().Unix(),
	}
	// StampUpdatedBy only fills updated_by when absent; values has no such key.
	if uid != 0 {
		values["updated_by"] = uid
	}

	if !found {
		values["id"] = snowflake.Next()
		values["source"] = "system"
		values["group_code"] = ConfigGroup
		values["code"] = ConfigCode
		values["name"] = "终端配置"
		values["is_sys"] = 1
		values["enabled"] = 1
		values["created_at"] = time.Now().Unix()
		if uid != 0 {
			values["created_by"] = uid
		}
		return Insert(ctx, values)
	}

	return UpdateByID(ctx, row.ID, values)
}

func parseWhitelist(raw any) ([]string, bool) {
	var items []string
	switch typed := raw.(type) {
	case []any:
		for _, item := range typed {
			text, _ := item.(string)
			items = append(items, strings.TrimSpace(text))
		}
	case []string:
		items = append(items, typed...)
	case string:
		for _, part := range strings.Split(typed, ",") {
			items = append(items, strings.TrimSpace(part))
		}
	default:
		return nil, false
	}

	out := make([]string, 0, len(items))
	seen := make(map[string]bool)
	for _, key := range items {
		if key == "" {
			continue
		}
		if _, ok := catalog[key]; !ok {
			return nil, false
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	sort.Strings(out)

	return out, true
}

func convertStringMap(value map[string]any) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string, len(value))
	for key, raw := range value {
		nested, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("invalid manager entry")
		}
		entry := make(map[string]string, len(nested))
		for field, item := range nested {
			text, ok := item.(string)
			if !ok {
				return nil, errors.New("invalid manager field")
			}
			entry[field] = text
		}
		out[key] = entry
	}

	return out, nil
}

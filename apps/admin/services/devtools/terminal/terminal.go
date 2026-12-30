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
	"io"
	"madong/config"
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

// distPublish describes a post-build copy from a frontend dist directory into
// the served public/ directory (mirroring the PHP terminal build command).
type distPublish struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// commandSpec is one fixed, non-interactive argv vector. User input never
// reaches a shell; only catalog keys and a known package-manager token are
// substituted into a fixed template.
type commandSpec struct {
	Key         string       `json:"key,omitempty"`
	Name        string       `json:"name"`
	Group       string       `json:"group"`
	Description string       `json:"description"`
	Args        []string     `json:"args,omitempty"`         // fixed argv (nil when PMOp is used)
	WindowsArgs []string     `json:"windows_args,omitempty"` // optional Windows argv override
	UnixArgs    []string     `json:"unix_args,omitempty"`    // optional non-Windows argv override
	PMOp        string       `json:"pm_op,omitempty"`        // install / build, resolved through pmTemplates
	Cwd         string       `json:"cwd"`                    // {backend_root} or {project_root}/...
	PublishDist *distPublish `json:"publish_dist,omitempty"` // optional post-success dist publish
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

// The command catalog, extra PATH entries and toolbar groups are loaded from
// backend/config/terminal.json (the Go counterpart of PHP config/terminal.php),
// so new commands and toolchain paths can be added without changing Go code.
// Built-in defaults apply when the file is absent or malformed.
var staticTerminal = loadStaticTerminal()
var (
	catalog       = staticTerminal.Commands
	extraPaths    = staticTerminal.ExtraPaths
	commandGroups = staticTerminal.Groups
)

// staticTerminalData is the parsed backend/config/terminal.json.
type staticTerminalData struct {
	Commands   map[string]commandSpec
	ExtraPaths []string
	Groups     []commandGroup
	Defaults   Config
}

type rawStaticTerminal struct {
	Enabled           *bool                        `json:"enabled"`
	NpmPackageManager string                       `json:"npm_package_manager"`
	NpmRegistry       string                       `json:"npm_registry"`
	ExtraPath         *[]string                    `json:"extra_path"`
	PackageManagers   map[string]map[string]string `json:"package_managers"`
	Execution         struct {
		Timeout int `json:"timeout"`
	} `json:"execution"`
	Registries       map[string]any         `json:"registries"`
	FrontendPrograms any                    `json:"frontend_programs"`
	Commands         map[string]commandSpec `json:"commands"`
	CommandGroups    []commandGroup         `json:"command_groups"`
}

// loadStaticTerminal reads backend/config/terminal.json (the Go counterpart of
// PHP config/terminal.php). Missing or malformed files fall back to the built-in
// catalog so the terminal still works in binary-only deployments.
func loadStaticTerminal() staticTerminalData {
	defaults := staticTerminalData{
		Commands:   buildCatalog(),
		ExtraPaths: []string{"{project_root}/.tools/go/bin"},
		Groups:     defaultGroups(),
		Defaults:   builtinConfigDefaults(),
	}
	path := findTerminalConfigPath()
	if path == "" {
		return defaults
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return defaults
	}
	var parsed rawStaticTerminal
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return defaults
	}

	out := staticTerminalData{
		Commands:   make(map[string]commandSpec),
		Groups:     parsed.CommandGroups,
		Defaults:   defaults.Defaults,
		ExtraPaths: defaults.ExtraPaths,
	}
	if parsed.ExtraPath != nil {
		out.ExtraPaths = append([]string(nil), (*parsed.ExtraPath)...)
	}
	if parsed.Enabled != nil {
		out.Defaults.Enabled = *parsed.Enabled
	}
	if parsed.NpmPackageManager != "" {
		out.Defaults.NpmPackageManager = parsed.NpmPackageManager
	}
	if parsed.NpmRegistry != "" {
		out.Defaults.NpmRegistry = parsed.NpmRegistry
	}
	if len(parsed.PackageManagers) > 0 {
		out.Defaults.PackageManagers = parsed.PackageManagers
	}
	if parsed.Execution.Timeout > 0 {
		out.Defaults.Timeout = parsed.Execution.Timeout
	}
	if len(parsed.Registries) > 0 {
		out.Defaults.Registries = parsed.Registries
	}
	if parsed.FrontendPrograms != nil {
		out.Defaults.FrontendPrograms = parsed.FrontendPrograms
	}

	for key, spec := range parsed.Commands {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(spec.Cwd) == "" {
			continue
		}
		if runtime.GOOS == "windows" && len(spec.WindowsArgs) > 0 {
			spec.Args = spec.WindowsArgs
		} else if runtime.GOOS != "windows" && len(spec.UnixArgs) > 0 {
			spec.Args = spec.UnixArgs
		}
		if len(spec.Args) == 0 && spec.PMOp == "" {
			continue
		}
		if spec.PMOp != "" {
			valid := false
			for _, ops := range pmTemplates {
				if _, ok := ops[spec.PMOp]; ok {
					valid = true
					break
				}
			}
			if !valid {
				continue
			}
		}
		if spec.Group == "" {
			spec.Group = "custom"
		}
		if spec.Name == "" {
			spec.Name = key
		}
		if spec.Description == "" {
			spec.Description = spec.Name
		}
		spec.Key = key
		out.Commands[key] = spec
	}
	if len(out.Commands) == 0 {
		return defaults
	}
	if len(out.Groups) == 0 {
		out.Groups = defaults.Groups
	}
	return out
}

// findTerminalConfigPath locates config/terminal.json from the configured
// backend root or by walking up from the current working directory.
func findTerminalConfigPath() string {
	if cfg := config.Get(); cfg != nil && cfg.BasePath != "" {
		candidate := cfg.Abs("config/terminal.json")
		if isTerminalConfig(candidate) {
			return candidate
		}
	}
	if dir, err := os.Getwd(); err == nil {
		for cur := dir; ; cur = filepath.Dir(cur) {
			candidate := filepath.Join(cur, "config", "terminal.json")
			if isTerminalConfig(candidate) {
				return candidate
			}
			if filepath.Dir(cur) == cur {
				break
			}
		}
	}
	return ""
}

func isTerminalConfig(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(path), "app.json"))
	return err == nil
}

func builtinConfigDefaults() Config {
	return Config{
		Enabled:           true,
		NpmPackageManager: "pnpm",
		NpmRegistry:       "npm",
		Timeout:           300,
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
		{Key: "build.admin", Name: "构建Admin前端", Group: "build", Description: "构建Admin前端", PMOp: "build", Cwd: "{project_root}/template/admin",
			PublishDist: &distPublish{From: "{project_root}/template/admin/dist", To: "{backend_root}/public/admin"}},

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

	cfg := staticTerminal.Defaults
	cfg.Whitelist = keys
	// LoadConfig unmarshals persisted JSON into this struct, which writes into
	// existing non-nil maps. Sharing maps with staticTerminal.Defaults would
	// cause concurrent map writes across simultaneous requests.
	cfg.PackageManagers = clonePackageManagers(staticTerminal.Defaults.PackageManagers)
	cfg.Registries = cloneAnyMap(staticTerminal.Defaults.Registries)
	cfg.FrontendPrograms = cloneAnyValue(staticTerminal.Defaults.FrontendPrograms)
	return cfg
}

func clonePackageManagers(src map[string]map[string]string) map[string]map[string]string {
	if src == nil {
		return nil
	}
	out := make(map[string]map[string]string, len(src))
	for key, inner := range src {
		copied := make(map[string]string, len(inner))
		for k, v := range inner {
			copied[k] = v
		}
		out[key] = copied
	}
	return out
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for key, value := range src {
		out[key] = cloneAnyValue(value)
	}
	return out
}

func cloneAnyValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneAnyMap(typed)
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = cloneAnyValue(item)
		}
		return out
	default:
		return value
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
	// Commands added to config/terminal.json must become available even when
	// sys_config already holds a whitelist snapshot from an earlier catalog.
	seen := make(map[string]bool, len(cfg.Whitelist))
	keys := make([]string, 0, len(catalog))
	for _, key := range cfg.Whitelist {
		if _, ok := catalog[key]; ok && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	for key := range catalog {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	cfg.Whitelist = keys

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

type commandGroup struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Icon     string   `json:"icon"`
	Commands []string `json:"commands"`
}

// defaultGroups defines the terminal toolbar for the shared admin frontend.
// The four group ids/icons match the shared template; command keys are Go-native.
func defaultGroups() []commandGroup {
	return []commandGroup{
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
	Key         string
	Name        string
	Display     string
	Args        []string
	Dir         string
	ExtraPath   string // toolchain directory appended to PATH for child processes
	PublishFrom string // optional built dist directory to publish after success
	PublishTo   string // optional served public/ destination
	Timeout     time.Duration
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
	replacer := strings.NewReplacer(
		"{backend_root}", backendRoot,
		"{project_root}", projectRoot,
	)
	dir := filepath.FromSlash(replacer.Replace(spec.Cwd))

	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return Resolved{}, fmt.Errorf("工作目录不存在: %s", dir)
	}

	// Configured extra_path entries are added to the child process PATH. Any
	// directory that does not exist is ignored, so toolchains are optional.
	extraDirs := make([]string, 0, len(extraPaths))
	for _, entry := range extraPaths {
		expanded := filepath.FromSlash(replacer.Replace(strings.TrimSpace(entry)))
		if expanded == "" || !filepath.IsAbs(expanded) {
			continue
		}
		if info, statErr := os.Stat(expanded); statErr == nil && info.IsDir() {
			extraDirs = append(extraDirs, expanded)
		}
	}
	extraPath := strings.Join(extraDirs, string(os.PathListSeparator))
	args = resolveBinaryInExtraPath(args, extraDirs)

	timeout := time.Duration(cfg.Timeout) * time.Second
	if timeout <= 0 || timeout > execTimeout {
		timeout = execTimeout
	}

	var publishFrom, publishTo string
	if spec.PublishDist != nil {
		publishFrom = filepath.FromSlash(replacer.Replace(strings.TrimSpace(spec.PublishDist.From)))
		publishTo = filepath.FromSlash(replacer.Replace(strings.TrimSpace(spec.PublishDist.To)))
	}

	return Resolved{
		Key:         baseKey,
		Name:        spec.Name,
		Display:     strings.Join(args, " "),
		Args:        args,
		Dir:         dir,
		ExtraPath:   extraPath,
		PublishFrom: publishFrom,
		PublishTo:   publishTo,
		Timeout:     timeout,
	}, nil
}

// resolveBinaryInExtraPath resolves the executable against configured extra
// directories when it is not already on the inherited PATH. Go's exec.Command
// uses the parent PATH for LookPath, so cmd.Env alone cannot find the binary.
func resolveBinaryInExtraPath(args, extraDirs []string) []string {
	if len(args) == 0 || len(extraDirs) == 0 {
		return args
	}
	if _, err := exec.LookPath(args[0]); err == nil {
		return args
	}
	out := append([]string(nil), args...)
	for _, dir := range extraDirs {
		candidate := filepath.Join(dir, args[0])
		if runtime.GOOS == "windows" && filepath.Ext(candidate) == "" {
			candidate += ".exe"
		}
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			out[0] = candidate
			break
		}
	}
	return out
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
	cmd.Env = withPathEnv(resolved.ExtraPath)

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
			// Surface launch failures (e.g. missing binary) in the terminal output.
			collect([]byte(err.Error()))
		}
	}

	// Frontend builds land in template/<app>/dist, while /admin serves
	// backend/public/admin. Publish the built assets on success so the terminal
	// "重新发布" flow matches the PHP version without a manual copy or restart.
	if err == nil && resolved.PublishFrom != "" && resolved.PublishTo != "" {
		if publishErr := publishBuiltDist(resolved.PublishFrom, resolved.PublishTo); publishErr != nil {
			collect([]byte("\n构建产物同步失败: " + publishErr.Error()))
			exitCode = 1
		} else {
			collect([]byte("\n已同步构建产物到 " + resolved.PublishTo))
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

// publishBuiltDist replaces the served public/ directory with the freshly
// built frontend dist directory. Refuses missing or incomplete dist output
// and overlapping source/destination paths to avoid deleting the source.
func publishBuiltDist(from, to string) error {
	from, to = filepath.Clean(from), filepath.Clean(to)
	info, err := os.Stat(from)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("构建目录不存在: %s", from)
	}
	if _, err := os.Stat(filepath.Join(from, "index.html")); err != nil {
		return fmt.Errorf("构建目录缺少 index.html: %s", from)
	}
	if from == to || strings.HasPrefix(to, from+string(os.PathSeparator)) {
		return errors.New("构建产物目标目录不能与源目录重叠")
	}

	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	if err := copyDistTree(from, to); err != nil {
		return fmt.Errorf("复制构建产物失败: %w", err)
	}
	return nil
}

func copyDistTree(from, to string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		src := filepath.Join(from, entry.Name())
		dst := filepath.Join(to, entry.Name())
		if entry.IsDir() {
			if err := copyDistTree(src, dst); err != nil {
				return err
			}
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			_ = in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// withPathEnv prepends extra to the PATH entry of the inherited environment,
// replacing the existing entry case-insensitively so Windows resolves the
// bundled toolchain binary as well as its child processes.
func withPathEnv(extra string) []string {
	env := os.Environ()
	if extra == "" {
		return env
	}
	sep := string(os.PathListSeparator)
	for i, item := range env {
		key, _, ok := strings.Cut(item, "=")
		if ok && strings.EqualFold(key, "PATH") {
			env[i] = key + "=" + extra + sep + os.Getenv(key)
			return env
		}
	}
	return append(env, "PATH="+extra+sep+os.Getenv("PATH"))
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

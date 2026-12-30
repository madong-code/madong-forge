// Package install holds installation and frontend template commands, matching
// PHP's app/command/install group.
package install

import (
	"archive/zip"
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"madong/apps/commands/registry"
	"madong/config"
)

type (
	downloadConfig = config.TemplateDownloadConfig
	mirrorConfig   = config.DownloadMirrorConfig
	variantConfig  = config.DownloadVariantConfig
)

// TemplateDownloadCommand is the Go port of PHP's madong-download:template.
// It clones or downloads the shared frontend templates into the workspace root
// so a backend-only checkout can be completed with `template/admin` and
// `template/web`.
type TemplateDownloadCommand struct {
	Admin        bool
	Web          bool
	Skills       bool
	Force        bool
	AdminVariant string
	Mirror       string
	Method       string
	Branch       string
	Repo         string // optional single-target URL override (useful for local/offline mirrors)
}

type downloadTarget struct {
	Name    string
	URL     string
	Dir     string
	Rel     string
	RepoKey string
}

type downloadOptions struct {
	Admin        bool
	Web          bool
	Skills       bool
	Force        bool
	AdminVariant string
	Mirror       string
	Method       string
	Branch       string
	Repo         string
}

func init() {
	cmd := &TemplateDownloadCommand{}
	registry.Register(registry.Entry{Source: "framework", CLI: cmd})
	registry.Register(registry.Entry{
		Source: "framework",
		Target: "madong-download:template",
		Handler: func(ctx context.Context, args []string) (string, error) {
			opts, err := parseTemplateArgs(args)
			if err != nil {
				return "", err
			}
			var lines []string
			err = DownloadTemplates(ctx, "", opts, func(line string) { lines = append(lines, line) })
			return strings.Join(lines, "\n"), err
		},
	})
}

func (c *TemplateDownloadCommand) Name() string { return "madong-download:template" }
func (c *TemplateDownloadCommand) Description() string {
	return "Download shared admin/web frontend templates into the workspace"
}
func (c *TemplateDownloadCommand) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.Admin, "admin", false, "Download admin template (template/admin)")
	f.BoolVar(&c.Web, "web", false, "Download web template (template/web)")
	f.BoolVar(&c.Skills, "skills", false, "Additionally download skills template (skills/)")
	f.BoolVar(&c.Force, "force", false, "Force update without confirmation")
	f.StringVar(&c.AdminVariant, "admin-variant", "", "Admin UI source: single/aura (default single)")
	f.StringVar(&c.Mirror, "mirror", "", "Download source: github / gitee / gitcode")
	f.StringVar(&c.Method, "method", "", "Download method: git / zip")
	f.StringVar(&c.Branch, "branch", "", "Git branch (default main)")
	f.StringVar(&c.Repo, "repo", "", "Override repository URL for a single selected template")
}

func (c *TemplateDownloadCommand) Run(ctx context.Context, out *console.Console) error {
	opts := downloadOptions{
		Admin:        c.Admin,
		Web:          c.Web,
		Skills:       c.Skills,
		Force:        c.Force,
		AdminVariant: c.AdminVariant,
		Mirror:       c.Mirror,
		Method:       c.Method,
		Branch:       c.Branch,
		Repo:         c.Repo,
	}
	return DownloadTemplates(ctx, "", opts, func(line string) { out.Line(line) })
}

func parseTemplateArgs(args []string) (downloadOptions, error) {
	var opts downloadOptions
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--admin" || arg == "-a":
			opts.Admin = true
		case arg == "--web" || arg == "-w":
			opts.Web = true
		case arg == "--skills" || arg == "-s":
			opts.Skills = true
		case arg == "--force" || arg == "-f":
			opts.Force = true
		case strings.HasPrefix(arg, "--admin-variant="):
			opts.AdminVariant = strings.TrimPrefix(arg, "--admin-variant=")
		case arg == "--admin-variant" && i+1 < len(args):
			i++
			opts.AdminVariant = args[i]
		case strings.HasPrefix(arg, "--mirror="):
			opts.Mirror = strings.TrimPrefix(arg, "--mirror=")
		case arg == "--mirror" && i+1 < len(args):
			i++
			opts.Mirror = args[i]
		case strings.HasPrefix(arg, "--method="):
			opts.Method = strings.TrimPrefix(arg, "--method=")
		case arg == "--method" && i+1 < len(args):
			i++
			opts.Method = args[i]
		case strings.HasPrefix(arg, "--branch="):
			opts.Branch = strings.TrimPrefix(arg, "--branch=")
		case arg == "--branch" || arg == "-b":
			if i+1 < len(args) {
				i++
				opts.Branch = args[i]
			}
		case strings.HasPrefix(arg, "--repo="):
			opts.Repo = strings.TrimPrefix(arg, "--repo=")
		case arg == "--repo" && i+1 < len(args):
			i++
			opts.Repo = args[i]
		default:
			return opts, fmt.Errorf("未知参数: %s", arg)
		}
	}
	return opts, nil
}

// workspaceRoot resolves the workspace root holding template/ (the parent of
// the backend directory in the standard layout), or honors
// MADONG_WORKSPACE_ROOT when set. Detection is layout-based so renaming the
// backend directory does not change where templates are downloaded.
func workspaceRoot() string {
	if override := strings.TrimSpace(os.Getenv("MADONG_WORKSPACE_ROOT")); override != "" {
		return override
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	base := cwd
	if cfg := config.Get(); cfg != nil && cfg.BasePath != "" {
		if rel, err := filepath.Rel(cfg.BasePath, cwd); err == nil &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			base = cfg.BasePath
		}
	}
	return config.WorkspaceRoot(base, config.Get().IsBinaryMode())
}

func resolveConfig(opts downloadOptions) (downloadConfig, string, mirrorConfig, error) {
	cfg := config.Get().Install.Download
	variant := opts.AdminVariant
	if variant == "" {
		variant = cfg.AdminVariant
	}
	if _, ok := cfg.AdminVariants[variant]; !ok {
		variant = cfg.AdminVariant
	}
	mirrorName := opts.Mirror
	if mirrorName == "" {
		mirrorName = cfg.Mirror
	}
	mirror, ok := cfg.Mirrors[mirrorName]
	if !ok {
		return cfg, variant, mirror, fmt.Errorf("未知镜像源: %s（允许: github/gitee/gitcode）", mirrorName)
	}
	method := opts.Method
	if method == "" {
		method = cfg.Method
	}
	if method != "git" && method != "zip" {
		return cfg, variant, mirror, fmt.Errorf("未知下载方式: %s（允许: git/zip）", method)
	}
	opts.Method = method
	return cfg, variant, mirror, nil
}

func mirrorChain(name string, cfg downloadConfig) []string {
	chain := []string{name}
	if !cfg.FallbackEnabled {
		return chain
	}
	for _, candidate := range cfg.FallbackMirrors {
		if candidate != name {
			chain = append(chain, candidate)
		}
	}
	return chain
}

func buildTargets(root string, cfg downloadConfig, variant string, opts downloadOptions) []downloadTarget {
	projects := []string{}
	if opts.Admin {
		projects = append(projects, "admin")
	}
	if opts.Web {
		projects = append(projects, "web")
	}
	if len(projects) == 0 {
		projects = []string{"admin", "web"}
	}

	repositories := map[string]string{}
	for _, name := range reverse(mirrorChain(resolveMirrorName(opts.Mirror, cfg), cfg)) {
		for key, repo := range cfg.Mirrors[name].Repositories {
			repositories[key] = repo
		}
	}

	targets := []downloadTarget{}
	for _, project := range projects {
		repoKey := project
		label := project
		if project == "admin" {
			v := cfg.AdminVariants[variant]
			repoKey = v.Repo
			label = v.Label
		}
		repoURL := repositories[repoKey]
		if opts.Repo != "" && len(projects) == 1 {
			repoURL = opts.Repo
		}
		if repoURL == "" {
			continue
		}
		rel := cfg.Templates[project]
		targets = append(targets, downloadTarget{
			Name:    label,
			URL:     repoURL,
			Dir:     filepath.Join(root, filepath.FromSlash(rel)),
			Rel:     rel,
			RepoKey: repoKey,
		})
	}
	if opts.Skills {
		repoURL := repositories["skills"]
		if opts.Repo != "" && len(targets) == 0 {
			repoURL = opts.Repo
		}
		if repoURL != "" {
			rel := cfg.Extra["skills"]
			targets = append(targets, downloadTarget{
				Name:    "Skills",
				URL:     repoURL,
				Dir:     filepath.Join(root, filepath.FromSlash(rel)),
				Rel:     rel,
				RepoKey: "skills",
			})
		}
	}
	return targets
}

func resolveMirrorName(name string, cfg downloadConfig) string {
	if _, ok := cfg.Mirrors[name]; ok {
		return name
	}
	return cfg.Mirror
}

func reverse(in []string) []string {
	out := make([]string, 0, len(in))
	for i := len(in) - 1; i >= 0; i-- {
		out = append(out, in[i])
	}
	return out
}

// DownloadTemplates clones or downloads the selected templates into root.
// An empty root resolves to the workspace root holding template/.
func DownloadTemplates(ctx context.Context, root string, opts downloadOptions, log func(string)) error {
	if log == nil {
		log = func(string) {}
	}
	cfg, variant, mirror, err := resolveConfig(opts)
	if err != nil {
		return err
	}
	if root == "" {
		root = workspaceRoot()
	}
	method := opts.Method
	if method == "" {
		method = cfg.Method
	}
	branch := opts.Branch
	if branch == "" {
		branch = cfg.DefaultBranch
	}

	targets := buildTargets(root, cfg, variant, opts)
	if len(targets) == 0 {
		return fmt.Errorf("没有可下载的模板，请检查镜像配置 %q", resolveMirrorName(opts.Mirror, cfg))
	}

	if method == "git" {
		if _, err := exec.LookPath("git"); err != nil {
			return fmt.Errorf("未找到 git：%w（请先安装 Git，或使用 --method=zip）", err)
		}
	} else {
		for _, target := range targets {
			if archiveURL(target.URL, branch, cfg) == "" {
				return fmt.Errorf("镜像未配置 %q 的 ZIP 归档地址", target.URL)
			}
		}
	}

	proxy := detectProxy()
	if mirror.NoProxy {
		proxy = noProxySentinel
	}
	log(fmt.Sprintf("Method: %s | Source: %s | Branch: %s | Templates: %d", strings.ToUpper(method), mirror.Label, branch, len(targets)))

	for _, target := range targets {
		log(fmt.Sprintf("Downloading %s -> %s", target.Name, target.Rel))
		if _, statErr := os.Stat(target.Dir); statErr == nil && !opts.Force {
			log(fmt.Sprintf("Skipped %s (already exists; use --force to update)", target.Rel))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target.Dir), 0o755); err != nil {
			return err
		}

		var downloadErr error
		if method == "git" {
			downloadErr = downloadGit(ctx, root, target, branch, proxy, opts.Repo != "", log)
		} else {
			downloadErr = downloadZip(ctx, target, branch, cfg, proxy, log)
		}
		if downloadErr != nil {
			return fmt.Errorf("%s: %w", target.Rel, downloadErr)
		}
		patchDownloadedTemplate(target.Dir, target.RepoKey)
		log("OK " + target.Rel)
	}
	return nil
}

// noProxySentinel marks mirrors that must bypass any configured proxy.
const noProxySentinel = "DIRECT"

func detectProxy() string {
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func gitArgs(proxy string) []string {
	if proxy == noProxySentinel {
		return []string{"-c", "http.proxy=", "-c", "https.proxy="}
	}
	if proxy != "" {
		return []string{"-c", "http.proxy=" + proxy, "-c", "https.proxy=" + proxy}
	}
	return nil
}

func runGit(ctx context.Context, dir string, proxy string, args ...string) (string, error) {
	cmdArgs := append(gitArgs(proxy), "-C", dir)
	cmdArgs = append(cmdArgs, args...)
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	raw, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(raw)), err
}

func usableGitRepo(ctx context.Context, dir, proxy string) bool {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return false
	}
	if out, err := runGit(ctx, dir, proxy, "rev-parse", "--is-inside-work-tree"); err != nil || out != "true" {
		return false
	}
	out, err := runGit(ctx, dir, proxy, "remote", "get-url", "origin")
	return err == nil && out != ""
}

func downloadGit(ctx context.Context, root string, target downloadTarget, branch, proxy string, overrideRepo bool, log func(string)) error {
	if !overrideRepo && usableGitRepo(ctx, target.Dir, proxy) {
		out, err := runGit(ctx, target.Dir, proxy, "pull", "origin", branch)
		if out != "" {
			log(out)
		}
		return err
	}

	tmpRoot := filepath.Join(root, ".template-tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return err
	}
	tmpDir := filepath.Join(tmpRoot, filepath.Base(target.Dir)+"_"+fmt.Sprint(time.Now().UnixNano()))
	cmdArgs := append(gitArgs(proxy), "clone", "-b", branch, target.URL, tmpDir)
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return fmt.Errorf("git clone 失败: %s: %w", strings.TrimSpace(string(out)), err)
	}
	if err := removeAllRetry(target.Dir); err != nil {
		_ = removeAllRetry(tmpDir)
		return err
	}
	if err := moveDir(tmpDir, target.Dir); err != nil {
		_ = removeAllRetry(tmpDir)
		return err
	}
	_ = removeAllRetry(tmpDir)
	_ = os.Remove(tmpRoot)
	return nil
}

// Windows can briefly hold handles on a just-deleted directory or its files,
// so retries keep temporary clones from being left behind.
func removeAllRetry(dir string) error {
	var err error
	for i := 0; i < 5; i++ {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

func moveDir(src, dst string) error {
	var renameErr error
	for i := 0; i < 4; i++ {
		if renameErr = os.Rename(src, dst); renameErr == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if copyErr := copyDir(src, dst); copyErr != nil {
		return fmt.Errorf("移动克隆目录失败: %w；回退复制失败: %v", renameErr, copyErr)
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

func archiveURL(repoURL, branch string, cfg downloadConfig) string {
	parsed, err := url.Parse(repoURL)
	if err != nil || parsed.Host == "" {
		return ""
	}
	tmpl, ok := cfg.ArchiveTemplates[parsed.Host]
	if !ok {
		return ""
	}
	repoPath := strings.TrimPrefix(strings.TrimPrefix(parsed.Path, "/"), "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	if repoPath == "" {
		return ""
	}
	return strings.NewReplacer("{path}", repoPath, "{branch}", branch).Replace(tmpl)
}

func downloadZip(ctx context.Context, target downloadTarget, branch string, cfg downloadConfig, proxy string, log func(string)) error {
	archive := archiveURL(target.URL, branch, cfg)
	if archive == "" {
		return fmt.Errorf("未配置该仓库的 ZIP 归档地址: %s", target.URL)
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	if proxy == noProxySentinel {
		// gitee/gitcode must bypass a stale system proxy for direct access.
		client.Transport = &http.Transport{Proxy: nil}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archive, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "madong-download")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载 ZIP 失败: HTTP %d (%s)", resp.StatusCode, archive)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return extractZip(raw, target.Dir)
}

// extractZip unpacks a GitHub/Gitee archive while stripping its single top-level
// directory and rejecting path traversal entries.
func extractZip(raw []byte, targetDir string) error {
	reader, err := zip.NewReader(strings.NewReader(string(raw)), int64(len(raw)))
	if err != nil {
		return fmt.Errorf("解析 ZIP 失败: %w", err)
	}
	prefix := ""
	for _, file := range reader.File {
		if slash := strings.IndexByte(file.Name, '/'); slash > 0 {
			prefix = file.Name[:slash+1]
			break
		}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	for _, file := range reader.File {
		name := file.Name
		if prefix != "" && strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" || strings.Contains(name, "..") || strings.HasPrefix(name, "/") || strings.Contains(name, `\`) {
			continue
		}
		dest := filepath.Join(targetDir, filepath.FromSlash(path.Clean(name)))
		if !strings.HasPrefix(filepath.Clean(dest), filepath.Clean(targetDir)+string(filepath.Separator)) && filepath.Clean(dest) != filepath.Clean(targetDir) {
			continue
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		opened, err := file.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(opened)
		_ = opened.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(dest, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// patchDownloadedTemplate fixes known upstream build issues in downloaded
// templates, mirroring PHP DownloadCommand::patchDownloadedTemplate.
func patchDownloadedTemplate(targetDir, repoKey string) {
	switch repoKey {
	case "single", "aura":
		replaceInFile(filepath.Join(targetDir, "tooling", "node-utils", "package.json"),
			"node ./scripts/build.mjs", "pnpm exec tsdown")
		replaceInFile(filepath.Join(targetDir, "internal", "node-utils", "package.json"),
			"node ./scripts/build.mjs", "pnpm exec tsdown")
		replaceInFile(filepath.Join(targetDir, "package.json"),
			"is-ci || pnpm exec lefthook install", "is-ci || pnpm exec lefthook install || exit 0")
	case "web":
		packageJSON := filepath.Join(targetDir, "package.json")
		// Upstream may already call ensure-index.mjs after materialize-output.mjs;
		// normalize both old and new build scripts without duplicating the call.
		replaceInFile(packageJSON,
			"nuxi build && node scripts/materialize-output.mjs && node scripts/ensure-index.mjs",
			"nuxi generate && node scripts/ensure-index.mjs")
		replaceInFile(packageJSON,
			"nuxi build && node scripts/materialize-output.mjs",
			"nuxi generate && node scripts/ensure-index.mjs")
		// Only supply ensure-index.mjs when upstream does not ship one; newer
		// upstream versions support both SSG and SSR fallback themselves.
		script := filepath.Join(targetDir, "scripts", "ensure-index.mjs")
		if _, err := os.Stat(script); err == nil || !os.IsNotExist(err) {
			return
		}
		ensureIndex := `import { access, copyFile } from 'node:fs/promises'
import { join } from 'node:path'

const publicDir = join(process.cwd(), '.output', 'public')
const indexFile = join(publicDir, 'index.html')
const fallbackFile = join(publicDir, '200.html')

try {
  await access(indexFile)
} catch {
  await copyFile(fallbackFile, indexFile)
  console.log('[ensure-index] created index.html from 200.html')
}
`
		if err := os.MkdirAll(filepath.Dir(script), 0o755); err == nil {
			_ = os.WriteFile(script, []byte(ensureIndex), 0o644)
		}
	}
}

func replaceInFile(file, oldText, newText string) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return
	}
	text := string(raw)
	if !strings.Contains(text, oldText) {
		return
	}
	_ = os.WriteFile(file, []byte(strings.ReplaceAll(text, oldText, newText)), 0o644)
}

var _ laravel.Command = (*TemplateDownloadCommand)(nil)

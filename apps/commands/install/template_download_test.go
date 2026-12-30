package install

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"madong/config"
)

func TestTemplateDownloadConfigAndTargets(t *testing.T) {
	cfg := config.Get().Install.Download
	if cfg.Mirrors["github"].Repositories["single"] != "https://github.com/madong-code/madong-single.git" {
		t.Fatalf("unexpected default single repo: %v", cfg.Mirrors["github"].Repositories["single"])
	}
	if got := archiveURL("https://github.com/madong-code/madong-single.git", "main", cfg); got != "https://github.com/madong-code/madong-single/archive/refs/heads/main.zip" {
		t.Fatalf("github archive URL = %q", got)
	}
	if got := archiveURL("https://gitee.com/motion-code/web-nuxt.git", "develop", cfg); got != "https://gitee.com/motion-code/web-nuxt/repository/archive/develop.zip" {
		t.Fatalf("gitee archive URL = %q", got)
	}
	if got := archiveURL("https://example.com/foo/bar.git", "main", cfg); got != "" {
		t.Fatalf("unknown host should return empty archive URL, got %q", got)
	}

	targets := buildTargets("/ws", cfg, "aura", downloadOptions{Mirror: "github", Skills: true})
	if len(targets) != 3 {
		t.Fatalf("expected 3 targets (admin, web, skills), got %d: %+v", len(targets), targets)
	}
	if targets[0].Rel != "template/admin" || targets[0].RepoKey != "aura" {
		t.Fatalf("admin aura target = %+v", targets[0])
	}
	if targets[1].Rel != "template/web" || targets[2].Rel != "skills" {
		t.Fatalf("web/skills targets = %+v %+v", targets[1], targets[2])
	}

	gitee := buildTargets("/ws", cfg, "single", downloadOptions{Admin: true, Mirror: "gitee", Repo: "file:///tmp/local.git"})
	if len(gitee) != 1 || gitee[0].URL != "file:///tmp/local.git" {
		t.Fatalf("repo override failed: %+v", gitee)
	}
}

func TestWorkspaceRootWithRenamedBackendDirectory(t *testing.T) {
	t.Setenv("MADONG_WORKSPACE_ROOT", "")
	t.Setenv("MADONG_PLUGIN_MODE", "auto")

	workspace := t.TempDir()
	backend := filepath.Join(workspace, "madong-server")
	subdir := filepath.Join(backend, "apps", "commands", "install")
	for _, dir := range []string{
		filepath.Join(backend, "config"),
		filepath.Join(workspace, "template", "admin"),
		subdir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	original := config.Get()
	t.Cleanup(func() { config.LoadFrom(original.BasePath) })

	config.LoadFrom(backend)
	t.Chdir(backend)
	if got := workspaceRoot(); got != filepath.Clean(workspace) {
		t.Fatalf("workspaceRoot from backend root = %q, want %q", got, workspace)
	}
	t.Chdir(subdir)
	if got := workspaceRoot(); got != filepath.Clean(workspace) {
		t.Fatalf("workspaceRoot from subdir = %q, want %q", got, workspace)
	}
	t.Setenv("MADONG_WORKSPACE_ROOT", filepath.Join(workspace, "custom"))
	if got := workspaceRoot(); got != filepath.Join(workspace, "custom") {
		t.Fatalf("workspaceRoot override = %q", got)
	}
}

func TestDownloadConfigLoadsFromRootConfig(t *testing.T) {
	base := t.TempDir()
	local := `{"install":{"download":{"mirror":"gitee","admin_variant":"aura","mirrors":{"gitee":{"repositories":{"aura":"https://example.com/custom.git"}}}}}}`
	if err := os.WriteFile(filepath.Join(base, "config.local.json"), []byte(local), 0o644); err != nil {
		t.Fatal(err)
	}
	original := config.Get()
	t.Cleanup(func() { config.LoadFrom(original.BasePath) })

	config.LoadFrom(base)
	cfg, variant, mirror, err := resolveConfig(downloadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mirror != "gitee" || variant != "aura" || !mirror.NoProxy {
		t.Fatalf("config.local.json override not applied: mirror=%q variant=%q noProxy=%v", cfg.Mirror, variant, mirror.NoProxy)
	}
	targets := buildTargets("/ws", cfg, variant, downloadOptions{Mirror: "gitee"})
	if len(targets) != 2 || targets[0].URL != "https://example.com/custom.git" {
		t.Fatalf("custom mirror repository not applied: %+v", targets)
	}

	t.Setenv("MADONG_INSTALL_DOWNLOAD_METHOD", "zip")
	config.LoadFrom(base)
	if got := config.Get().Install.Download.Method; got != "zip" {
		t.Fatalf("env override method = %q, want zip", got)
	}
}

func TestExtractZipAndPatchTemplate(t *testing.T) {
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	files := map[string]string{
		"madong-single-main/package.json":                     `{"scripts":{"prepare":"is-ci || pnpm exec lefthook install"}}`,
		"madong-single-main/tooling/node-utils/package.json":  `{"scripts":{"build":"node ./scripts/build.mjs"}}`,
		"madong-single-main/internal/node-utils/package.json": `{"scripts":{"build":"node ./scripts/build.mjs"}}`,
		"../evil.txt": "must not be extracted",
	}
	for name, content := range files {
		w, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "admin")
	if err := extractZip(buf.Bytes(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("zip traversal entry was extracted")
	}
	patchDownloadedTemplate(dir, "single")

	rootPkg, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil || !strings.Contains(string(rootPkg), "|| exit 0") {
		t.Fatalf("root package patch missing: %s %v", rootPkg, err)
	}
	for _, sub := range []string{"tooling/node-utils/package.json", "internal/node-utils/package.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(sub)))
		if err != nil || !strings.Contains(string(raw), "pnpm exec tsdown") {
			t.Fatalf("%s patch missing: %s %v", sub, raw, err)
		}
	}

	webDir := filepath.Join(t.TempDir(), "web")
	_ = os.MkdirAll(webDir, 0o755)
	_ = os.WriteFile(filepath.Join(webDir, "package.json"), []byte(`{"scripts":{"generate":"nuxi build && node scripts/materialize-output.mjs"}}`), 0o644)
	patchDownloadedTemplate(webDir, "web")
	webPkg, _ := os.ReadFile(filepath.Join(webDir, "package.json"))
	if !strings.Contains(string(webPkg), "nuxi generate && node scripts/ensure-index.mjs") {
		t.Fatalf("web package patch missing: %s", webPkg)
	}
	if _, err := os.Stat(filepath.Join(webDir, "scripts", "ensure-index.mjs")); err != nil {
		t.Fatalf("web ensure-index.mjs missing: %v", err)
	}

	// Newer upstream web templates already ship a richer ensure-index.mjs and
	// chain it after materialize-output.mjs; patch must not duplicate the call
	// or overwrite the shipped script.
	newWeb := filepath.Join(t.TempDir(), "web")
	_ = os.MkdirAll(filepath.Join(newWeb, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(newWeb, "package.json"), []byte(`{"scripts":{"build":"nuxi build && node scripts/materialize-output.mjs && node scripts/ensure-index.mjs"}}`), 0o644)
	upstreamScript := "// upstream SSG+SSR ensure-index\n"
	_ = os.WriteFile(filepath.Join(newWeb, "scripts", "ensure-index.mjs"), []byte(upstreamScript), 0o644)
	patchDownloadedTemplate(newWeb, "web")
	webPkg, _ = os.ReadFile(filepath.Join(newWeb, "package.json"))
	if strings.Contains(string(webPkg), "ensure-index.mjs && node scripts/ensure-index.mjs") || !strings.Contains(string(webPkg), "nuxi generate && node scripts/ensure-index.mjs") {
		t.Fatalf("web package patch not idempotent: %s", webPkg)
	}
	kept, _ := os.ReadFile(filepath.Join(newWeb, "scripts", "ensure-index.mjs"))
	if string(kept) != upstreamScript {
		t.Fatalf("upstream ensure-index.mjs was overwritten: %s", kept)
	}
}

func TestDownloadTemplatesFromLocalGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	bare := filepath.Join(root, "origin.git")
	seed := filepath.Join(root, "seed")
	for _, dir := range []string{bare, seed} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
	git(bare, "init", "--bare", "-b", "main")
	git(seed, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(seed, "package.json"), []byte(`{"name":"v1"}`), 0o644)
	git(seed, "add", ".")
	git(seed, "commit", "-m", "v1")
	git(seed, "remote", "add", "origin", bare)
	git(seed, "push", "origin", "main")

	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MADONG_WORKSPACE_ROOT", workspace)
	opts := downloadOptions{Admin: true, Force: true, Method: "git", Branch: "main", Repo: bare}
	if err := DownloadTemplates(context.Background(), workspace, opts, func(string) {}); err != nil {
		t.Fatalf("clone template: %v", err)
	}
	adminDir := filepath.Join(workspace, "template", "admin")
	raw, err := os.ReadFile(filepath.Join(adminDir, "package.json"))
	if err != nil || string(raw) != `{"name":"v1"}` {
		t.Fatalf("cloned package.json = %q, %v", raw, err)
	}

	// Update remote and exercise the git pull path on an existing usable repo.
	_ = os.WriteFile(filepath.Join(seed, "package.json"), []byte(`{"name":"v2"}`), 0o644)
	git(seed, "add", ".")
	git(seed, "commit", "-m", "v2")
	git(seed, "push", "origin", "main")
	if err := DownloadTemplates(context.Background(), workspace, opts, func(string) {}); err != nil {
		t.Fatalf("pull template: %v", err)
	}
	raw, err = os.ReadFile(filepath.Join(adminDir, "package.json"))
	if err != nil || string(raw) != `{"name":"v2"}` {
		t.Fatalf("pulled package.json = %q, %v", raw, err)
	}

	// --repo overrides an existing repo instead of pulling its origin.
	altBare := filepath.Join(root, "alt.git")
	altSeed := filepath.Join(root, "alt-seed")
	for _, dir := range []string{altBare, altSeed} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git(altBare, "init", "--bare", "-b", "main")
	git(altSeed, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(altSeed, "package.json"), []byte(`{"name":"v3"}`), 0o644)
	git(altSeed, "add", ".")
	git(altSeed, "commit", "-m", "v3")
	git(altSeed, "remote", "add", "origin", altBare)
	git(altSeed, "push", "origin", "main")
	opts.Repo = altBare
	if err := DownloadTemplates(context.Background(), workspace, opts, func(string) {}); err != nil {
		t.Fatalf("repo override: %v", err)
	}
	raw, err = os.ReadFile(filepath.Join(adminDir, "package.json"))
	if err != nil || string(raw) != `{"name":"v3"}` {
		t.Fatalf("repo override package.json = %q, %v", raw, err)
	}
}

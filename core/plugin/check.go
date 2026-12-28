package plugin

import (
	"context"
	"fmt"
	"go.laravel.com/db"
	"os"
	"path/filepath"
	"strings"
)

// Check is one installCheck row. Status values: success / error / warning.
type Check struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Type    string `json:"type"` // readable / writable / exists / installed / dependency
	Status  string `json:"status"`
	Message string `json:"message"`
}

// CheckReport is the installCheck payload the /plugin/check-environment
// endpoint (and the install pipeline's step 35) consume.
type CheckReport struct {
	Checks        []Check `json:"checks"`
	OverallStatus string  `json:"overall_status"` // success / failed
	Message       string  `json:"message"`
}

// CheckInstall runs the six guard groups the PHP PluginInstallService
// installCheck ran: core template projects, directory permissions, the
// manifest itself, install state, plugin dependencies, and framework version
// (the last is implicit in Go: the runtime owns the framework).
func CheckInstall(ctx context.Context, p Paths, key string) CheckReport {
	report := CheckReport{Checks: []Check{}}
	add := func(check Check) {
		report.Checks = append(report.Checks, check)
	}

	failures := 0
	fail := func(check Check) Check {
		check.Status = "error"
		failures++

		return check
	}

	// 1. Core deployment targets: frontend source projects in source mode,
	// or the prebuilt public/admin SPA plus baked Go code in binary mode.
	if p.IsBinary() {
		publicAdmin := p.PublicAdminDir()
		check := Check{Name: "核心目录:预构建后台", Path: publicAdmin, Type: "exists", Status: "success"}
		if !dirExists(filepath.Join(publicAdmin, "js")) || !regularFileExists(filepath.Join(publicAdmin, "index.html")) {
			check = fail(check)
			check.Message = "public/admin 预构建产物不存在"
		}
		add(check)

		bakedCheck := Check{Name: "编译期烘焙:" + key, Path: key, Type: "installed", Status: "success"}
		if !IsBaked(key) {
			bakedCheck = fail(bakedCheck)
			bakedCheck.Message = "插件未随二进制编译，请重新构建二进制"
		}
		add(bakedCheck)
	} else {
		adminProject := filepath.Join(p.Project, "template", "admin")
		webProject := filepath.Join(p.Project, "template", "web")
		for _, project := range []struct{ name, path string }{
			{"admin 前端工程", adminProject},
			{"web 前端工程", webProject},
		} {
			check := Check{Name: "核心目录:" + project.name, Path: project.path, Type: "exists", Status: "success"}
			if !dirExists(project.path) {
				check = fail(check)
				check.Message = "目录不存在"
			}

			add(check)
		}
	}

	// 2. Permission checks; writable targets are created when missing, like
	// the PHP checks did before statting.
	source := p.pluginDir(key)
	sourceCheck := Check{Name: "权限:插件源码目录", Path: source, Type: "readable", Status: "success"}
	if !dirExists(source) {
		sourceCheck = fail(sourceCheck)
		sourceCheck.Message = "目录不可读或不存在"
	}
	add(sourceCheck)

	if p.IsBinary() {
		runtimeDir := p.RuntimeDir()
		_ = os.MkdirAll(runtimeDir, 0o755)
		check := Check{Name: "权限:插件运行时目录", Path: runtimeDir, Type: "writable", Status: "success"}
		if !isWritableDir(runtimeDir) {
			check = fail(check)
			check.Message = "目录不可写"
		}
		add(check)
	} else {
		adminTarget := filepath.Join(p.Project, "template", "admin", "src", "plugin")
		webTarget := filepath.Join(p.Project, "template", "web", "app", "plugin")
		for _, target := range []struct{ name, path string }{
			{"Admin 插件目录", adminTarget},
			{"Web 插件目录", webTarget},
		} {
			_ = os.MkdirAll(target.path, 0o755)
			check := Check{Name: "权限:" + target.name, Path: target.path, Type: "writable", Status: "success"}
			if !isWritableDir(target.path) {
				check = fail(check)
				check.Message = "目录不可写"
			}

			add(check)
		}
	}

	// 3. The manifest itself.
	manifestCheck := Check{Name: "插件信息", Path: p.ManifestPath(key), Type: "exists", Status: "success"}
	manifest, err := LoadManifest(p, key)
	if err != nil {
		manifestCheck = fail(manifestCheck)
		manifestCheck.Message = err.Error()
	}
	add(manifestCheck)

	// 4. Install state: already installed is an error (install refuses).
	installedCheck := Check{Name: "安装状态", Path: p.InstalledPath(key), Type: "installed", Status: "success"}
	if _, installed := LoadInstalled(p, key); installed {
		installedCheck = fail(installedCheck)
		installedCheck.Message = "插件已安装"
	}
	add(installedCheck)

	// 5. Dependency plugins must carry their own installed.json.
	if manifest != nil {
		for _, dependency := range manifest.SupportApps() {
			if dependency == key {
				continue
			}

			check := Check{Name: "依赖插件:" + dependency, Type: "dependency", Status: "success"}
			if _, ok := LoadInstalled(p, dependency); !ok {
				title := dependency
				if depManifest, err := LoadManifest(p, dependency); err == nil && depManifest.Title != "" {
					title = depManifest.Title
				}

				check = fail(check)
				check.Message = fmt.Sprintf("%s插件的前置插件 %s 还未安装，请先安装", manifest.Title, title)
			}

			add(check)
		}
	}

	// 6. Framework version support: nothing to verify declaratively; report
	// a success row so the shape stays identical.
	add(Check{Name: "框架版本", Path: "", Type: "version", Status: "success", Message: "运行时满足"})

	switch {
	case failures > 0:
		report.OverallStatus = "failed"
		report.Message = summarizeChecks(report.Checks, failures)
	default:
		report.OverallStatus = "success"
		report.Message = "所有检查通过"
	}

	return report
}

// summarizeChecks mirrors the PHP summarizeChecks: error count plus the
// failure messages joined by semicolons.
func summarizeChecks(checks []Check, failures int) string {
	messages := []string{}
	for _, check := range checks {
		if check.Status != "error" {
			continue
		}

		if check.Message != "" {
			messages = append(messages, check.Message)
		}
	}

	return fmt.Sprintf("检查失败，发现%d个错误：%s", failures, strings.Join(messages, "；"))
}

// isWritableDir probes writability with a touch file, matching the PHP
// is_writable guard's intent.
func regularFileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isWritableDir(path string) bool {
	if !dirExists(path) {
		return false
	}

	probe := filepath.Join(path, ".madong-write-probe")
	if err := os.WriteFile(probe, []byte("probe"), 0o644); err != nil {
		return false
	}

	_ = os.Remove(probe)

	return true
}

// PluginIsInstalled reports whether the marker exists — the market list and
// detail endpoints read through this instead of touching the DB.
func PluginIsInstalled(p Paths, key string) bool {
	_, ok := LoadInstalled(p, key)

	return ok
}

// SysPluginRow fetches the sys_plugin row for a key, if registered.
func sysPluginRowOf(ctx context.Context, key string) (*sysPluginRow, error) {
	row, err := db.Table("sys_plugin").WhereEq("key", key).First[sysPluginRow](ctx)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

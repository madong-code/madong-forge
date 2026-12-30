package install

import (
	"madong/config"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// licenseAgreement is the content of PHP resource/license.html.
const licenseAgreement = `<h4>MDAdmin 开源软件许可协议</h4>
<p>
  感谢您选择 MDAdmin（以下简称“本系统”）。在安装和使用前，请仔细阅读以下条款。
  安装或使用本系统即表示您同意接受本协议约束。
</p>
<h5>一、许可授权</h5>
<p>
  本系统基于 Apache License 2.0 协议开源发布。您可以使用、复制、修改、合并、
  发布、分发、再许可或销售本系统的副本，但必须保留原始版权声明和许可声明。
</p>
<h5>二、使用范围</h5>
<p>
  本系统可用于个人学习、商业项目及企业生产环境。对本系统进行二次开发或集成时，
  应继续遵守 Apache License 2.0 协议。
</p>
<h5>三、免责声明</h5>
<p>
  本系统按“现状”提供，不附带任何明示或暗示的担保。使用本系统产生的风险由使用者自行承担。
</p>`

// Agreement answers GET /install/agreement.
func Agreement() map[string]any {
	return map[string]any{
		"title":       "MDAdmin 软件许可协议",
		"content":     licenseAgreement,
		"version":     "1.0.0",
		"update_time": time.Now().Format("2006-01-02 15:04:05"),
	}
}

// Check mirrors Json::fail('系统已安装', {installed:true, install_time:...})
// when the system is installed, otherwise the uninstalled state. The first
// return value reports whether the installer is locked.
func Check() (bool, map[string]any) {
	if IsInstalled() {
		data := map[string]any{"installed": true}
		if installTime := ReadLockTime(); installTime != "" {
			data["install_time"] = installTime
		}
		return true, data
	}

	return false, map[string]any{"installed": false}
}

// Environment answers GET /install/environment with the PHP check item shape
// adapted to the Go runtime.
func Environment() (map[string]any, error) {
	env, err := checkEnvironment()
	if err != nil {
		return nil, err
	}

	return env, nil
}

// checkEnvironment mirrors InstallService::checkEnvironment + its requirement
// helpers. It is read-only by default so probing the wizard never creates
// .env or directories in the current working directory.
func checkEnvironment() (map[string]any, error) {
	return checkEnvironmentWith(false)
}

// checkEnvironmentWith runs the environment check, optionally ensuring the
// writable directories exist. Only the real install flow passes ensure=true;
// GET /install/environment stays read-only unless install.env.auto_create_dirs
// is explicitly enabled.
func checkEnvironmentWith(ensure bool) (map[string]any, error) {
	systemItems := checkSystemRequirements()
	dirItems, err := checkDirectoryPermissions(ensure)
	if err != nil {
		return nil, err
	}

	allOK := true
	for _, item := range systemItems {
		if item["is_required"] == true && item["status"] != true {
			allOK = false
		}
	}
	for _, item := range dirItems {
		if item["required"] == true && item["status"] != true {
			allOK = false
		}
	}

	return map[string]any{
		"check_items":           systemItems,
		"directory_check_items": dirItems,
		"all_requirements_met":  allOK,
		"php_version":           runtime.Version(),
		"go_version":            runtime.Version(),
		"server_software":       "go.laravel.com",
		"operating_system":      runtime.GOOS,
		"memory_limit":          "unlimited",
		"max_execution_time":    "0",
	}, nil
}

func checkSystemRequirements() []map[string]any {
	version := runtime.Version()
	items := []map[string]any{{
		"name":        "Go版本",
		"current":     version,
		"need":        ">= go1.24",
		"status":      true,
		"status_text": "符合",
		"message":     "Go版本符合要求 (" + version + ")",
		"is_required": true,
	}}

	return items
}

// checkDirectoryPermissions reports the status of writable directories.
// Creation is opt-in via ensure (real install flow) or config
// install.env.auto_create_dirs; otherwise the check never writes to disk.
func checkDirectoryPermissions(ensure bool) ([]map[string]any, error) {
	root := basePath()
	cfg := config.Get()
	autoCreate := ensure || (cfg != nil && cfg.Install.Env.AutoCreateEnabled())
	dirs := []map[string]any{
		{"path": root, "path_name": "网站根目录", "name": "root_dir", "required": true, "permission_type": "read_write", "description": "系统根目录，需要读写权限"},
		{"path": envFilePath(), "path_name": ".env文件", "name": "env_file", "required": true, "permission_type": "write_only", "description": "环境配置文件，需要写入权限"},
		{"path": root + "/storage/plugin", "path_name": "插件运行时目录", "name": "runtime_dir", "required": true, "permission_type": "read_write", "description": "插件运行时目录，需要读写权限"},
		{"path": root + "/storage/app/public", "path_name": "upload目录", "name": "upload_dir", "required": true, "permission_type": "read_write", "description": "文件上传目录，需要读写权限"},
		{"path": root + "/storage", "path_name": "storage目录", "name": "storage_dir", "required": true, "permission_type": "read_write", "description": "存储目录，需要读写权限"},
		{"path": root + "/public/install", "path_name": "install前端目录", "name": "install_dir", "required": false, "permission_type": "read_write", "description": "安装前端目录，需要读写权限"},
	}

	for _, dir := range dirs {
		path := dir["path"].(string)
		permType := dir["permission_type"].(string)
		name := dir["name"].(string)

		if _, err := os.Stat(path); os.IsNotExist(err) && autoCreate {
			if name == "env_file" {
				if err := writeEnvFile(defaultEnvContent); err != nil {
					return nil, err
				}
			} else if err := os.MkdirAll(path, 0o755); err != nil {
				return nil, err
			}
		}

		info, err := os.Stat(path)
		exists := err == nil
		readable := exists && (info.Mode().Perm()&0o444 != 0 || os.Geteuid() == 0)
		writable := exists && (info.Mode().Perm()&0o222 != 0 || os.Geteuid() == 0)
		if name == "env_file" && exists {
			// An existing .env is writable when its parent directory is.
			parent, err := os.Stat(filepath.Dir(path))
			writable = err == nil && (parent.Mode().Perm()&0o222 != 0 || os.Geteuid() == 0)
		}

		status := false
		statusText, message := "异常", ""
		switch permType {
		case "read_write":
			status = exists && readable && writable
			statusText = "正常"
			if !status {
				switch {
				case !exists:
					message = dir["path_name"].(string) + "不存在"
				case !readable:
					message = dir["path_name"].(string) + "不可读"
				default:
					message = dir["path_name"].(string) + "不可写"
				}
			} else {
				message = dir["path_name"].(string) + "权限正常"
			}
		case "write_only":
			status = exists && writable
			statusText = "正常"
			if !status {
				if !exists {
					message = dir["path_name"].(string) + "不存在"
				} else {
					message = dir["path_name"].(string) + "不可写"
				}
			} else {
				message = dir["path_name"].(string) + "权限正常"
			}
		case "read_only":
			status = exists && readable
			statusText = "警告"
			if !status {
				message = dir["path_name"].(string) + "不可读"
			} else {
				message = dir["path_name"].(string) + "权限正常"
			}
		}

		dir["exists"] = exists
		dir["is_readable"] = readable
		dir["is_writable"] = writable
		dir["status"] = status
		dir["status_text"] = statusText
		dir["message"] = message
	}

	return dirs, nil
}

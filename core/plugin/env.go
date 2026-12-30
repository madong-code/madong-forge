package plugin

import (
	"fmt"
	"madong/config"
)

// ensureOperationAllowed guards plugin install/uninstall/update operations.
// Deployed environments remain fully capable by default; an operator may
// explicitly disable production operations via install.env.allow_in_production.
func ensureOperationAllowed(action string) error {
	cfg := config.Get()
	if cfg != nil && !cfg.Install.Env.AllowsOperation() {
		return fmt.Errorf("%s已被配置禁用：install.env.allow_in_production=false（当前为生产环境）", action)
	}
	return nil
}

package install

import (
	"go.laravel.com/web"
	svcinstall "madong/apps/install/services/install"
	"madong/core/foundation/envelope"
	"strings"
)

// TestDatabase answers POST /install/test-database: validate, ping MySQL
// (and optional Redis), then save database parameters into .env.
func TestDatabase(r *web.Request) *web.Response {
	raw := readBody(r)
	cfg := svcinstall.DatabaseParams(raw)

	result, errs, err := svcinstall.TestDatabase(r.Context(), cfg, raw)
	if len(errs) > 0 {
		return envelope.FailMsg(strings.Join(errs, "; "))
	}
	if err != nil {
		return envelope.FailMsg(err.Error())
	}

	return envelope.SuccessMsg("数据库连接测试成功", result)
}

// ValidateConfig answers POST /install/validate-config.
func ValidateConfig(r *web.Request) *web.Response {
	_, errs := svcinstall.ValidateConfig(readBody(r))
	if errs != nil {
		if databaseErrs, ok := errs["database"]; ok {
			return failWithData("数据库配置验证失败", map[string]any{"database": databaseErrs})
		}
		return failWithData("管理员配置验证失败", map[string]any{"admin": errs["admin"]})
	}

	return envelope.SuccessMsg("配置验证通过", nil)
}

package install

import (
	"go.laravel.com/web"
	svcinstall "madong/apps/install/services/install"
	"madong/core/foundation/envelope"
)

// Agreement answers GET /install/agreement.
func Agreement(*web.Request) *web.Response {
	return envelope.SuccessMsg("许可协议获取成功", svcinstall.Agreement())
}

// Check answers GET /install/check: Json::fail('系统已安装', {installed:true,
// install_time:...}) when the system is installed, otherwise success.
func Check(*web.Request) *web.Response {
	if locked, data := svcinstall.Check(); locked {
		return failWithData("系统已安装", data)
	}

	return envelope.SuccessMsg("系统未安装", map[string]any{"installed": false})
}

// Environment answers GET /install/environment with the PHP check item shape
// adapted to the Go runtime.
func Environment(*web.Request) *web.Response {
	env, err := svcinstall.Environment()
	if err != nil {
		return envelope.FailMsg("环境检查失败: " + err.Error())
	}

	return envelope.SuccessMsg("环境检查完成", env)
}

package install

import (
	"go.laravel.com/web"
	svcinstall "madong/apps/install/services/install"
	"madong/core/foundation/envelope"
)

// Mode answers GET /install/mode for the shared install frontend.
func Mode(*web.Request) *web.Response {
	return envelope.SuccessMsg("安装模式获取成功", svcinstall.ModeOptions())
}

// Edition answers GET /install/edition.
func Edition(*web.Request) *web.Response {
	return envelope.SuccessMsg("版本信息获取成功", svcinstall.EditionInfo())
}

// Framework answers GET /install/framework.
func Framework(*web.Request) *web.Response {
	return envelope.SuccessMsg("框架信息获取成功", svcinstall.FrameworkInfo())
}

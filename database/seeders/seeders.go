package seeders

import laravel "go.laravel.com"

// All 与原版 resource/database/seeds 一一对应:管理员、配置、字典、
// 后台菜单、前台菜单、会员等级、消息分类/定义/模板。顺序即 db:seed 执行顺序。
var All = []laravel.Seeder{
	{Name: "admin", Run: seedAdmin},
	{Name: "configs", Run: seedConfigs},
	{Name: "dicts", Run: seedDicts},
	{Name: "admin_menus", Run: seedAdminMenus},
	{Name: "web_menus", Run: seedWebMenus},
	{Name: "member_levels", Run: seedMemberLevels},
	{Name: "messages", Run: seedMessages},
}

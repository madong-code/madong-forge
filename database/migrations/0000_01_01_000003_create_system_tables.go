package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// createSystemTables rebuilds the PHP create_system_tables migration 1:1,
// folding the later add_is_tab / add_source / add_upgrade_columns /
// alter_support_app / message_template_source_unique migrations into the
// final column set. Every table is utf8mb4, times are bigint seconds, and
// ids are snowflake bigints.
func createSystemTables(ctx context.Context) error {
	if err := systemCoreTables(ctx); err != nil {
		return err
	}

	if err := systemNotepadTables(ctx); err != nil {
		return err
	}

	if err := systemPluginTables(ctx); err != nil {
		return err
	}

	return systemMessageTables(ctx)
}

func systemCoreTables(ctx context.Context) error {
	if err := schema.Create(ctx, "sys_admin", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("用户ID")
		table.String("user_name").Length(20).Comment("账号")
		table.Unique("user_name").Name("sys_admin_user_name_unique")
		table.String("real_name").Length(30).Nullable().Comment("用户")
		table.String("nick_name").Length(100).Nullable().Comment("昵称")
		table.String("password").Length(100).Comment("密码")
		table.TinyInteger("is_super").Default(0).Comment("用户类型:1系统用户 0普通用户")
		table.String("mobile_phone").Length(11).Nullable().Comment("手机")
		table.String("email").Length(50).Nullable().Comment("用户邮箱")
		table.String("avatar").Length(255).Nullable().Comment("用户头像")
		table.String("signed").Length(255).Nullable().Comment("个人签名")
		table.String("dashboard").Length(100).Nullable().Comment("后台首页类型")
		table.BigInteger("dept_id").Nullable().Comment("部门ID")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.String("login_ip").Length(45).Nullable().Comment("最后登陆IP")
		table.Integer("login_time").Nullable().Comment("最后登陆时间")
		table.Text("backend_setting").Nullable().Comment("后台设置数据")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Integer("deleted_at").Unsigned().Nullable().Comment("删除时间")
		table.TinyInteger("sex").Default(0).Comment("0=未知 1=男 2=女")
		table.LongText("remark").Nullable().Comment("备注")
		table.String("birthday").Length(50).Nullable().Comment("生日")
		table.String("tel").Length(255).Nullable().Comment("座机")
		table.SmallInteger("is_locked").Default(0).Comment("是否锁定: 1是 0否")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_type", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigIncrements("id").Comment("主键ID")
		table.String("code").Length(30).Unique().Comment("类型编码: platform-平台管理员")
		table.String("name").Length(100).Comment("类型名称")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_type_rel", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("admin_id").Unsigned().Comment("管理员ID(关联sys_admin)")
		table.BigInteger("type_id").Unsigned().Comment("类型ID(关联sys_admin_type)")
		table.Primary("admin_id", "type_id")
		table.Index("admin_id").Name("idx_admin_type_rel_admin_id")
		table.Index("type_id").Name("idx_type_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_main", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("admin_id").Comment("用户ID(外键)")
		table.BigInteger("main_dept_id").Nullable().Comment("主部门ID")
		table.BigInteger("main_post_id").Nullable().Comment("主职位ID")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Index("admin_id").Name("idx_admin_main_admin_id")
		table.Index("main_dept_id").Name("idx_main_dept_id")
		table.Index("main_post_id").Name("idx_main_post_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_dept", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("admin_id").Comment("用户主键")
		table.BigInteger("dept_id").Comment("角色主键")
		table.Primary("admin_id", "dept_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_post", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("admin_id").Comment("管理员主键")
		table.BigInteger("post_id").Comment("岗位主键")
		table.Primary("admin_id", "post_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_admin_role", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("admin_id").Comment("管理员主键")
		table.BigInteger("role_id").Comment("角色主键")
		table.Primary("admin_id", "role_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_config", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("配置ID")
		table.String("source").Length(32).Default("template").Comment("配置来源: template-模板同步 manual-手动添加")
		table.String("group_code").Length(64).Nullable().Comment("分组编码")
		table.String("code").Length(64).Comment("唯一编码")
		table.String("name").Length(64).Comment("配置名称")
		table.LongText("content").Nullable().Comment("配置内容")
		table.TinyInteger("is_sys").Default(0).Comment("是否系统")
		table.TinyInteger("enabled").Default(1).Comment("是否启用")
		table.Integer("sort").Default(0).Comment("排序")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("created_by").Nullable().Comment("创建用户")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.BigInteger("updated_by").Nullable().Comment("更新用户")
		table.BigInteger("deleted_at").Nullable().Comment("是否删除")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("code")
		table.Index("group_code")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_crontab", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("source").Length(32).Default("custom").Comment("任务来源: system-系统内置 / plugin:{插件名} 插件任务 / custom-自定义")
		table.String("biz_id").Length(36).Nullable().Comment("业务id")
		table.String("title").Length(191).Comment("任务标题")
		table.TinyInteger("type").Default(1).Comment("任务类型: 1 url, 2 eval, 3 shell")
		table.TinyInteger("task_cycle").Default(1).Comment("任务周期")
		table.JSON("cycle_rule").Nullable().Comment("任务周期规则")
		table.LongText("rule").Nullable().Comment("任务表达式")
		table.LongText("target").Nullable().Comment("调用任务字符串")
		table.JSON("parameter").Nullable().Comment("任务运行参数(key-value)")
		table.Integer("running_times").Default(0).Comment("已运行次数")
		table.Integer("last_running_time").Default(0).Comment("上次运行时间")
		table.TinyInteger("first_started").Default(0).Comment("是否已首次启动: 0未启动, 1已启动")
		table.TinyInteger("enabled").Default(0).Comment("任务状态: 0禁用, 1启用")
		table.Integer("created_at").Default(0).Comment("创建时间")
		table.BigInteger("created_by").Nullable().Comment("创建人")
		table.BigInteger("deleted_at").Default(0).Comment("软删除时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.BigInteger("updated_by").Nullable().Comment("更新人")
		table.TinyInteger("singleton").Default(1).Comment("是否循环执行")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("title").Name("sys_crontab_title_index")
		table.Index("enabled")
		table.Index("first_started")
		table.Index("enabled", "source").Name("idx_enabled_source")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_crontab_log", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("source").Length(32).Nullable().Comment("任务来源(冗余): system / plugin:{插件名} / custom")
		table.BigInteger("crontab_id").Comment("任务id")
		table.String("target").Length(255).Nullable().Comment("任务调用目标字符串")
		table.LongText("log").Nullable().Comment("任务执行日志")
		table.TinyInteger("return_code").Default(1).Comment("执行返回状态: 1成功, 0失败")
		table.String("running_time").Length(10).Comment("执行所用时间")
		table.BigInteger("created_at").Default(0).Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.Index("created_at")
		table.Index("crontab_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_dept", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("pid").Nullable().Comment("父ID")
		table.String("level").Length(500).Nullable().Comment("组级集合")
		table.String("code").Length(50).Nullable().Comment("部门唯一编码")
		table.String("name").Length(30).Nullable().Comment("部门名称")
		table.String("main_leader_id").Length(20).Nullable().Comment("负责人")
		table.String("phone").Length(11).Nullable().Comment("联系电话")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("pid")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_dept_leader", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("dept_id").Comment("部门主键")
		table.BigInteger("admin_id").Comment("管理员主键")
		table.Primary("dept_id", "admin_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_dict", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("group_code").Length(50).Nullable().Comment("字典类型")
		table.String("name").Length(50).Nullable().Comment("字典名称")
		table.String("code").Length(100).Nullable().Comment("字典标示")
		table.BigInteger("sort").Default(0).Comment("排序")
		table.SmallInteger("data_type").Default(1).Comment("数据类型")
		table.LongText("description").Nullable().Comment("描述")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_dict_item", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("dict_id").Nullable().Comment("字典类型ID")
		table.String("label").Length(50).Nullable().Comment("字典标签")
		table.String("value").Length(100).Nullable().Comment("字典值")
		table.String("code").Length(100).Nullable().Comment("字典标示")
		table.String("color").Length(50).Nullable().Comment("tag颜色")
		table.String("other_class").Length(50).Nullable()
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("dict_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_login_log", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("user_id").Nullable().Comment("关联Admin ID")
		table.String("app").Length(32).Nullable().Comment("应用编码")
		table.String("ip").Length(45).Nullable().Comment("登录IP地址")
		table.String("ip_location").Length(255).Nullable().Comment("IP所属地")
		table.String("os").Length(50).Nullable().Comment("操作系统")
		table.String("browser").Length(50).Nullable().Comment("浏览器")
		table.SmallInteger("status").Default(1).Comment("登录状态: 1成功 2失败")
		table.LongText("message").Nullable().Comment("提示消息")
		table.BigInteger("login_time").Nullable().Comment("登录时间")
		table.LongText("key").Nullable().Comment("key")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("expires_at").Nullable().Comment("过期时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.String("remark").Length(255).Nullable().Comment("备注")
		table.Index("user_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_menu", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("菜单ID")
		table.BigInteger("pid").Default(0).Comment("父ID")
		table.String("app").Length(32).Default("admin").Comment("应用编码")
		table.String("source").Length(50).Default("system").Comment("菜单来源")
		table.String("title").Length(64).Comment("菜单名称")
		table.String("code").Length(64).Nullable().Comment("唯一编码")
		table.String("level").Length(255).Nullable().Comment("父ID集合")
		table.Integer("type").Nullable().Comment("菜单类型: 1目录 2菜单 3按钮 4接口 5内链 6外链")
		table.BigInteger("sort").Default(999).Comment("排序")
		table.String("path").Length(100).Nullable().Comment("路由地址")
		table.String("component").Length(100).Nullable().Comment("组件地址")
		table.String("redirect").Length(255).Nullable().Comment("重定向")
		table.String("icon").Length(64).Nullable().Comment("菜单图标")
		table.TinyInteger("is_show").Default(1).Comment("是否显示: 0否 1是")
		table.TinyInteger("is_tab").Default(1).Comment("是否显示在tags标签: 0否 1是")
		table.TinyInteger("is_link").Default(0).Comment("是否外链: 0否 1是")
		table.LongText("link_url").Nullable().Comment("外部链接地址")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.Integer("open_type").Default(0).Comment("是否外链: 1是 0否")
		table.TinyInteger("is_cache").Default(0).Comment("是否缓存: 1是 0否")
		table.TinyInteger("is_sync").Default(1).Comment("是否同步")
		table.TinyInteger("is_affix").Default(0).Comment("是否固定tags无法关闭")
		table.TinyInteger("is_global").Default(0).Comment("是否全局公共菜单")
		table.String("variable").Length(500).Nullable().Comment("额外参数JSON")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("created_by").Nullable().Comment("创建用户")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.BigInteger("updated_by").Nullable().Comment("更新用户")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.String("methods").Length(10).Default("get").Comment("请求方法")
		table.TinyInteger("is_frame").Nullable().Comment("是否外链")
		table.Index("code")
		table.Index("app")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_notice", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("公告ID")
		table.Enum("type", "announcement", "notice").Default("announcement").Comment("公告类型")
		table.String("title").Length(50).Comment("公告标题")
		table.LongText("content").Nullable().Comment("公告内容")
		table.Integer("sort").Default(10).Comment("排序")
		table.TinyInteger("enabled").Default(0).Comment("公告状态: 0正常 1关闭")
		table.String("uuid").Length(50).Nullable().Comment("uuid")
		table.BigInteger("created_dept").Nullable().Comment("创建部门")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.String("remark").Length(255).Nullable().Comment("备注")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_operate_log", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("name").Length(50).Nullable().Comment("内容")
		table.String("app").Length(50).Nullable().Comment("应用名称")
		table.String("ip").Length(255).Nullable().Comment("请求ip")
		table.String("ip_location").Length(255).Nullable().Comment("请求ip归属地")
		table.String("browser").Length(255).Nullable().Comment("浏览器")
		table.String("os").Length(255).Nullable().Comment("操作系统")
		table.String("url").Length(500).Nullable().Comment("请求地址")
		table.String("class_name").Length(500).Nullable().Comment("类名称")
		table.String("action").Length(500).Nullable().Comment("方法名称")
		table.String("method").Length(255).Nullable().Comment("请求方式")
		table.LongText("param").Nullable().Comment("请求参数")
		table.LongText("result").Nullable().Comment("返回结果")
		table.BigInteger("created_at").Nullable().Comment("操作时间")
		table.BigInteger("updated_at").Nullable()
		table.String("user_name").Length(50).Nullable().Comment("操作账号")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_post", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("dept_id").Nullable().Comment("部门id")
		table.String("code").Length(100).Comment("岗位代码")
		table.String("name").Length(50).Comment("岗位名称")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.String("remark").Length(255).Nullable().Comment("备注")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_rate_limiter", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("name").Length(64).Comment("规则名称")
		table.TinyInteger("enabled").Default(1).Comment("状态")
		table.Integer("priority").Default(100).Comment("优先级")
		table.Enum("match_type", "exact", "wildcard", "regex").Default("exact").Comment("匹配类型")
		table.String("ip").Length(50).Nullable().Comment("ip地址")
		table.String("methods").Length(50).Default("GET").Comment("请求方法")
		table.String("path").Length(200).Default("/").Comment("请求路径")
		table.String("limit_type").Length(50).Default("ip").Comment("限制类型")
		table.Integer("limit_value").Default(0).Comment("限制值")
		table.Integer("period").Default(60).Comment("统计周期(秒)")
		table.Integer("ttl").Nullable().Comment("缓存时间(秒)")
		table.LongText("message").Nullable().Comment("提示信息")
		table.BigInteger("created_by").Nullable().Comment("创建人")
		table.BigInteger("updated_by").Nullable().Comment("修改人")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Index("enabled", "priority")
		table.Index("methods", "path")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_rate_restrictions", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("ip").Length(45).Nullable().Comment("IP地址")
		table.String("name").Length(64).Comment("名称")
		table.TinyInteger("enabled").Default(1).Comment("规则状态: 0禁用 1启用")
		table.Integer("priority").Default(100).Comment("规则优先级")
		table.String("methods").Length(50).Default("GET").Comment("请求方法")
		table.String("path").Length(155).Default("/").Comment("路径")
		table.String("message").Length(255).Nullable().Comment("提示信息")
		table.BigInteger("start_time").Nullable().Comment("开始时间")
		table.BigInteger("end_time").Nullable().Comment("结束时间")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("created_by").Nullable().Comment("创建人")
		table.BigInteger("updated_by").Nullable().Comment("修改人")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("enabled", "priority")
		table.Index("ip", "methods", "path")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_recycle_bin", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("ID")
		table.BigInteger("original_id").Nullable().Comment("原始数据ID")
		table.JSON("data").Nullable().Comment("回收的数据")
		table.JSON("relation_data").Nullable().Comment("关联表回收的数据")
		table.String("table_name").Length(100).Default("").Comment("数据表")
		table.String("table_prefix").Length(50).Nullable().Comment("表前缀")
		table.TinyInteger("enabled").Default(0).Comment("是否已还原")
		table.String("ip").Length(50).Default("").Comment("操作者IP")
		table.BigInteger("operate_by").Default(0).Comment("操作管理员")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_role", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("pid").Default(0).Comment("父级id")
		table.String("name").Length(30).Nullable().Comment("角色名称")
		table.String("code").Length(100).Nullable().Comment("角色代码")
		table.TinyInteger("is_super_admin").Default(0).Comment("是否超级管理员: 1是 0否")
		table.TinyInteger("role_type").Nullable().Comment("角色类型")
		table.SmallInteger("data_scope").Default(1).Comment("数据范围")
		table.SmallInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.String("remark").Length(255).Nullable().Comment("备注")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_role_dept", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("role_id").Comment("用户主键")
		table.BigInteger("dept_id").Comment("角色主键")
		table.Primary("role_id", "dept_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_role_menu", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("role_id").Comment("角色主键")
		table.BigInteger("menu_id").Comment("菜单主键")
		table.Primary("role_id", "menu_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_role_scope_dept", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("role_id").Comment("用户主键")
		table.BigInteger("dept_id").Comment("角色主键")
		table.Primary("role_id", "dept_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "sys_upload", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("文件信息ID")
		table.LongText("url").Comment("文件访问地址")
		table.BigInteger("size").Nullable().Comment("文件大小")
		table.String("size_info").Length(64).Nullable().Comment("文件大小有单位")
		table.String("hash").Length(64).Nullable().Comment("文件hash")
		table.String("filename").Length(255).Nullable().Comment("文件名称")
		table.String("original_filename").Length(255).Nullable().Comment("原始文件名")
		table.LongText("base_path").Nullable().Comment("基础存储路径")
		table.LongText("path").Nullable().Comment("存储路径")
		table.String("ext").Length(32).Nullable().Comment("文件扩展名")
		table.String("content_type").Length(100).Nullable().Comment("MIME类型")
		table.String("platform").Length(32).Nullable().Comment("存储平台")
		table.String("space").Length(50).Default("default").Comment("存储空间:default公开 private私有")
		table.Index("space").Name("idx_sys_upload_space")
		table.String("source").Length(64).Default("default").Comment("来源归属:default系统 plugin:{插件编码}")
		table.Index("source").Name("idx_sys_upload_source")
		table.String("th_url").Length(255).Nullable().Comment("缩略图访问路径")
		table.String("th_filename").Length(255).Nullable().Comment("缩略图文件名")
		table.BigInteger("th_size").Nullable().Comment("缩略图大小")
		table.String("th_size_info").Length(64).Nullable().Comment("缩略图大小有单位")
		table.String("th_content_type").Length(32).Nullable().Comment("缩略图MIME类型")
		table.String("object_id").Length(32).Nullable().Comment("文件所属对象id")
		table.String("object_type").Length(32).Nullable().Comment("文件所属对象类型")
		table.Text("attr").Nullable().Comment("附加属性")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("更新时间")
		table.BigInteger("created_by").Nullable().Comment("创建用户")
		table.BigInteger("updated_by").Nullable().Comment("更新用户")
	})
}

func systemNotepadTables(ctx context.Context) error {
	if err := schema.Create(ctx, "sys_notepad_folder", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("pid").Default(0).Comment("父级ID,0为顶级")
		table.BigInteger("user_id").Default(0).Comment("用户ID")
		table.String("name").Length(100).Default("").Comment("文件夹名称")
		table.String("icon").Length(100).Nullable().Comment("图标")
		table.Integer("sort").Default(0).Comment("排序")
		table.Integer("doc_count").Default(0).Comment("文档数量")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Index("user_id", "pid").Name("idx_user_pid")
		table.Index("user_id", "sort").Name("idx_user_sort")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "sys_notepad_document", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("folder_id").Default(0).Comment("所属文件夹ID")
		table.BigInteger("user_id").Default(0).Comment("用户ID")
		table.String("title").Length(255).Default("未命名文档").Comment("文档标题")
		table.LongText("content").Nullable().Comment("文档内容(Markdown)")
		table.LongText("content_html").Nullable().Comment("文档内容(HTML)")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Index("user_id", "folder_id").Name("idx_user_folder")
		table.Index("updated_at").Name("idx_updated_at")
	})
}

func systemPluginTables(ctx context.Context) error {
	// support_app is varchar(255): the PHP alter widened it to hold the
	// comma-separated plugin dependency list.
	if err := schema.Create(ctx, "sys_plugin", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("title").Length(128).Comment("插件标题")
		table.LongText("icon").Nullable().Comment("插件图标")
		table.String("key").Length(64).Unique().Comment("插件标识")
		table.String("desc").Length(255).Nullable().Comment("插件描述")
		table.TinyInteger("status").Default(1).Comment("状态: 1启用 0禁用")
		table.String("author").Length(64).Nullable().Comment("作者")
		table.String("version").Length(20).Comment("插件版本")
		table.String("type").Length(32).Default("custom").Comment("插件类型")
		table.LongText("cover").Nullable().Comment("插件封面")
		table.LongText("variables").Nullable().Comment("插件变量配置")
		table.String("support_app").Length(255).Default("admin").Comment("前置插件依赖（插件代码，多个逗号分隔）")
		table.BigInteger("installed_at").Nullable().Comment("安装时间")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Index("key")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "sys_plugin_log", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("action").Length(32).Comment("操作类型")
		table.String("key").Length(64).Comment("插件标识")
		table.String("pre_upgrade_version").Length(20).Nullable().Comment("升级前版本")
		table.String("post_upgrade_version").Length(20).Nullable().Comment("升级后版本")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Index("key")
		table.Index("action")
	})
}

func systemMessageTables(ctx context.Context) error {
	// The message tables already carry the add_source migration's columns
	// and the message_template_source_unique migration's final unique key.
	if err := schema.Create(ctx, "sys_message_category", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("pid").Default(0).Comment("父级ID(0=顶级)")
		table.String("key").Length(50).Comment("分类标识")
		table.String("name").Length(100).Comment("分类名称")
		table.String("icon").Length(50).Nullable().Comment("图标")
		table.String("description").Length(255).Nullable().Comment("描述")
		table.Integer("sort").Default(0).Comment("排序")
		table.Integer("level").Default(0).Comment("层级(0=顶级)")
		table.String("path").Length(255).Default("").Comment("路径(如: 0-1-2)")
		table.TinyInteger("is_show").Default(1).Comment("是否显示")
		table.TinyInteger("is_system").Default(1).Comment("是否系统内置: 1-是 0-否")
		table.String("source").Length(50).Default("system").Comment("数据来源: system=框架 plugin:{name}=插件 user=后台自建")
		table.TinyInteger("enabled").Default(1).Comment("是否启用: 1-是 0-否")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Unique("key").Name("uk_key")
		table.Index("pid").Name("idx_pid")
		table.Index("source").Name("idx_msg_category_source")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_message_definition", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("category_id").Comment("所属分类ID")
		table.String("key").Length(50).Comment("定义标识(同一分类内唯一)")
		table.String("name").Length(100).Comment("定义名称")
		table.String("description").Length(255).Nullable().Comment("描述")
		table.TinyInteger("default_on").Default(1).Comment("默认是否开启订阅: 1-开启 0-关闭")
		table.String("nav_type").Length(20).Nullable().Comment("导航类型: router-内部路由 url-外部链接 none-无导航")
		table.String("nav_value").Length(500).Nullable().Comment("导航值: 路由路径或URL")
		table.Integer("sort").Default(0).Comment("排序")
		table.TinyInteger("is_system").Default(1).Comment("是否系统内置: 1-是 0-否")
		table.String("source").Length(50).Default("system").Comment("数据来源: system=框架 plugin:{name}=插件 user=后台自建")
		table.TinyInteger("enabled").Default(1).Comment("是否启用: 1-是 0-否")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Unique("category_id", "key").Name("uk_category_definition")
		table.Index("category_id").Name("idx_msg_definition_category_id")
		table.Index("source").Name("idx_msg_definition_source")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_message_template", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("type").Length(30).Default("system").Comment("模板类型: system-系统内 sms-短信 email-邮件 webhook-webhook")
		table.String("key").Length(100).Nullable().Comment("模板稳定标识(与 source+type 组合唯一, 用于数据同步幂等)")
		table.String("template_id").Length(100).Nullable().Comment("外部模板ID(如短信模板ID)")
		table.String("title").Length(200).Nullable().Comment("消息标题(模板)")
		table.Text("content_template").Nullable().Comment("内容模板")
		table.Text("payload_template").Nullable().Comment("Webhook结构化字段模板JSON")
		table.String("button_template").Length(500).Nullable().Comment("按钮模板(JSON)")
		table.String("url").Length(500).Nullable().Comment("PC端跳转链接")
		table.String("uni_url").Length(500).Nullable().Comment("移动端跳转链接")
		table.String("webhook_url").Length(500).Nullable().Comment("Webhook地址")
		table.String("image").Length(255).Nullable().Comment("消息图片")
		table.TinyInteger("enabled").Default(1).Comment("开启状态: 1-开启 0-关闭")
		table.TinyInteger("push_rule").Default(0).Comment("推送规则: 0-即时推送 1-延迟推送")
		table.Integer("minute").Default(0).Comment("延迟推送分钟数")
		table.TinyInteger("is_system").Default(1).Comment("是否系统内置: 1-是 0-否")
		table.String("source").Length(50).Default("system").Comment("数据来源: system=框架 plugin:{name}=插件 user=后台自建")
		table.TinyInteger("is_modified").Default(0).Comment("种子模板是否被后台编辑过")
		table.BigInteger("modified_by").Nullable().Comment("最后修改人管理员ID")
		table.Text("seed_snapshot").Nullable().Comment("首次修改前种子模板字段快照")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Unique("source", "type", "key").Name("uk_msg_template_source_type_key")
		table.Index("source").Name("idx_msg_template_source")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_message_definition_template", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigIncrements("id").Comment("主键")
		table.BigInteger("definition_id").Comment("消息定义ID")
		table.BigInteger("template_id").Comment("消息模板ID")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Unique("definition_id", "template_id").Name("uk_definition_template")
		table.Index("definition_id").Name("idx_definition_template_definition_id")
		table.Index("template_id").Name("idx_template_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_message", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("definition_id").Nullable().Comment("消息定义ID")
		table.BigInteger("category_id").Nullable().Comment("分类ID(冗余,快速聚合)")
		table.String("title").Length(200).Comment("消息标题")
		table.Text("content").Nullable().Comment("消息内容")
		table.BigInteger("sender_id").Nullable().Comment("发送者ID")
		table.BigInteger("receiver_id").Comment("接收者ID")
		table.String("status").Length(20).Default("unread").Comment("状态: unread-未读 read-已读")
		table.Integer("priority").Default(0).Comment("优先级: 0-低 1-中 2-高 3-紧急")
		table.String("channel").Length(50).Nullable().Comment("发送渠道")
		table.BigInteger("related_id").Nullable().Comment("关联业务ID")
		table.String("related_type").Length(50).Nullable().Comment("关联业务类型")
		table.String("action_url").Length(500).Nullable().Comment("跳转链接")
		table.Text("action_params").Nullable().Comment("跳转参数(JSON)")
		table.Text("extra_data").Nullable().Comment("扩展数据(JSON)")
		table.String("message_uuid").Length(64).Nullable().Comment("消息唯一标识")
		table.Integer("read_at").Nullable().Comment("读取时间戳")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Integer("expired_at").Nullable().Comment("过期时间戳")
		table.Index("receiver_id").Name("idx_receiver_id")
		table.Index("receiver_id", "status").Name("idx_receiver_status")
		table.Index("definition_id").Name("idx_msg_definition_id")
		table.Index("category_id").Name("idx_msg_category_id")
		table.Index("sender_id").Name("idx_sender_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "sys_message_subscribe", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigIncrements("id").Comment("主键")
		table.BigInteger("user_id").Comment("用户ID")
		table.BigInteger("definition_id").Comment("消息定义ID（有记录=该用户已退订此消息）")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Unique("user_id", "definition_id").Name("uk_user_definition")
		table.Index("user_id").Name("idx_user_id")
		table.Index("definition_id").Name("idx_msg_subscribe_definition_id")
	})
}

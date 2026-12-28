package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// --- 2026_01_01_000004_create_member_tables ---
// createMemberTables rebuilds the PHP create_member_tables migration 1:1
// (the add_upgrade_columns last_active_time column is already folded in).
func createMemberTables(ctx context.Context) error {
	if err := schema.Create(ctx, "member", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("username").Length(50).Unique().Comment("用户名")
		table.String("email").Length(100).Nullable().Comment("邮箱")
		table.String("phone").Length(20).Nullable().Comment("手机号")
		table.String("password").Length(255).Comment("密码")
		table.String("nickname").Length(50).Nullable().Comment("昵称")
		table.String("avatar").Length(255).Nullable().Comment("头像")
		table.BigInteger("level_id").Default(1).Comment("等级ID")
		table.Integer("points").Default(0).Comment("积分")
		table.Decimal("balance", 10, 2).Default(0).Comment("余额")
		table.TinyInteger("gender").Default(0).Comment("性别: 0-未知 1-男 2-女")
		table.Integer("birthday").Nullable().Comment("生日时间戳")
		table.Integer("last_login_time").Nullable().Comment("最后登录时间戳")
		table.Integer("last_active_time").Nullable().Comment("最后活跃时间戳(任意有效请求节流更新)")
		table.String("last_login_ip").Length(50).Nullable().Comment("最后登录IP")
		table.Integer("login_count").Default(0).Comment("登录次数")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1-启用 0-禁用")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Integer("deleted_at").Nullable().Comment("删除时间戳")
		table.LongText("bio").Nullable().Comment("个人简介")
		table.Index("level_id")
		table.Index("enabled")
		table.Index("created_at")
		table.Index("last_active_time").Name("idx_member_last_active_time")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_bill", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.TinyInteger("type").Comment("类型: 1-收入 2-支出")
		table.TinyInteger("category").Comment("分类: 1-充值 2-提现 3-订单 4-退款 5-积分 6-签到 99-其他")
		table.Decimal("amount", 10, 2).Comment("金额")
		table.Decimal("balance", 10, 2).Nullable().Comment("余额")
		table.String("description").Length(255).Nullable().Comment("描述")
		table.String("order_sn").Length(50).Nullable().Comment("订单号")
		table.TinyInteger("status").Default(0).Comment("状态: 0-待处理 1-成功 2-失败")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Index("member_id")
		table.Index("type")
		table.Index("category")
		table.Index("status")
		table.Index("created_at")
		table.Index("order_sn")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_level", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("name").Length(50).Unique().Comment("等级名称")
		table.TinyInteger("level").Comment("等级值")
		table.Integer("min_points").Default(0).Comment("最低积分")
		table.Integer("max_points").Default(0).Comment("最高积分")
		table.Decimal("discount", 3, 2).Default(1.00).Comment("折扣率")
		table.String("icon").Length(255).Nullable().Comment("等级图标")
		table.String("color").Length(20).Nullable().Comment("等级颜色")
		table.String("description").Length(255).Nullable().Comment("等级描述")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1-启用 0-禁用")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Index("level")
		table.Index("enabled")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_menu", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("name").Length(100).Comment("菜单名称")
		table.String("url").Length(255).Comment("菜单链接")
		table.String("icon").Length(100).Nullable().Comment("菜单图标")
		table.BigInteger("parent_id").Default(0).Comment("父级ID")
		table.TinyInteger("level").Default(1).Comment("级别")
		table.TinyInteger("type").Default(1).Comment("菜单类型: 1-普通菜单 2-开通菜单")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.TinyInteger("target").Default(2).Comment("目标窗口: 1-当前窗口 2-新窗口")
		table.Decimal("price", 10, 2).Default(0).Comment("开通价格")
		table.TinyInteger("is_open").Default(0).Comment("是否开通: 1-已开通 0-未开通")
		table.String("open_condition").Length(255).Nullable().Comment("开通条件")
		table.TinyInteger("is_show").Default(1).Comment("显示状态: 1-显示 0-隐藏")
		table.TinyInteger("status").Default(1).Comment("状态: 1-启用 0-禁用")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Integer("deleted_at").Nullable().Comment("删除时间戳")
		table.Index("parent_id")
		table.Index("type")
		table.Index("sort")
		table.Index("is_open")
		table.Index("is_show")
		table.Index("status")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_points", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.Integer("points").Default(0).Comment("积分数量")
		table.Integer("balance").Nullable().Comment("操作后积分")
		table.TinyInteger("type").Nullable().Comment("积分类型: 1-增加 2-减少 3-调整")
		table.String("source").Length(255).Nullable().Comment("积分来源")
		table.String("remark").Length(255).Nullable().Comment("备注")
		table.String("operator").Length(50).Nullable().Comment("操作人")
		table.String("order_id").Length(50).Nullable().Comment("订单ID")
		table.Integer("created_at").Nullable().Comment("创建时间")
		table.Integer("updated_at").Nullable().Comment("创建时间")
		table.Index("member_id")
		table.Index("type")
		table.Index("created_at")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_sign", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.Date("sign_date").Nullable().Comment("签到日期")
		table.Integer("points").Default(0).Comment("签到积分")
		table.SmallInteger("continuous_days").Default(1).Comment("连续签到天数")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable()
		table.String("device_ip").Length(50).Nullable()
		table.String("device_ua").Length(50).Nullable()
		table.Unique("member_id", "sign_date")
		table.Index("member_id")
		table.Index("sign_date")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_tag", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.String("name").Length(50).Unique().Comment("标签名称")
		table.String("color").Length(20).Nullable().Comment("标签颜色")
		table.String("description").Length(255).Nullable().Comment("标签描述")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1-启用 0-禁用")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Index("sort")
		table.Index("enabled")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_tag_permission", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("menu_id").Comment("WEB_MENU_ID")
		table.BigInteger("tag_id").Comment("标签ID")
		table.Primary("menu_id", "tag_id")
		table.Index("menu_id")
		table.Index("tag_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_tag_relation", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("member_id").Comment("会员ID")
		table.BigInteger("tag_id").Comment("标签ID")
		table.Unique("member_id", "tag_id")
		table.Index("member_id")
		table.Index("tag_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_third_party", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.TinyInteger("platform").Default(0).Comment("平台类型: 1=QQ, 2=微信, 3=微博, 4=抖音")
		table.String("openid").Length(255).Default("").Comment("第三方OpenID")
		table.String("unionid").Length(255).Default("").Comment("第三方UnionID")
		table.String("nickname").Length(50).Default("").Comment("昵称")
		table.String("avatar").Length(255).Default("").Comment("头像")
		table.TinyInteger("gender").Default(0).Comment("性别: 0=未知, 1=男, 2=女")
		table.String("country").Length(50).Default("").Comment("国家")
		table.String("province").Length(50).Default("").Comment("省份")
		table.String("city").Length(50).Default("").Comment("城市")
		table.String("access_token").Length(255).Default("").Comment("访问令牌")
		table.String("refresh_token").Length(255).Default("").Comment("刷新令牌")
		table.TinyInteger("enabled").Default(1).Comment("状态: 0=禁用, 1=启用")
		table.Integer("expires_at").Nullable().Comment("令牌过期时间")
		table.Integer("created_at").Nullable().Comment("创建时间")
		table.Integer("updated_at").Nullable().Comment("更新时间")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "member_withdraw", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.BigInteger("account_id").Nullable().Comment("提现账号ID")
		table.Decimal("amount", 10, 2).Comment("提现金额")
		table.Decimal("fee", 10, 2).Default(0).Comment("手续费")
		table.Decimal("actual_amount", 10, 2).Default(0).Comment("实际到账金额")
		table.TinyInteger("status").Nullable().Comment("状态")
		table.String("bank_name").Length(100).Nullable().Comment("银行名称")
		table.String("bank_account").Length(50).Nullable().Comment("银行账号")
		table.String("bank_cardholder").Length(50).Nullable().Comment("持卡人姓名")
		table.String("order_sn").Length(50).Nullable().Comment("订单号")
		table.String("remark").Length(255).Nullable().Comment("备注")
		table.String("audit_remark").Length(255).Nullable().Comment("审核备注")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Integer("audit_at").Nullable().Comment("审核时间戳")
		table.Index("member_id")
		table.Index("account_id")
		table.Index("status")
		table.Index("created_at")
		table.Index("order_sn")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "member_withdraw_account", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.TinyInteger("type").Comment("账号类型")
		table.String("bank_name").Length(100).Nullable().Comment("银行名称")
		table.String("account_name").Length(50).Nullable().Comment("账户名称")
		table.String("account_number").Length(50).Nullable().Comment("账号号码")
		table.String("branch_name").Length(100).Nullable().Comment("支行名称")
		table.TinyInteger("is_default").Default(0).Comment("是否默认: 1-是 0-否")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1-启用 0-禁用")
		table.Integer("created_at").Nullable().Comment("创建时间戳")
		table.Integer("updated_at").Nullable().Comment("更新时间戳")
		table.Integer("deleted_at").Nullable().Comment("删除时间戳")
		table.Index("member_id")
		table.Index("type")
		table.Index("is_default")
		table.Index("enabled")
	})
}

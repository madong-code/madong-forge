package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// createWebTables rebuilds the PHP create_web_tables migration 1:1 (the
// add_contact_to_web_link column is already folded in).
func createWebTables(ctx context.Context) error {
	if err := schema.Create(ctx, "web_menu", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.BigInteger("pid").Default(0).Comment("父ID")
		table.String("app").Length(32).Default("web").Comment("应用编码")
		table.String("category").Length(32).Default("1").Comment("菜单分类")
		table.String("source").Length(50).Default("system").Comment("菜单来源")
		table.String("code").Length(64).Nullable().Comment("唯一编码")
		table.TinyInteger("is_public").Default(0).Comment("是否公开菜单: 0否(需权限) 1是(所有人可见)")
		table.TinyInteger("is_no_auth").Default(0).Comment("is_public=0时是否跳过权限校验: 0=需权限 1=仅需登录")
		table.String("name").Length(64).Comment("菜单名称")
		table.String("url").Length(255).Nullable().Comment("链接地址")
		table.String("icon").Length(64).Nullable().Comment("菜单图标")
		table.Integer("level").Default(1).Comment("菜单级别")
		table.Integer("type").Default(1).Comment("菜单类型: 1目录 2菜单 3按钮 4接口 5内链 6外链")
		table.BigInteger("sort").Default(999).Comment("排序")
		table.Integer("target").Default(1).Comment("打开方式: 1当前窗口 2新窗口")
		table.JSON("extra").Nullable().Comment("扩展数据:JSON格式任意配置")
		table.TinyInteger("is_show").Default(1).Comment("是否显示: 0否 1是")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.Index("code")
		table.Index("app")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "web_link", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("name").Length(64).Comment("链接名称")
		table.String("url").Length(255).Comment("链接地址")
		table.String("logo").Length(255).Nullable().Comment("链接 logo")
		table.String("description").Length(255).Nullable().Comment("链接描述")
		table.String("contact").Length(128).Nullable().Comment("联系方式（申请友链提交）")
		table.String("category").Length(32).Default("footer").Comment("链接分类")
		table.String("target").Length(10).Default("_blank").Comment("打开方式")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.SmallInteger("sort").Default(0).Comment("排序")
		table.Integer("click_count").Default(0).Comment("点击次数")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "web_adv", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键")
		table.String("title").Length(64).Comment("广告标题")
		table.String("link").Length(255).Nullable().Comment("链接地址")
		table.String("image").Length(255).Comment("广告图片")
		table.String("description").Length(500).Nullable().Comment("广告描述")
		table.Integer("sort").Default(0).Comment("排序")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1正常 0停用")
		table.BigInteger("start_time").Nullable().Comment("开始时间")
		table.BigInteger("end_time").Nullable().Comment("结束时间")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
	})
}

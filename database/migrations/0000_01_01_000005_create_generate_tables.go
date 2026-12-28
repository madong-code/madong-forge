package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// --- 2026_01_01_000005_create_generate_tables ---
func createGenerateTables(ctx context.Context) error {
	if err := schema.Create(ctx, "generate_table", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键ID")
		table.String("table_name").Length(100).Unique().Comment("表名")
		table.String("table_content").Length(200).Nullable().Comment("表内容/注释")
		table.String("module_name").Length(100).Comment("模块名")
		table.String("class_name").Length(100).Nullable().Comment("类名")
		table.TinyInteger("edit_type").Default(1).Comment("编辑类型")
		table.String("plugin_name").Length(100).Nullable().Comment("插件名")
		table.TinyInteger("order_type").Default(0).Comment("排序类型")
		table.String("parent_menu").Length(100).Nullable().Comment("父级菜单")
		table.Text("relations").Nullable().Comment("关联关系")
		table.Integer("push_sync_count").Default(0).Comment("推送同步计数")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1=启用 0=停用")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("table_name")
		table.Index("module_name")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "generate_column", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键ID")
		table.BigInteger("table_id").Comment("表ID")
		table.String("column_name").Length(100).Comment("列名")
		table.String("column_comment").Length(200).Nullable().Comment("列注释")
		table.String("column_type").Length(50).Comment("列类型")
		table.TinyInteger("is_required").Default(0).Comment("是否必填: 1=是 0=否")
		table.TinyInteger("is_pk").Default(0).Comment("是否主键: 1=是 0=否")
		table.TinyInteger("is_insert").Default(1).Comment("是否插入字段: 1=是 0=否")
		table.TinyInteger("is_update").Default(1).Comment("是否更新字段: 1=是 0=否")
		table.TinyInteger("is_lists").Default(1).Comment("是否列表字段: 1=是 0=否")
		table.TinyInteger("is_query").Default(0).Comment("是否查询字段: 1=是 0=否")
		table.TinyInteger("is_search").Default(0).Comment("是否搜索字段: 1=是 0=否")
		table.String("query_type").Length(50).Nullable().Comment("查询方式")
		table.String("view_type").Length(50).Nullable().Comment("视图类型")
		table.String("dict_type").Length(100).Nullable().Comment("字典类型")
		table.String("plugin").Length(100).Nullable().Comment("插件")
		table.String("model").Length(100).Nullable().Comment("模型")
		table.Integer("sort").Default(0).Comment("排序")
		table.String("label_key").Length(100).Nullable().Comment("标签键")
		table.String("value_key").Length(100).Nullable().Comment("值键")
		table.BigInteger("create_time").Nullable().Comment("创建时间")
		table.BigInteger("update_time").Nullable().Comment("更新时间")
		table.TinyInteger("is_delete").Default(0).Comment("是否删除: 1=是 0=否")
		table.TinyInteger("is_order").Default(0).Comment("是否排序: 1=是 0=否")
		table.String("validate_type").Length(50).Nullable().Comment("验证类型")
		table.TinyInteger("enabled").Default(1).Comment("状态: 1=启用 0=停用")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("deleted_at").Nullable().Comment("删除时间")
		table.LongText("remark").Nullable().Comment("备注")
		table.Index("table_id")
		table.Index("column_name")
		table.Index("is_query")
		table.Index("table_id", "column_name")
		table.Foreign("table_id").Name("generate_column_table_fk").References("generate_table").CascadeOnDelete()
	})
}

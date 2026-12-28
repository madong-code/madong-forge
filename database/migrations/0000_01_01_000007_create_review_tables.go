package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// createReviewTables rebuilds the PHP create_sys_review_tables migration 1:1.
func createReviewTables(ctx context.Context) error {
	if err := schema.Create(ctx, "sys_review", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID主键")
		table.String("reviewable_type").Length(191).Comment("关联模型类型")
		table.BigInteger("reviewable_id").Comment("关联模型ID")
		table.TinyInteger("status").Default(0).Comment("审核状态:0待审 1通过 2拒绝 3取消 4审批中")
		table.LongText("reason").Nullable().Comment("审核原因/备注")
		table.BigInteger("reviewer_id").Nullable().Comment("审核人ID")
		table.Integer("reviewed_at").Nullable().Comment("审核时间戳")
		table.String("flow_instance_id").Length(100).Nullable().Comment("审批流实例ID")
		table.JSON("extra_data").Nullable().Comment("扩展数据")
		table.String("flow_type").Length(20).Default("simple").Comment("审核模式:simple|workflow")
		table.String("cancel_reason").Length(255).Nullable().Comment("取消原因")
		table.BigInteger("created_by").Comment("创建人ID")
		table.BigInteger("updated_by").Nullable().Comment("更新人ID")
		table.Integer("created_at").Comment("创建时间戳")
		table.Integer("updated_at").Comment("更新时间戳")
		table.Integer("deleted_at").Nullable().Comment("软删除时间戳")
		table.Index("reviewable_type", "reviewable_id")
		table.Index("status")
		table.Index("reviewer_id")
		table.Index("flow_instance_id")
		table.Index("created_at")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "sys_review_archive", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键(沿用审核ID)")
		table.String("reviewable_type").Length(50).Nullable().Comment("审核类型键")
		table.BigInteger("reviewable_id").Nullable().Comment("审核对象ID")
		table.TinyInteger("status").Default(0).Comment("审核状态:0待审 1通过 2拒绝 3取消 4审批中")
		table.String("reason").Length(255).Nullable().Comment("审核意见")
		table.BigInteger("reviewer_id").Nullable().Comment("审核人ID")
		table.Integer("reviewed_at").Nullable().Comment("审核时间")
		table.JSON("extra_data").Nullable().Comment("业务快照(标题/内容/申请人等)")
		table.String("flow_type").Length(20).Default("simple").Comment("审核模式:simple|workflow")
		table.String("flow_instance_id").Length(100).Nullable().Comment("外部审批流实例ID")
		table.String("cancel_reason").Length(255).Nullable().Comment("取消原因")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Integer("deleted_at").Unsigned().Nullable().Comment("删除时间")
		table.Integer("archived_at").Nullable().Comment("归档时间")
		table.Index("reviewable_type", "reviewable_id").Name("idx_reviewable")
		table.Index("status").Name("idx_status")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "sys_review_log", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("主键(雪花ID)")
		table.BigInteger("review_id").Nullable().Comment("审核记录ID")
		table.String("action").Length(20).Comment("操作:approve|reject|cancel")
		table.BigInteger("operator_id").Nullable().Comment("操作人ID")
		table.Text("reason").Nullable().Comment("原因")
		table.BigInteger("created_by").Nullable().Comment("创建者")
		table.BigInteger("updated_by").Nullable().Comment("更新者")
		table.BigInteger("created_at").Nullable().Comment("创建时间")
		table.BigInteger("updated_at").Nullable().Comment("修改时间")
		table.Integer("deleted_at").Unsigned().Nullable().Comment("删除时间")
		table.Index("review_id").Name("idx_review_id")
	})
}

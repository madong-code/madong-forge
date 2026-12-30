package migrations

import (
	"context"
	"go.laravel.com/schema"
)

// createFrontendMemberTables adds the member_address table and the is_resign
// column used by the front-end member API ported from PHP app/api.
func createFrontendMemberTables(ctx context.Context) error {
	if err := schema.Create(ctx, "member_address", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.BigInteger("id").Primary().Comment("雪花ID")
		table.BigInteger("member_id").Comment("会员ID")
		table.String("name").Length(50).Comment("收货人")
		table.String("phone").Length(20).Comment("手机号")
		table.String("province").Length(50).Comment("省")
		table.String("city").Length(50).Comment("市")
		table.String("district").Length(50).Comment("区")
		table.String("address").Length(255).Comment("详细地址")
		table.String("zipcode").Length(20).Nullable().Comment("邮编")
		table.TinyInteger("is_default").Default(0).Comment("是否默认")
		table.TinyInteger("enabled").Default(1).Comment("状态")
		table.Integer("created_at").Nullable()
		table.Integer("updated_at").Nullable()
		table.Integer("deleted_at").Nullable()
		table.Index("member_id")
		table.Index("enabled")
	}); err != nil {
		return err
	}

	// member_sign.is_resign marks a retroactive (make-up) sign-in.
	return schema.Alter(ctx, "member_sign", func(table *schema.Blueprint) {
		table.TinyInteger("is_resign").Default(0).Comment("是否补签")
	})
}

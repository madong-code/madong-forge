package seeders

import (
	"context"
	"go.laravel.com/db"
	"madong/core/foundation/snowflake"
	"time"
)

// seedMemberLevels 对齐原版 MemberLevelSeeder:五个内置会员等级。
func seedMemberLevels(ctx context.Context) error {
	if _, err := db.Table("member_level").Delete(ctx); err != nil {
		return err
	}

	now := time.Now().Unix()
	levels := []struct {
		name      string
		level     int64
		minPoints int64
		maxPoints int64
		discount  float64
		icon      string
	}{
		{"黄金", 1, 0, 99, 0, "ant-design:account-book-filled"},
		{"铂金", 2, 100, 999, 9.80, "ant-design:android-outlined"},
		{"钻石", 3, 1000, 4999, 9.00, "ant-design:ant-cloud-outlined"},
		{"星耀", 4, 5000, 9999, 8.00, "ant-design:ant-cloud-outlined"},
		{"王者", 5, 10000, 9999999, 7.00, "ant-design:ant-cloud-outlined"},
	}

	rows := make([]db.Values, 0, len(levels))
	for _, item := range levels {
		rows = append(rows, db.Values{
			"id":          snowflake.Next(),
			"name":        item.name,
			"level":       item.level,
			"min_points":  item.minPoints,
			"max_points":  item.maxPoints,
			"discount":    item.discount,
			"icon":        item.icon,
			"color":       nil,
			"description": "",
			"enabled":     int64(1),
			"created_at":  now,
			"updated_at":  now,
		})
	}

	return db.Table("member_level").Insert(ctx, rows...)
}

package seeders

import (
	"context"
	"go.laravel.com/db"
	"golang.org/x/crypto/bcrypt"
	"time"
)

// seedAdmin 对齐原版 AdminSeeder:固定 id=1 的超级管理员 admin/123456(bcrypt)。
func seedAdmin(ctx context.Context) error {
	if _, err := db.Table("sys_admin").Delete(ctx); err != nil {
		return err
	}

	password, err := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	now := time.Now().Unix()

	return db.Table("sys_admin").Insert(ctx, db.Values{
		"id":         int64(1),
		"user_name":  "admin",
		"real_name":  "超级管理员",
		"nick_name":  "超级管理员",
		"password":   string(password),
		"email":      "admin@example.com",
		"avatar":     "",
		"is_super":   int64(1),
		"enabled":    int64(1),
		"created_at": now,
		"updated_at": now,
	})
}

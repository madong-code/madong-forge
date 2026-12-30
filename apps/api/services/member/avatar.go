package member

import (
	"context"
	"go.laravel.com/db"
	svcfiles "madong/apps/admin/services/files"
	"madong/apps/api/services"
	"strconv"
	"strings"
	"time"
)

// SaveAvatar validates the image and stores it through the shared upload
// service, then writes member.avatar and returns {url, filename}.
func SaveAvatar(ctx context.Context, id string, file svcfiles.UploadFile, host string) (map[string]any, error) {
	m, err := CurrentMember(ctx, id)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(file.ContentType) {
	case "image/jpeg", "image/jpg", "image/png", "image/gif", "image/webp":
	default:
		return nil, services.NewError(400, "只支持jpg、png、gif、webp格式的图片")
	}
	if file.Size > 2<<20 {
		return nil, services.NewError(400, "图片大小不能超过2MB")
	}
	uid, _ := strconv.ParseInt(id, 10, 64)
	row, err := svcfiles.ServiceUpload(ctx, file, "avatar/"+time.Now().Format("Ym"), "avatar", host, uid)
	if err != nil {
		return nil, services.NewError(500, "头像上传失败，未获取到文件地址")
	}
	basePath := svcfiles.TextPtr(row.BasePath)
	if basePath == "" {
		basePath = svcfiles.TextPtr(row.URL)
	}
	if basePath == "" {
		return nil, services.NewError(500, "头像上传失败，未获取到文件地址")
	}
	if _, err := db.Table(tableMember).WhereEq("id", m.ID).Update(ctx, db.Values{
		"avatar": basePath, "updated_at": time.Now().Unix(),
	}); err != nil {
		return nil, err
	}
	return map[string]any{"url": svcfiles.TextPtr(row.URL), "filename": svcfiles.TextPtr(row.Filename)}, nil
}

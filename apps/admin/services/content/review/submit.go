package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.laravel.com/db"
	"madong/apps/admin/services/content"
	svccontent "madong/apps/admin/services/content"
	"madong/apps/shared/morph"
	"madong/core/foundation/snowflake"
	"strings"
)

// SubmitReview creates a polymorphic review for alias + targetID, mirroring
// PHP ReviewService::createReview. alias must be registered in config/review.json
// or by a plugin through core/plugin.RegisterMorphMaps. Both the running table
// and the archive table receive the same snowflake ID inside one transaction,
// and extra_data captures a display snapshot so approval never depends on JOINs.
func SubmitReview(ctx context.Context, alias string, targetID, createdBy int64, extra map[string]any) (int64, error) {
	alias = strings.TrimSpace(alias)
	if alias == "" || targetID <= 0 {
		return 0, errors.New("审核对象不能为空")
	}
	if len(morph.All()) > 0 {
		if _, ok := morph.ByAlias(alias); !ok {
			return 0, fmt.Errorf("未注册的审核多态别名: %s", alias)
		}
	}
	exists, err := db.Table(content.TableReview).WhereNull("deleted_at").
		WhereEq("reviewable_type", alias).WhereEq("reviewable_id", targetID).Exists(ctx)
	if err != nil {
		return 0, err
	}
	if exists {
		return 0, errors.New("该记录已存在审核记录")
	}

	snapshot := map[string]any{}
	if table, ok := morph.TableOf(alias); ok {
		if row, err := content.LoadMorphTarget(ctx, table, targetID); err == nil && row != nil {
			snapshot = row
		}
	}
	for _, field := range []string{"title", "content", "applicant"} {
		snapshot[field] = morph.ResolveField(ctx, alias, field, snapshot)
	}
	for key, value := range extra {
		snapshot[key] = value
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}

	reviewID := snowflake.Next()
	now := svccontent.Now()
	values := db.Values{
		"id": reviewID, "reviewable_type": alias, "reviewable_id": targetID,
		"status": StatusPending, "flow_type": "simple",
		"extra_data": string(raw), "created_by": createdBy,
		"created_at": now, "updated_at": now,
	}
	archive := db.Values{
		"id": reviewID, "reviewable_type": alias, "reviewable_id": targetID,
		"status": StatusPending, "flow_type": "simple",
		"extra_data": string(raw), "created_by": createdBy,
		"created_at": now, "updated_at": now,
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := db.Table(content.TableReview).Insert(ctx, values); err != nil {
			return err
		}
		return content.InsertArchiveReview(ctx, archive)
	})
	if err != nil {
		return 0, err
	}
	return reviewID, nil
}

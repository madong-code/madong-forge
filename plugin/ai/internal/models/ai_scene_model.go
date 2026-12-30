package models

// SceneModel is one row of ai_scene_model.
type SceneModel struct {
	ID        int64  `db:"id" json:"id,string"`
	TenantID  int64  `db:"tenant_id" json:"tenant_id,string"`
	Scene     string `db:"scene" json:"scene"`
	ModelID   int64  `db:"model_id" json:"model_id,string"`
	CreatedAt *int64 `db:"created_at" json:"created_at"`
	UpdatedAt *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy int64  `db:"created_by" json:"created_by"`
	UpdatedBy int64  `db:"updated_by" json:"updated_by"`
}

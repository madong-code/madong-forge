package models

// ArtifactVersion is one row of ai_artifact_version.
type ArtifactVersion struct {
	ID         int64  `db:"id" json:"id,string"`
	TenantID   int64  `db:"tenant_id" json:"tenant_id,string"`
	FileID     int64  `db:"file_id" json:"file_id,string"`
	Version    int64  `db:"version" json:"version"`
	Path       string `db:"path" json:"path"`
	Size       int64  `db:"size" json:"size"`
	Sha256     string `db:"sha256" json:"sha256"`
	ChangeNote string `db:"change_note" json:"change_note"`
	Source     string `db:"source" json:"source"`
	CreatedAt  *int64 `db:"created_at" json:"created_at"`
	UpdatedAt  *int64 `db:"updated_at" json:"updated_at"`
	CreatedBy  int64  `db:"created_by" json:"created_by"`
}

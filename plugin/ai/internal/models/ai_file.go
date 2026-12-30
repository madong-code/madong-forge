package models

// File is one row of ai_file.
type File struct {
	ID             int64   `db:"id" json:"id,string"`
	TenantID       int64   `db:"tenant_id" json:"tenant_id,string"`
	UserType       string  `db:"user_type" json:"user_type"`
	UserID         int64   `db:"user_id" json:"user_id,string"`
	VisitorID      string  `db:"visitor_id" json:"visitor_id"`
	Name           string  `db:"name" json:"name"`
	Kind           string  `db:"kind" json:"kind"`
	ArtifactType   string  `db:"artifact_type" json:"artifact_type"`
	Mime           string  `db:"mime" json:"mime"`
	Ext            string  `db:"ext" json:"ext"`
	Size           int64   `db:"size" json:"size"`
	Path           string  `db:"path" json:"path"`
	Sha256         string  `db:"sha256" json:"sha256"`
	ConversationID int64   `db:"conversation_id" json:"conversation_id,string"`
	MessageID      int64   `db:"message_id" json:"message_id,string"`
	TaskID         int64   `db:"task_id" json:"task_id,string"`
	StepID         int64   `db:"step_id" json:"step_id,string"`
	SpaceID        int64   `db:"space_id" json:"space_id,string"`
	ProjectID      int64   `db:"project_id" json:"project_id,string"`
	SourceDomain   string  `db:"source_domain" json:"source_domain"`
	Version        int64   `db:"version" json:"version"`
	LastAccessAt   *int64  `db:"last_access_at" json:"last_access_at"`
	TextExtracted  *string `db:"text_extracted" json:"text_extracted"`
	ParseStatus    string  `db:"parse_status" json:"parse_status"`
	MetaJSON       *string `db:"meta_json" json:"meta_json"`
	Status         int64   `db:"status" json:"status"`
	CreatedAt      *int64  `db:"created_at" json:"created_at"`
	UpdatedAt      *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt      *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy      int64   `db:"created_by" json:"created_by"`
	UpdatedBy      int64   `db:"updated_by" json:"updated_by"`
}

package models

// KnowledgeBase is one row of ai_knowledge_base.
type KnowledgeBase struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	Name             string  `db:"name" json:"name"`
	Code             *string `db:"code" json:"code"`
	Description      string  `db:"description" json:"description"`
	OwnerType        string  `db:"owner_type" json:"owner_type"`
	OwnerID          int64   `db:"owner_id" json:"owner_id,string"`
	Scope            string  `db:"scope" json:"scope"`
	ChunkSize        int64   `db:"chunk_size" json:"chunk_size"`
	ChunkOverlap     int64   `db:"chunk_overlap" json:"chunk_overlap"`
	VectorCollection string  `db:"vector_collection" json:"vector_collection"`
	DocCount         int64   `db:"doc_count" json:"doc_count"`
	ChunkCount       int64   `db:"chunk_count" json:"chunk_count"`
	TotalChars       int64   `db:"total_chars" json:"total_chars"`
	Status           int64   `db:"status" json:"status"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

package models

// KnowledgeDoc is one row of ai_knowledge_doc.
type KnowledgeDoc struct {
	ID           int64  `db:"id" json:"id,string"`
	TenantID     int64  `db:"tenant_id" json:"tenant_id,string"`
	KBID         int64  `db:"kb_id" json:"kb_id,string"`
	Title        string `db:"title" json:"title"`
	SourceType   string `db:"source_type" json:"source_type"`
	FileID       int64  `db:"file_id" json:"file_id,string"`
	SourceURL    string `db:"source_url" json:"source_url"`
	FileName     string `db:"file_name" json:"file_name"`
	FileExt      string `db:"file_ext" json:"file_ext"`
	FileSize     int64  `db:"file_size" json:"file_size"`
	ParseStatus  string `db:"parse_status" json:"parse_status"`
	VectorStatus string `db:"vector_status" json:"vector_status"`
	ChunkCount   int64  `db:"chunk_count" json:"chunk_count"`
	CharCount    int64  `db:"char_count" json:"char_count"`
	ErrorMsg     string `db:"error_msg" json:"error_msg"`
	ParsedAt     *int64 `db:"parsed_at" json:"parsed_at"`
	CreatedAt    *int64 `db:"created_at" json:"created_at"`
	UpdatedAt    *int64 `db:"updated_at" json:"updated_at"`
	DeletedAt    *int64 `db:"deleted_at" json:"deleted_at"`
	CreatedBy    int64  `db:"created_by" json:"created_by"`
	UpdatedBy    int64  `db:"updated_by" json:"updated_by"`
}

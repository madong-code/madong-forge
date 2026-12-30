package models

// KnowledgeChunk is one row of ai_knowledge_chunk.
type KnowledgeChunk struct {
	ID               int64  `db:"id" json:"id,string"`
	TenantID         int64  `db:"tenant_id" json:"tenant_id,string"`
	KBID             int64  `db:"kb_id" json:"kb_id,string"`
	DocID            int64  `db:"doc_id" json:"doc_id,string"`
	Seq              int64  `db:"seq" json:"seq"`
	Content          string `db:"content" json:"content"`
	CharLen          int64  `db:"char_len" json:"char_len"`
	VectorStatus     string `db:"vector_status" json:"vector_status"`
	VectorID         string `db:"vector_id" json:"vector_id"`
	EmbeddingModelID int64  `db:"embedding_model_id" json:"embedding_model_id,string"`
	CreatedAt        *int64 `db:"created_at" json:"created_at"`
	CreatedBy        int64  `db:"created_by" json:"created_by"`
}

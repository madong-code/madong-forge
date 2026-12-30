package models

// Upload is one row of sys_upload. The table has no deleted_at — the PHP
// Upload model carries no SoftDeletes trait and removeWithStorage
// hard-deletes both the row and the stored object.
type Upload struct {
	ID               int64      `db:"id" json:"id"`
	URL              *string    `db:"url" json:"url"`
	Size             *int64     `db:"size" json:"size"`
	SizeInfo         *string    `db:"size_info" json:"size_info"`
	Hash             *string    `db:"hash" json:"hash"`
	Filename         *string    `db:"filename" json:"filename"`
	OriginalFilename *string    `db:"original_filename" json:"original_filename"`
	BasePath         *string    `db:"base_path" json:"base_path"`
	Path             *string    `db:"path" json:"path"`
	Ext              *string    `db:"ext" json:"ext"`
	ContentType      *string    `db:"content_type" json:"content_type"`
	Platform         *string    `db:"platform" json:"platform"`
	Space            *string    `db:"space" json:"space"`
	Source           *string    `db:"source" json:"source"`
	ThURL            *string    `db:"th_url" json:"th_url"`
	ThFilename       *string    `db:"th_filename" json:"th_filename"`
	ThSize           *int64     `db:"th_size" json:"th_size"`
	ThSizeInfo       *string    `db:"th_size_info" json:"th_size_info"`
	ThContentType    *string    `db:"th_content_type" json:"th_content_type"`
	ObjectID         *string    `db:"object_id" json:"object_id"`
	ObjectType       *string    `db:"object_type" json:"object_type"`
	Attr             *string    `db:"attr" json:"attr"`
	CreatedAt        *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt        *Timestamp `db:"updated_at" json:"updated_at"`
	CreatedBy        *int64     `db:"created_by" json:"created_by"`
	UpdatedBy        *int64     `db:"updated_by" json:"updated_by"`
}

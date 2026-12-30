package models

// Provider is one row of ai_provider.
type Provider struct {
	ID               int64   `db:"id" json:"id,string"`
	TenantID         int64   `db:"tenant_id" json:"tenant_id,string"`
	Name             string  `db:"name" json:"name"`
	Protocol         string  `db:"protocol" json:"protocol"`
	BaseURL          string  `db:"base_url" json:"base_url"`
	ApiKeyCipher     *string `db:"api_key_cipher" json:"api_key_cipher"`
	ApiKeyMask       string  `db:"api_key_mask" json:"api_key_mask"`
	ExtraHeadersJSON *string `db:"extra_headers_json" json:"extra_headers_json"`
	TimeoutSeconds   int64   `db:"timeout_seconds" json:"timeout_seconds"`
	Status           int64   `db:"status" json:"status"`
	Sort             int64   `db:"sort" json:"sort"`
	Remark           *string `db:"remark" json:"remark"`
	CreatedAt        *int64  `db:"created_at" json:"created_at"`
	UpdatedAt        *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt        *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy        int64   `db:"created_by" json:"created_by"`
	UpdatedBy        int64   `db:"updated_by" json:"updated_by"`
}

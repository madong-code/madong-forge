package models

// MCPConnector is one row of ai_mcp_connector.
type MCPConnector struct {
	ID            int64   `db:"id" json:"id,string"`
	TenantID      int64   `db:"tenant_id" json:"tenant_id,string"`
	UserType      string  `db:"user_type" json:"user_type"`
	UserID        int64   `db:"user_id" json:"user_id,string"`
	VisitorID     string  `db:"visitor_id" json:"visitor_id"`
	Name          string  `db:"name" json:"name"`
	URL           string  `db:"url" json:"url"`
	Transport     string  `db:"transport" json:"transport"`
	HeadersJSON   *string `db:"headers_json" json:"headers_json"`
	Status        int64   `db:"status" json:"status"`
	ToolCount     int64   `db:"tool_count" json:"tool_count"`
	ToolsJSON     *string `db:"tools_json" json:"tools_json"`
	LastError     string  `db:"last_error" json:"last_error"`
	LastCheckedAt *int64  `db:"last_checked_at" json:"last_checked_at"`
	CreatedAt     *int64  `db:"created_at" json:"created_at"`
	UpdatedAt     *int64  `db:"updated_at" json:"updated_at"`
	DeletedAt     *int64  `db:"deleted_at" json:"deleted_at"`
	CreatedBy     int64   `db:"created_by" json:"created_by"`
	UpdatedBy     int64   `db:"updated_by" json:"updated_by"`
}

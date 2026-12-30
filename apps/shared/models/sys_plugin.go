package models

// Plugin is one row of sys_plugin.
type Plugin struct {
	ID          int64      `db:"id" json:"id"`
	Title       string     `db:"title" json:"title"`
	Icon        *string    `db:"icon" json:"icon"`
	Key         string     `db:"key" json:"key"`
	Desc        *string    `db:"desc" json:"desc"`
	Status      int64      `db:"status" json:"status"`
	Author      *string    `db:"author" json:"author"`
	Version     string     `db:"version" json:"version"`
	Type        string     `db:"type" json:"type"`
	Cover       *string    `db:"cover" json:"cover"`
	Variables   *string    `db:"variables" json:"variables"`
	SupportApp  string     `db:"support_app" json:"support_app"`
	InstalledAt *Timestamp `db:"installed_at" json:"installed_at"`
	CreatedAt   *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt   *Timestamp `db:"updated_at" json:"updated_at"`
}

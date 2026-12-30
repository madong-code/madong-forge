package models

// Menu is one row of sys_menu.
type Menu struct {
	ID        int64      `db:"id" json:"id"`
	Pid       int64      `db:"pid" json:"pid"`
	Title     string     `db:"title" json:"title"`
	App       string     `db:"app" json:"app"`
	Source    string     `db:"source" json:"source"`
	Code      *string    `db:"code" json:"code"`
	Level     *string    `db:"level" json:"level"`
	Type      int64      `db:"type" json:"type"`
	Sort      int64      `db:"sort" json:"sort"`
	Path      *string    `db:"path" json:"path"`
	Component *string    `db:"component" json:"component"`
	Redirect  *string    `db:"redirect" json:"redirect"`
	Icon      *string    `db:"icon" json:"icon"`
	IsShow    int64      `db:"is_show" json:"is_show"`
	IsTab     int64      `db:"is_tab" json:"is_tab"`
	IsLink    int64      `db:"is_link" json:"is_link"`
	LinkURL   *string    `db:"link_url" json:"link_url"`
	Enabled   int64      `db:"enabled" json:"enabled"`
	OpenType  int64      `db:"open_type" json:"open_type"`
	IsCache   int64      `db:"is_cache" json:"is_cache"`
	IsSync    int64      `db:"is_sync" json:"is_sync"`
	IsAffix   int64      `db:"is_affix" json:"is_affix"`
	IsGlobal  int64      `db:"is_global" json:"is_global"`
	Variable  *string    `db:"variable" json:"variable"`
	CreatedAt *Timestamp `db:"created_at" json:"created_at"`
	CreatedBy *int64     `db:"created_by" json:"created_by"`
	UpdatedAt *Timestamp `db:"updated_at" json:"updated_at"`
	UpdatedBy *int64     `db:"updated_by" json:"updated_by"`
	DeletedAt *Timestamp `db:"deleted_at" json:"deleted_at"`
	Methods   string     `db:"methods" json:"methods"`
	IsFrame   *int64     `db:"is_frame" json:"is_frame"`
}

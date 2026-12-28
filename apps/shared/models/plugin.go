// Plugin-domain row structs: sys_plugin (the market/develop registry) and
// sys_plugin_log (the upgrade audit trail). Column shapes mirror the PHP
// Plugin and PluginLog models; IDs ride the envelope boundary as strings.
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

// PluginLog is one row of sys_plugin_log.
type PluginLog struct {
	ID                 int64      `db:"id" json:"id"`
	Action             string     `db:"action" json:"action"`
	Key                string     `db:"key" json:"key"`
	PreUpgradeVersion  *string    `db:"pre_upgrade_version" json:"pre_upgrade_version"`
	PostUpgradeVersion *string    `db:"post_upgrade_version" json:"post_upgrade_version"`
	CreatedAt          *Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt          *Timestamp `db:"updated_at" json:"updated_at"`
}

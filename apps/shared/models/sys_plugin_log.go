package models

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

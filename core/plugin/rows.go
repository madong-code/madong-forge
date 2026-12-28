package plugin

// Minimal row structs for the sys_plugin, sys_menu and sys_config tables that
// the plugin engine reads directly. Keeping them inside core/plugin avoids an
// infrastructure -> application dependency on apps/admin/models.
type sysPluginRow struct {
	ID     int64  `db:"id"`
	Key    string `db:"key"`
	Title  string `db:"title"`
	Status int64  `db:"status"`
}

type sysMenuRow struct {
	ID   int64   `db:"id"`
	Code *string `db:"code"`
	Type int64   `db:"type"`
}

type sysConfigRow struct {
	ID      int64   `db:"id"`
	Code    string  `db:"code"`
	Content *string `db:"content"`
}

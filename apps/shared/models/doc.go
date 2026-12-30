// System-domain row structs for the auth and RBAC queries. Each struct maps
// its columns with `db` tags so db.Table(...).Get[T] scans them directly; the
// JSON shape handlers emit is built separately in the actions layer, matching
// the PHP models' appends and casts.

package models

// Plugin-domain row structs: sys_plugin and sys_plugin_log.

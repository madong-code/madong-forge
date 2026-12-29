package admin

import (
	"embed"
	"encoding/json"
	"madong/core/foundation/routeinfo"
)

//go:embed routes_meta.json
var hostRouteMeta embed.FS

// init publishes the permission-guarded host routes to the interface catalog.
// routes_meta.json is generated from routes.go (see scripts/gen_routes_meta.go),
// so adding a #[Permission]-equivalent middleware in routes.go requires
// regenerating the metadata to make the endpoint discoverable in the picker.
func init() {
	raw, err := hostRouteMeta.ReadFile("routes_meta.json")
	if err != nil {
		return
	}
	var entries []routeinfo.Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return
	}
	routeinfo.Register(entries...)
}

// Package install is the madong setup wizard. Its UI is the shared madong
// install frontend served as a static SPA from public/install, while its JSON
// and SSE endpoints live under /adminapi/install/*.
package install

import (
	"embed"
	laravel "go.laravel.com"
	corelang "madong/core/lang"
)

//go:embed lang
var installLang embed.FS

// Installer implements laravel.Package.
type Installer struct{}

// New returns the install package for bootstrap.Options().Packages.
func New() laravel.Package { return Installer{} }

// Register mounts the install endpoints, shared frontend static routes and
// application translations.
func (Installer) Register(app *laravel.Registrar) error {
	app.API(API)
	app.Web(Web)
	_ = corelang.RegisterAppTranslations("install", installLang)

	return nil
}

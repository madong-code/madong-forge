// Package shared holds the building blocks common to every madong application:
// row models, enums, middleware, static SPA helpers, current-user accessors and
// shared translations. Application-specific code belongs in apps/<app>/.
package shared

import (
	"embed"
	corelang "madong/core/lang"
)

//go:embed lang
var sharedLang embed.FS

// RegisterTranslations mounts the shared app.<shared>.* translation bundles.
func RegisterTranslations() {
	_ = corelang.RegisterAppTranslations("shared", sharedLang)
}

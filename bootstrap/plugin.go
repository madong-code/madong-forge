package bootstrap

import (
	"madong/apps/commands"
	"madong/apps/shared/enum"
	"madong/apps/shared/morph"
	"madong/config"
	"madong/core/lang"
	"madong/core/plugin"
)

// ApplyPluginExtensions mounts compile-time plugin registrations (routes,
// commands, enums, translations, morph maps) collected from
// plugin/<key>/register.go. Plugin routes are mounted by apps/admin before its
// catch-all route; plugin commands are registered into the command center's
// CLI and in-process target registries; plugin morph maps extend the built-in
// config/review.json polymorphic registry.
func ApplyPluginExtensions() {
	ext := plugin.Collected()

	morph.Configure(config.Get().Review)
	morph.Register(ext.Morphs...)

	for _, e := range ext.Enums {
		enum.Register(e.Code, e.Options)
		for _, alias := range e.Aliases {
			enum.RegisterAlias(alias, e.Code)
		}
	}
	for _, t := range ext.Translations {
		lang.RegisterPluginTranslation(t.PluginKey, t.Locale, t.File, t.Data)
	}
	for _, c := range ext.Commands {
		commands.RegisterPlugin(c)
	}
}

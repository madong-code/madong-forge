// Package enum is the typed enum registry of the madong application. It
// exposes first-class typed definitions generated from the PHP reference
// enums plus the compatibility catalog used by /system/dict/options/by-type
// and plugin-provided compile-time registrations.
package enum

import (
	coreenums "madong/core/foundation/enums"
	"sort"
	"sync"
)

// Option and Definition re-export the catalog shapes.
type Option = coreenums.Option
type Definition = coreenums.Definition

var (
	mu      sync.RWMutex
	extra   = map[string][]Option{}
	aliases = map[string]string{
		"sys_enabled_status": "common.EnabledStatus",
		"sys_yes_no":         "common.YesNoStatus",
		"sys_locked_status":  "system.LockedStatus",
	}
)

// Register attaches options for a plugin-provided enum code.
func Register(code string, options []Option) {
	mu.Lock()
	defer mu.Unlock()
	extra[code] = options
}

// RegisterAlias maps a legacy dict_type code onto a registered enum code.
func RegisterAlias(alias, code string) {
	mu.Lock()
	defer mu.Unlock()
	aliases[alias] = code
}

// ResolveAlias returns the canonical enum code for a legacy alias.
func ResolveAlias(code string) string {
	mu.RLock()
	defer mu.RUnlock()
	if canonical, ok := aliases[code]; ok {
		return canonical
	}
	return code
}

// Lookup returns the options for code, including registered plugin enums.
func Lookup(code string) []Option {
	canonical := ResolveAlias(code)
	mu.RLock()
	pluginOptions := extra[canonical]
	mu.RUnlock()
	if len(pluginOptions) > 0 {
		return pluginOptions
	}
	return coreenums.Lookup(canonical)
}

// All returns the catalog definitions plus plugin-registered enum definitions.
func All() []Definition {
	defs := coreenums.All()
	mu.RLock()
	codes := make([]string, 0, len(extra))
	for code := range extra {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		opts := extra[code]
		defs = append(defs, Definition{
			Name: code, Code: code, Category: "plugin",
			CategoryLabel: "插件枚举", Options: opts, Count: len(opts),
		})
	}
	mu.RUnlock()
	sort.Slice(defs, func(i, j int) bool { return defs[i].Code < defs[j].Code })
	return defs
}

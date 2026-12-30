// Package morph is the Go counterpart of PHP's config/morph_map.php,
// config/review.php, MorphMapBootstrap and ReviewFieldMapper: a central
// registry mapping reviewable_type aliases to physical tables, display labels
// and title/content/applicant field mappings. Built-in entries come from
// config/review.json; plugins append entries via core/plugin.RegisterMorphMaps.
package morph

import (
	"context"
	"encoding/json"
	"fmt"
	"madong/config"
	coreplugin "madong/core/plugin"
	"sort"
	"strings"
	"sync"
)

var (
	mu      sync.RWMutex
	current config.ReviewConfig
	entries = map[string]coreplugin.MorphRegistration{}
)

// Reset clears the registry (intended for tests).
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	current = config.ReviewConfig{}
	entries = map[string]coreplugin.MorphRegistration{}
}

// Configure loads the built-in morph map and review type definitions from
// config/review.json (including config.local.json / env overrides).
func Configure(cfg config.ReviewConfig) {
	mu.Lock()
	defer mu.Unlock()
	current = cfg
	entries = map[string]coreplugin.MorphRegistration{}

	for alias, table := range cfg.MorphMap {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		entries[alias] = coreplugin.MorphRegistration{
			Alias: alias, Table: strings.TrimSpace(table), Label: alias,
		}
	}
	for key, typ := range cfg.Types {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		reg := entries[key]
		reg.Alias = key
		if typ.Name != "" {
			reg.Label = typ.Name
		}
		if typ.Table != "" {
			reg.Table = typ.Table
		}
		reg.AutoSubmit = typ.AutoSubmit
		if len(typ.FieldMappings) > 0 {
			reg.FieldMappings = convertMappings(typ.FieldMappings)
		}
		entries[key] = reg
	}
}

// Register merges plugin-declared polymorphic mappings on top of the built-in
// config. Plugin values override built-in ones for the same alias.
func Register(regs ...coreplugin.MorphRegistration) {
	mu.Lock()
	defer mu.Unlock()
	for _, r := range regs {
		alias := strings.TrimSpace(r.Alias)
		if alias == "" {
			continue
		}
		cur := entries[alias]
		cur.Alias = alias
		if r.PluginKey != "" {
			cur.PluginKey = r.PluginKey
		}
		if strings.TrimSpace(r.Table) != "" {
			cur.Table = strings.TrimSpace(r.Table)
		}
		if strings.TrimSpace(r.Label) != "" {
			cur.Label = strings.TrimSpace(r.Label)
		}
		if cur.Label == "" {
			cur.Label = alias
		}
		if r.AutoSubmit {
			cur.AutoSubmit = true
		}
		if len(r.FieldMappings) > 0 {
			if cur.FieldMappings == nil {
				cur.FieldMappings = map[string]coreplugin.MorphFieldMapping{}
			}
			for field, mapping := range r.FieldMappings {
				cur.FieldMappings[field] = mapping
			}
		}
		entries[alias] = cur
	}
}

// All returns a sorted snapshot of registered aliases.
func All() []coreplugin.MorphRegistration {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]coreplugin.MorphRegistration, 0, len(entries))
	for _, reg := range entries {
		out = append(out, reg)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Alias < out[j].Alias })
	return out
}

// ByAlias resolves one reviewable_type alias.
func ByAlias(alias string) (coreplugin.MorphRegistration, bool) {
	mu.RLock()
	defer mu.RUnlock()
	reg, ok := entries[strings.TrimSpace(alias)]
	return reg, ok
}

// TableOf returns the physical table bound to alias.
func TableOf(alias string) (string, bool) {
	reg, ok := ByAlias(alias)
	if !ok || reg.Table == "" {
		return "", false
	}
	return reg.Table, true
}

// AliasOfTable returns the alias bound to a physical table.
func AliasOfTable(table string) (string, bool) {
	mu.RLock()
	defer mu.RUnlock()
	for alias, reg := range entries {
		if reg.Table != "" && strings.EqualFold(reg.Table, strings.TrimSpace(table)) {
			return alias, true
		}
	}
	return "", false
}

// LabelOf returns the display name of alias, falling back to the alias itself.
func LabelOf(alias string) string {
	reg, ok := ByAlias(alias)
	if ok && reg.Label != "" {
		return reg.Label
	}
	return alias
}

// DefaultFieldMapping returns the global default mapping for a display field.
func DefaultFieldMapping(field string) (coreplugin.MorphFieldMapping, bool) {
	mu.RLock()
	defer mu.RUnlock()
	m, ok := current.DefaultFieldMappings[field]
	if !ok {
		return coreplugin.MorphFieldMapping{}, false
	}
	return coreplugin.MorphFieldMapping{
		Type: m.Type, Source: m.Source, Attribute: m.Attribute, Fallback: m.Fallback,
	}, true
}

// FieldMapping returns the type-specific mapping for field, falling back to the
// global default mapping.
func FieldMapping(alias, field string) (coreplugin.MorphFieldMapping, bool) {
	reg, ok := ByAlias(alias)
	if ok {
		if m, found := reg.FieldMappings[field]; found {
			return m, true
		}
	}
	return DefaultFieldMapping(field)
}

// ResolveField computes title/content/applicant for a review row. The strategy
// mirrors ReviewFieldMapper: type-specific mapping > global default > fallback.
// row is the resolved polymorphic target row (or extra_data when no target).
func ResolveField(ctx context.Context, alias, field string, row map[string]any) string {
	mapping, ok := FieldMapping(alias, field)
	if !ok {
		mapping = coreplugin.MorphFieldMapping{Type: "attribute", Source: field, Fallback: "未知"}
	}
	if mapping.Resolve != nil && row != nil {
		if v := strings.TrimSpace(mapping.Resolve(ctx, row)); v != "" {
			return v
		}
	}
	if row != nil {
		switch strings.ToLower(mapping.Type) {
		case "relation":
			if nested, ok := row[mapping.Source].(map[string]any); ok && mapping.Attribute != "" {
				if v := strings.TrimSpace(Value(nested[mapping.Attribute])); v != "" {
					return v
				}
			}
		case "callback", "attribute":
			if v := strings.TrimSpace(Value(row[mapping.Source])); v != "" {
				return v
			}
		}
		// Fall back to the global default mapping's source when the type-specific
		// column is absent from the target row.
		if def, found := DefaultFieldMapping(field); found && def.Source != mapping.Source {
			if v := strings.TrimSpace(Value(row[def.Source])); v != "" {
				return v
			}
		}
	}
	fallback := mapping.Fallback
	if fallback == "" {
		if def, ok := DefaultFieldMapping(field); ok && def.Fallback != "" {
			fallback = def.Fallback
		}
	}
	if fallback == "" {
		fallback = "未知"
	}
	return fallback
}

// Value renders a database/extra_data value as trimmed text.
func Value(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case json.RawMessage:
		var anyVal any
		if json.Unmarshal(v, &anyVal) == nil {
			return Value(anyVal)
		}
		return strings.TrimSpace(string(v))
	case map[string]any, []any:
		raw, _ := json.Marshal(v)
		return string(raw)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func convertMappings(src map[string]config.ReviewFieldMapping) map[string]coreplugin.MorphFieldMapping {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]coreplugin.MorphFieldMapping, len(src))
	for field, m := range src {
		out[field] = coreplugin.MorphFieldMapping{
			Type: m.Type, Source: m.Source, Attribute: m.Attribute, Fallback: m.Fallback,
		}
	}
	return out
}

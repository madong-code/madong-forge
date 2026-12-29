package ai

import (
	"testing"

	coremcp "madong/core/mcp"
	aicfg "madong/plugin/ai/internal/config"
	svctool "madong/plugin/ai/internal/service/tool"
	_ "madong/plugin/madong_demo"
)

func TestDeclaredMCPToolsAreExposedToAI(t *testing.T) {
	aicfg.FlushMCPPolicy()
	allowed := aicfg.MCPAllowedNames()
	wanted := map[string]bool{
		"demo_notes_count": false,
		"config_read":      false,
		"tool_catalog":     false,
	}
	for _, name := range allowed {
		if _, ok := wanted[name]; ok {
			wanted[name] = true
		}
	}
	for name, ok := range wanted {
		if !ok {
			t.Errorf("config/ai did not declare %s; allow = %v", name, allowed)
		}
	}

	found := false
	for _, entry := range coremcp.Catalog() {
		if entry.Name == "demo_notes_count" && entry.Source == "plugin:madong_demo" {
			found = true
		}
	}
	if !found {
		t.Fatal("demo_notes_count not registered in core/mcp")
	}

	defs := svctool.DeclaredMCPDefinitions()
	def, ok := defs["mcp:demo_notes_count"]
	if !ok {
		t.Fatalf("declared MCP tool missing from AI definitions: %v", defs)
	}
	if def.Str("source", "") != "mcp" || def.Str("mcp_source", "") != "plugin:madong_demo" {
		t.Fatalf("unexpected MCP definition: %+v", def)
	}
	if def.Str("description", "") == "" || def.Schema() == nil {
		t.Fatalf("missing catalog metadata: %+v", def)
	}
	if _, ok := defs["mcp:cache_clear"]; ok {
		t.Fatal("undeclared MCP tool must not be exposed to AI")
	}
}

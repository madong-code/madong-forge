// Package metadata holds permission and metadata collection commands, matching
// PHP's app/command/metadata group.
package metadata

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"madong/apps/commands/internal/cmdutil"
	"madong/apps/commands/registry"
)

func init() {
	registry.Register(registry.Entry{Source: "framework", CLI: &PermissionCollectCommand{}})
	registry.Register(registry.Entry{Source: "framework", Target: "madong:permission:collect", Handler: func(_ context.Context, _ []string) (string, error) {
		return collectPermissions("")
	}})
}

type contractRoute struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	Permission string `json:"permission"`
	Anon       bool   `json:"anon"`
}

// PermissionCollectCommand derives the sorted permission code catalog from
// the 315-route PHP contract and writes database/seeders/data/permissions.json.
type PermissionCollectCommand struct {
	Out string
}

func (c *PermissionCollectCommand) Name() string { return "madong:permission:collect" }
func (c *PermissionCollectCommand) Description() string {
	return "Collect permission codes from the route contract"
}
func (c *PermissionCollectCommand) Flags(f *flag.FlagSet) {
	f.StringVar(&c.Out, "out", "", "Output JSON path (default database/seeders/data/permissions.json)")
}

func (c *PermissionCollectCommand) Run(ctx context.Context, out *console.Console) error {
	summary, err := collectPermissions(c.Out)
	if err != nil {
		return err
	}
	out.Success(summary)
	return nil
}

func collectPermissions(outPath string) (string, error) {
	raw, err := os.ReadFile(filepath.Join("tests", "fixtures", "golden", "route_contract.json"))
	if err != nil {
		return "", err
	}
	var routes []contractRoute
	if err := json.Unmarshal(raw, &routes); err != nil {
		return "", err
	}

	seen := map[string]bool{}
	codes := []string{}
	for _, route := range routes {
		code := strings.TrimSpace(route.Permission)
		if code == "" || route.Anon || strings.Contains(code, "Controller") || !strings.Contains(code, ":") {
			continue
		}
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)

	if outPath == "" {
		outPath = filepath.Join("database", "seeders", "data", "permissions.json")
	}
	buf, err := json.MarshalIndent(codes, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	if err := cmdutil.WriteFile(outPath, string(buf)+"\n"); err != nil {
		return "", err
	}
	return fmt.Sprintf("collected %d permission codes -> %s", len(codes), outPath), nil
}

var _ laravel.Command = (*PermissionCollectCommand)(nil)

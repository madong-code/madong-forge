// Package make holds scaffolding commands, matching PHP's app/command/make group.
package make

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"madong/apps/commands/internal/cmdutil"
	"madong/apps/commands/registry"
)

func init() {
	for _, kind := range []string{"controller", "service", "model", "enum"} {
		registry.Register(registry.Entry{Source: "framework", CLI: &MakeCommand{Kind: kind}})
	}
}

// MakeCommand scaffolds a new Go file in the matching four-layer directory.
type MakeCommand struct {
	Kind string
}

func (c *MakeCommand) Name() string        { return "make:" + c.Kind }
func (c *MakeCommand) Description() string { return "Scaffold a " + c.Kind + " file" }
func (c *MakeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "NAME", Description: "Resource name (snake_case)", Required: true}}
}

func (c *MakeCommand) Run(ctx context.Context, out *console.Console) error {
	if len(out.Args) == 0 {
		return errors.New("缺少名称 NAME")
	}
	name := strings.ToLower(strings.ReplaceAll(out.Args[0], "-", "_"))
	if name == "" || strings.ContainsAny(name, `/\`) {
		return errors.New("无效的名称")
	}

	var dir, pkg, file, content string
	switch c.Kind {
	case "controller":
		dir = filepath.Join("handlers", name)
		pkg = filepath.Base(dir)
		file = name + ".go"
		content = fmt.Sprintf("package %s\n\nimport (\n\t\"go.laravel.com/web\"\n\n\t\"madong/core/foundation/envelope\"\n)\n\n// Index serves GET /%s.\nfunc Index(r *web.Request) *web.Response {\n\treturn envelope.SuccessMsg(\"ok\", []any{})\n}\n", pkg, name)
	case "service":
		dir = filepath.Join("services", name)
		pkg = filepath.Base(dir)
		file = name + ".go"
		content = fmt.Sprintf("package %s\n\nimport \"context\"\n\n// List returns the %s collection.\nfunc List(ctx context.Context) ([]any, error) {\n\treturn []any{}, nil\n}\n", pkg, name)
	case "model":
		dir = "models"
		pkg = "models"
		file = name + ".go"
		typeName := toCamel(name)
		content = fmt.Sprintf("package %s\n\n// %s is one row of %s.\ntype %s struct {\n\tID int64 `db:\"id\" json:\"id\"`\n}\n", pkg, typeName, name, typeName)
	case "enum":
		dir = filepath.Join("apps", "shared", "enum", "common")
		pkg = "common"
		file = name + ".go"
		typeName := toCamel(name)
		content = fmt.Sprintf("package %s\n\n// %s is a typed enum backed by int64.\ntype %s int64\n\nconst (\n\t%sDisabled %s = 0\n\t%sEnabled  %s = 1\n)\n", pkg, typeName, typeName, typeName, typeName, typeName, typeName)
	default:
		return fmt.Errorf("unknown make kind: %s", c.Kind)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, file)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%s 已存在", target)
	}
	if err := cmdutil.WriteFile(target, content); err != nil {
		return err
	}
	out.Successf("created %s", target)
	return nil
}

func toCamel(name string) string {
	parts := strings.Split(name, "_")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

var _ laravel.Command = (*MakeCommand)(nil)

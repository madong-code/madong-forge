// Package maintenance holds JWT, cache and translation maintenance commands.
package maintenance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"madong/apps/commands/internal/cmdutil"
	"madong/apps/commands/registry"
	"madong/lang"
)

func init() {
	for _, c := range []laravel.Command{
		&JWTSecretCommand{},
		&LangCheckCommand{},
	} {
		registry.Register(registry.Entry{Source: "framework", CLI: c})
	}

	registry.Register(registry.Entry{Source: "framework", Target: "madong:lang:check", Handler: func(_ context.Context, _ []string) (string, error) {
		return checkLangBundles()
	}})
	registry.Register(registry.Entry{Source: "framework", Target: "cache:clear", Handler: func(ctx context.Context, _ []string) (string, error) {
		return clearCaches(ctx)
	}})
}

type JWTSecretCommand struct {
	Rotate bool
	Print  bool
}

func (c *JWTSecretCommand) Name() string        { return "jwt:secret" }
func (c *JWTSecretCommand) Description() string { return "Generate or rotate the JWT_SECRET in .env" }
func (c *JWTSecretCommand) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.Rotate, "rotate", false, "Replace an existing JWT_SECRET")
	f.BoolVar(&c.Print, "print", false, "Print the secret without modifying .env")
}

func (c *JWTSecretCommand) Run(ctx context.Context, out *console.Console) error {
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return err
	}
	secret := hex.EncodeToString(secretBytes)
	if c.Print {
		out.Line(secret)
		return nil
	}

	raw, err := os.ReadFile(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(line, "JWT_SECRET=") {
			if !c.Rotate && strings.TrimSpace(strings.TrimPrefix(line, "JWT_SECRET=")) != "" {
				return errors.New("JWT_SECRET 已存在；使用 --rotate 轮换")
			}
			lines[i] = "JWT_SECRET=" + secret
			found = true
		}
	}
	if !found {
		lines = append(lines, "JWT_SECRET="+secret)
	}
	if err := cmdutil.WriteFile(".env", strings.Join(lines, "\n")+"\n"); err != nil {
		return err
	}
	out.Success("JWT_SECRET updated in .env")
	return nil
}

type CacheClearCommand struct{}

func (c *CacheClearCommand) Name() string { return "cache:clear" }
func (c *CacheClearCommand) Description() string {
	return "Clear menu, permission, rule and dictionary caches"
}
func (c *CacheClearCommand) Run(ctx context.Context, out *console.Console) error {
	summary, err := clearCaches(ctx)
	if err != nil {
		return err
	}
	out.Success(summary)
	return nil
}

func clearCaches(ctx context.Context) (string, error) {
	keys := []string{
		"menu_tree", "menu_list", "rule_catalog", "permissions",
		"sys_menu", "sys_rule", "sys_dict", "dict_options",
	}
	var ids []int64
	if rows, err := db.Table("sys_admin").Pluck[int64](ctx, "id"); err == nil {
		ids = rows
	}
	for _, id := range ids {
		keys = append(keys, "admin_user_"+fmt.Sprint(id), "perm_codes_"+fmt.Sprint(id))
	}
	for _, key := range keys {
		_ = cache.Forget(ctx, key)
	}
	return fmt.Sprintf("cleared %d cache keys", len(keys)), nil
}

type LangCheckCommand struct{}

func (c *LangCheckCommand) Name() string { return "madong:lang:check" }
func (c *LangCheckCommand) Description() string {
	return "Validate embedded framework translation bundles"
}
func (c *LangCheckCommand) Run(ctx context.Context, out *console.Console) error {
	summary, err := checkLangBundles()
	if err != nil {
		return err
	}
	out.Success(summary)
	return nil
}

func checkLangBundles() (string, error) {
	locales := lang.Locales()
	files := 0
	keys := 0
	for _, locale := range locales {
		for _, file := range lang.Files(locale) {
			bundle, err := lang.Bundle(locale, file)
			if err != nil {
				return "", fmt.Errorf("%s/%s: %w", locale, file, err)
			}
			files++
			keys += len(bundle)
		}
	}
	return fmt.Sprintf("checked %d locales, %d files, %d top-level keys", len(locales), files, keys), nil
}

var (
	_ laravel.Command = (*JWTSecretCommand)(nil)
	_ laravel.Command = (*CacheClearCommand)(nil)
	_ laravel.Command = (*LangCheckCommand)(nil)
)

// Package ai is the Go port of the madong AI assistant plugin.
// install.go mirrors PHP plugin/ai/Install.php through core/plugin InstallHooks.
package ai

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"madong/core/foundation/sse"
	coreplugin "madong/core/plugin"
)

const (
	aiPluginKey      = "ai"
	secretKeyEnvName = "AI_SECRET_KEY"
)

func init() {
	coreplugin.RegisterInstallHooks(coreplugin.InstallHooks{
		PluginKey: aiPluginKey,

		BeforeInstall: func(_ context.Context, p coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			if err := ensureSecretKey(p); err != nil {
				return send(sse.Warning("AI_SECRET_KEY 生成失败: "+err.Error(), nil, "", nil, nil))
			}
			return send(sse.Progress("ai: beforeInstall", 45, nil, "", nil, nil))
		},
		InstallMenus: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) (int, error) {
			count, err := coreplugin.DefaultInstallMenus(ctx, p, key, send)
			if err == nil {
				err = send(sse.Progress("ai: 菜单注入完成", 62, map[string]any{"count": count}, "", nil, nil))
			}
			return count, err
		},
		InstallTemplates: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) ([]coreplugin.TemplateResult, error) {
			results, err := coreplugin.DefaultInstallTemplates(ctx, p, key, send)
			if err != nil {
				return results, err
			}
			return deployStandaloneTemplates(p, key, results)
		},
		AfterInstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("ai: afterInstall", 96, nil, "", nil, nil))
		},
		BeforeUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("ai: beforeUninstall", 15, nil, "", nil, nil))
		},
		UninstallMenus: func(ctx context.Context, key string, send coreplugin.Sender) (int64, error) {
			return coreplugin.DefaultUninstallMenus(ctx, key, send)
		},
		UninstallTemplates: func(ctx context.Context, p coreplugin.Paths, key string, send coreplugin.Sender) error {
			if err := coreplugin.DefaultUninstallTemplates(ctx, p, key, send); err != nil {
				return err
			}
			return removeStandaloneTemplates(p, key)
		},
		AfterUninstall: func(_ context.Context, _ coreplugin.Paths, _, _ string, send coreplugin.Sender) error {
			return send(sse.Progress("ai: afterUninstall", 92, nil, "", nil, nil))
		},
	})
}

// ensureSecretKey writes AI_SECRET_KEY into backend/.env once, idempotently.
func ensureSecretKey(p coreplugin.Paths) error {
	envFile := filepath.Join(p.Base, ".env")
	content, err := os.ReadFile(envFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(content)
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), secretKeyEnvName+"=") {
			value := strings.TrimSpace(strings.SplitN(strings.TrimSpace(line), "=", 2)[1])
			if value != "" {
				_ = os.Setenv(secretKeyEnvName, value)
				return nil
			}
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	secret := base64.StdEncoding.EncodeToString(key)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += secretKeyEnvName + "=" + secret + "\n"
	if err := os.WriteFile(envFile, []byte(text), 0o644); err != nil {
		return err
	}
	return os.Setenv(secretKeyEnvName, secret)
}

func standaloneEndpoints(targets map[string]string) []string {
	endpoints := make([]string, 0, len(targets))
	for endpoint := range targets {
		endpoints = append(endpoints, endpoint)
	}
	sort.Strings(endpoints)
	return endpoints
}

func deployStandaloneTemplates(p coreplugin.Paths, key string, results []coreplugin.TemplateResult) ([]coreplugin.TemplateResult, error) {
	manifest, err := coreplugin.LoadManifest(p, key)
	if err != nil {
		return results, err
	}
	targets := manifest.StandaloneTargets()
	for _, endpoint := range standaloneEndpoints(targets) {
		source := p.TemplateSourceDir(key, endpoint, manifest)
		if info, err := os.Stat(source); err != nil || !info.IsDir() {
			continue
		}
		target := filepath.Join(p.Project, filepath.FromSlash(targets[endpoint]))
		if _, err := os.Stat(target); err == nil {
			_ = p.EnsureDirs()
			trash := filepath.Join(p.TrashDir(), fmt.Sprintf("%s_%s", key, endpoint))
			if err := os.Rename(target, trash); err != nil {
				if err := copyStandaloneDir(target, trash); err != nil {
					return results, err
				}
				if err := os.RemoveAll(target); err != nil {
					return results, err
				}
			}
		}
		if err := copyStandaloneDir(source, target); err != nil {
			return results, err
		}
		results = append(results, coreplugin.TemplateResult{Endpoint: endpoint, Target: target, Copied: true})
	}
	return results, nil
}

func removeStandaloneTemplates(p coreplugin.Paths, key string) error {
	manifest, err := coreplugin.LoadManifest(p, key)
	if err != nil {
		return err
	}
	targets := manifest.StandaloneTargets()
	for _, endpoint := range standaloneEndpoints(targets) {
		target := filepath.Join(p.Project, filepath.FromSlash(targets[endpoint]))
		if _, err := os.Stat(target); err != nil {
			continue
		}
		_ = p.EnsureDirs()
		backup := filepath.Join(p.BackupDir(), endpoint)
		if err := os.Rename(target, backup); err == nil {
			continue
		}
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	return nil
}

func copyStandaloneDir(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dest, raw, 0o644)
	})
}

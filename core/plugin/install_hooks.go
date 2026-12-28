package plugin

import (
	"context"
	"sync"
)

// InstallHooks mirrors PHP plugin/{key}/Install.php: a compiled-in plugin can
// override individual install/uninstall steps or add hooks around them without
// replacing the whole engine pipeline. Every field is optional; nil falls back
// to the engine's default implementation.
//
// A plugin registers hooks from its init() via RegisterInstallHooks, typically
// in plugin/<key>/install.go (blank-imported by plugin/<key>/register.go).
type InstallHooks struct {
	PluginKey string

	BeforeInstall   func(ctx context.Context, p Paths, key, version string, send Sender) error
	AfterInstall    func(ctx context.Context, p Paths, key, version string, send Sender) error
	BeforeUninstall func(ctx context.Context, p Paths, key, version string, send Sender) error
	AfterUninstall  func(ctx context.Context, p Paths, key, version string, send Sender) error

	// Optional step overrides. Wrap the Default* helpers to extend rather than
	// replace the engine's behavior (PHP's importPluginMenus/importTemplates).
	InstallMenus       func(ctx context.Context, p Paths, key string, send Sender) (int, error)
	InstallTemplates   func(ctx context.Context, p Paths, key string, send Sender) ([]TemplateResult, error)
	UninstallMenus     func(ctx context.Context, key string, send Sender) (int64, error)
	UninstallTemplates func(ctx context.Context, p Paths, key string, send Sender) error
}

var (
	installHooksMu sync.RWMutex
	installHooks   = map[string]InstallHooks{}
)

// RegisterInstallHooks declares compile-time install/uninstall overrides for a
// plugin key. Later registrations for the same key replace earlier ones.
func RegisterInstallHooks(hooks ...InstallHooks) {
	installHooksMu.Lock()
	defer installHooksMu.Unlock()
	for _, h := range hooks {
		if h.PluginKey != "" {
			installHooks[h.PluginKey] = h
		}
	}
}

// InstallHooksFor returns the registered hooks for one plugin key.
func InstallHooksFor(key string) (InstallHooks, bool) {
	installHooksMu.RLock()
	defer installHooksMu.RUnlock()
	h, ok := installHooks[key]
	return h, ok
}

// ResetInstallHooks clears registrations (intended for tests).
func ResetInstallHooks() {
	installHooksMu.Lock()
	defer installHooksMu.Unlock()
	installHooks = map[string]InstallHooks{}
}

// DefaultInstallMenus runs the engine's standard menu injection.
func DefaultInstallMenus(ctx context.Context, p Paths, key string, _ Sender) (int, error) {
	return InsertPluginMenus(ctx, p, key)
}

// DefaultInstallTemplates runs the engine's standard template deployment.
func DefaultInstallTemplates(_ context.Context, p Paths, key string, _ Sender) ([]TemplateResult, error) {
	return CopyTemplates(p, key)
}

// DefaultUninstallMenus runs the engine's standard menu cleanup.
func DefaultUninstallMenus(ctx context.Context, key string, _ Sender) (int64, error) {
	return ClearPluginMenus(ctx, key)
}

// DefaultUninstallTemplates runs the engine's standard template cleanup.
func DefaultUninstallTemplates(_ context.Context, p Paths, key string, _ Sender) error {
	return DeleteTemplates(p, key)
}

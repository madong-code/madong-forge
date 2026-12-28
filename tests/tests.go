package tests

import (
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"madong/bootstrap"
	"net/url"
	"strings"
	"testing"
)

// IsolatedDB points RefreshDatabase at a separate numbered copy of the test
// database. MySQL DDL implicitly commits the active transaction, so tests that
// execute plugin install/uninstall SQL must not share the default copy used by
// unseeded baseline tests such as TestSingleSeederRunsAlone.
func IsolatedDB(suffix string) laraveltest.Option {
	env := config.ReadTestingEnv(config.Root())
	base := env.String("DATABASE_URL", "")
	if u, err := url.Parse(base); err == nil && u.Path != "" {
		u.Path = strings.TrimSuffix(u.Path, "_test") + "_" + suffix
		base = u.String()
	}
	return laraveltest.Env(map[string]string{"DATABASE_URL": base})
}

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	// RefreshDatabase migrates only; the madong seeders run inside the
	// client's transaction so every test starts from the seeded baseline.
	return NewUnseeded(t, with...).Seed()
}

// NewUnseeded builds the migrated-but-unseeded client, for tests that drive
// the seeders themselves (db:seed <name> semantics).
func NewUnseeded(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}

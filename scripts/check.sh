#!/usr/bin/env bash
# Quality gate for the madong Go backend (apps + 4-layer architecture).
#   bootstrap/ + apps/<app>/routes.go + apps/<app>/routes/, middleware/   entry layer
#   apps/<app>/handlers/<resource>/                  presentation layer
#   apps/<app>/services/ + shared/                   application/domain layer
#   apps/<app>/models/ + database/ + enum/           data & infrastructure layer
set -euo pipefail
cd "$(dirname "$0")/.."

echo "==> gofmt"
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "$unformatted"
  echo "gofmt check failed" >&2
  exit 1
fi

echo "==> plugin imports"
bash scripts/gen_plugin_imports.sh --check

# Plugin packages are distributed separately (ignored by .gitignore); the
# plugin/ Go submodule may contain only go.mod/go.sum in a clean checkout.
PLUGIN_HAS_GO=0
if find plugin -name '*.go' | grep -q .; then
  PLUGIN_HAS_GO=1
fi

echo "==> go vet"
GOWORK=off go vet ./...
if [ "$PLUGIN_HAS_GO" -eq 1 ]; then
  (cd plugin && GOWORK=off go vet ./...)
fi

echo "==> go build"
GOWORK=off go build ./...
if [ "$PLUGIN_HAS_GO" -eq 1 ]; then
  (cd plugin && GOWORK=off go build ./...)
fi

echo "==> go test"
GOWORK=off go test -count=1 ./...
if [ "$PLUGIN_HAS_GO" -eq 1 ]; then
  (cd plugin && GOWORK=off go test -count=1 ./...)
fi

echo "==> dependency boundaries"
fail=0
assert_no_import() {
  local glob="$1" forbidden="$2" desc="$3"
  local hits
  hits="$(grep -rEl "\"$forbidden" $glob --include='*.go' --exclude='*_test.go' 2>/dev/null || true)"
  if [ -n "$hits" ]; then
    echo "BOUNDARY VIOLATION: $desc" >&2
    echo "$hits" >&2
    fail=1
  fi
}

# core/ is framework infrastructure: never depends on application code.
assert_no_import 'core/' 'madong/apps/' 'core must not import apps'
assert_no_import 'core/' 'madong/apps/shared' 'core must not import shared'

assert_no_regex() {
  local glob="$1" pattern="$2" desc="$3"
  local hits
  hits="$(grep -rEl "$pattern" $glob --include='*.go' --exclude='*_test.go' 2>/dev/null || true)"
  if [ -n "$hits" ]; then
    echo "BOUNDARY VIOLATION: $desc" >&2
    echo "$hits" >&2
    fail=1
  fi
}

# services/ is the application/domain layer: never depends on HTTP or handlers.
assert_no_regex 'apps/*/services/' '"madong/apps/[a-z]+/handlers' 'service must not import any handlers'
assert_no_import 'apps/*/services/' 'go.laravel.com/web' 'service must not import web'

# handlers/ is the presentation layer: never talks to the database directly.
assert_no_import 'apps/*/handlers/' 'go.laravel.com/db' 'handlers must not import db'
if grep -rE 'db\.Table\(' apps/*/handlers/ --include='*.go' --exclude='*_test.go' >/dev/null 2>&1; then
  echo "BOUNDARY VIOLATION: handlers must not call db.Table" >&2
  grep -rn 'db\.Table(' apps/*/handlers/ --include='*.go' --exclude='*_test.go' >&2
  fail=1
fi

# shared models/ and enum/ are pure data/building blocks.
assert_no_regex 'apps/shared/models/' '"madong/apps/[a-z]+/handlers' 'model must not import handlers'
assert_no_import 'apps/shared/models/' 'go.laravel.com/web' 'model must not import web'
assert_no_regex 'apps/shared/enum/' '"madong/apps/[a-z]+/handlers' 'enum must not import handlers'

# the command center must not depend on application modules (app/plugin
# commands register into apps/commands instead).
assert_no_import 'apps/commands/' 'madong/apps/admin/' 'commands must not import admin'

# plugin packages follow the same four-layer boundary under internal/.
assert_no_import 'plugin/*/internal/handlers/' 'go.laravel.com/db' 'plugin handlers must not import db'
assert_no_import 'plugin/*/internal/services/' 'go.laravel.com/web' 'plugin services must not import web'

# internal/ is a compiler-enforced plugin boundary: no plugin may import
# another plugin's packages, and host code may not import plugin internals.
while IFS= read -r f; do
  key=$(echo "$f" | cut -d/ -f2)
  while IFS= read -r target; do
    other=$(echo "$target" | sed -E 's#^"madong/plugin/([^/"]+).*$#\1#')
    if [ -n "$other" ] && [ "$other" != "$key" ]; then
      echo "BOUNDARY VIOLATION: plugin $key must not import $target (use core/plugin registrations)" >&2
      fail=1
    fi
  done < <(grep -oE '"madong/plugin/[^"]+"' "$f" 2>/dev/null || true)
done < <(find plugin -name '*.go' -not -name '*_test.go' 2>/dev/null)
if grep -rE '"madong/plugin/[^"]+/internal/' --include='*.go' bootstrap apps core config database >/dev/null 2>&1; then
  echo "BOUNDARY VIOLATION: host code must not import plugin internal packages" >&2
  grep -rnE '"madong/plugin/[^"]+/internal/' --include='*.go' bootstrap apps core config database >&2
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi

echo "==> .gitignore / layout"
for required in go.work plugin/go.mod bootstrap/plugin_imports.go; do
  test -f "$required" || { echo "missing $required" >&2; exit 1; }
done
if grep -qxE '/apps' .gitignore && ! grep -qxE '!/apps/' .gitignore; then
  echo ".gitignore ignores the apps/ source directory" >&2
  exit 1
fi
for ignored in '/storage/plugin/' '/config.local.json'; do
  grep -qxF "$ignored" .gitignore || { echo "missing .gitignore entry: $ignored" >&2; exit 1; }
done
if [ ! -f apps/commands/registry/registry.go ] || ls apps/commands/*_commands.go >/dev/null 2>&1; then
  echo "command center must be grouped under apps/commands/<group> with shared registry in apps/commands/registry" >&2
  exit 1
fi
if [ -d plugins ] || [ -d runtime ] || [ -d resource ] || [ -d app ] || [ -d shared ] || [ -d apps/platform ]; then
  echo "legacy top-level plugins/ runtime/ resource/ app/ shared/ or apps/platform/ must be removed" >&2
  exit 1
fi
if [ ! -d database/migrations ] || [ ! -d database/seeders ] || [ -d apps/admin/database ]; then
  echo "framework database must live in root database/ (only plugins keep database/ inside plugin/<key>/)" >&2
  exit 1
fi
for app in admin api install shared; do
  if [ ! -d "apps/$app/lang" ]; then
    echo "missing application lang directory: apps/$app/lang" >&2
    exit 1
  fi
done
if find plugin -maxdepth 2 -type d -name app 2>/dev/null | grep -q .; then
  echo "legacy plugin app/ directory must be renamed to internal/" >&2
  find plugin -maxdepth 2 -type d -name app >&2
  exit 1
fi
if find apps core plugin -type d \( -name schema -o -name dao -o -name adminapi \) -not -path '*/database/schema' 2>/dev/null | grep -q .; then
  echo "obsolete dao/ schema/ adminapi/ directories must be removed" >&2
  find apps core plugin -type d \( -name schema -o -name dao -o -name adminapi \) -not -path '*/database/schema' >&2
  exit 1
fi

echo "All checks passed."

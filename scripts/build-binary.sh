#!/usr/bin/env bash
# Build a self-contained release binary with all plugin Go code and Vue pages
# discovered under plugin/ baked into madong.exe and public/admin.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORKSPACE="$(dirname "$ROOT")"
TPL_ADMIN="$WORKSPACE/template/admin"

cd "$ROOT"

if ! command -v go >/dev/null 2>&1; then
  TOOLCHAIN="$WORKSPACE/.tools/go/bin"
  if [ -x "$TOOLCHAIN/go" ]; then
    export GOROOT="$WORKSPACE/.tools/go"
    export PATH="$TOOLCHAIN:$PATH"
  fi
fi

if [ ! -d "$TPL_ADMIN" ]; then
  echo "template/admin is required on the build machine to bake plugin pages" >&2
  exit 1
fi

bash scripts/gen_plugin_imports.sh
gofmt -w bootstrap/plugin_imports.go

KEYS=($(sed -n 's/.*MarkBaked(\(.*\)).*/\1/p' bootstrap/plugin_imports.go | tr -d '"' | tr ',' ' '))

mkdir -p "$TPL_ADMIN/src/plugin" "$ROOT/public/admin"

for key in "${KEYS[@]}"; do
  src="$ROOT/plugin/$key/resource/template/admin"
  if [ -d "$src" ]; then
    rm -rf "$TPL_ADMIN/src/plugin/$key"
    cp -R "$src" "$TPL_ADMIN/src/plugin/$key"
  fi
done

pnpm --dir "$TPL_ADMIN" build
rm -rf "$ROOT/public/admin"
cp -R "$TPL_ADMIN/dist" "$ROOT/public/admin"

go build -o madong.exe .

for key in "${KEYS[@]}"; do
  test -f "$ROOT/plugin/$key/config/info.json" || test -f "$ROOT/plugin/$key/config/plugin.json"
  test -d "$ROOT/plugin/$key/resource/database/migrations"
  test -f "$ROOT/plugin/$key/resource/data/menu/admin.json"
  if ! grep -q "../plugin/$key/" "$ROOT/public/admin/js/"*.js; then
    echo "plugin $key Vue pages were not baked into public/admin/js" >&2
    exit 1
  fi
done

echo
echo "release ready in $ROOT:"
echo "  madong.exe, public/, config/, plugin/, storage/plugin/, .env"
echo '  set {"plugin":{"mode":"binary"}} in config.local.json (or MADONG_PLUGIN_MODE=binary'
echo '  in the process environment) on the target host; template/ and Go sources are not required'
echo '  note: place the binary outside any Go module tree so framework config.Root() resolves to its own directory'

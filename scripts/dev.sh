#!/usr/bin/env bash
# Development entrypoint: auto-discover plugin Go packages, then run Air
# so Go/plugin edits rebuild and restart automatically.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

bash scripts/gen_plugin_imports.sh

if ! command -v air >/dev/null 2>&1; then
  echo "air is required for hot reload (go install github.com/air-verse/air@latest)" >&2
  exit 1
fi

exec air -c .air.toml

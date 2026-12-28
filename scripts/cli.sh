#!/usr/bin/env bash
# Development CLI entrypoint: run any command directly from source without
# prebuilding madong.exe. Auto-discovers plugin packages before each run.
# Usage: bash scripts/cli.sh <command> [args...]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if ! command -v go >/dev/null 2>&1 && [ -x "$ROOT/../.tools/go/bin/go" ]; then
  export PATH="$ROOT/../.tools/go/bin:$PATH"
fi

# Keep stdout clean: madong-mcp:serve uses stdin/stdout for JSON-RPC.
bash scripts/gen_plugin_imports.sh >&2
GOWORK=off go run . "$@"

#!/bin/bash
# Project: gitbrag
# Bootstrap script — builds the CLI binary from source.
# This is a CLI tool, not a server, so "running" means building and invoking ./bin/gitbrag.

set -euo pipefail

cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "error: Go is not installed. Install Go 1.26+ from https://go.dev/dl/" >&2
  exit 1
fi

echo "==> go mod tidy"
go mod tidy

echo "==> building ./bin/gitbrag"
mkdir -p bin
go build -o ./bin/gitbrag ./cmd/gitbrag

echo ""
echo "Built ./bin/gitbrag"
echo "Usage: ./bin/gitbrag <paths...>   or   ./bin/gitbrag user <github-handle>"
echo "See README.md for full usage."

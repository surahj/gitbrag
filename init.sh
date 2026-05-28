#!/bin/bash
# Project: gitbrag
# Bootstrap script — builds the CLI binary from source.
# This is a CLI tool, not a server, so "running" means building and invoking ./bin/gitbrag.

set -euo pipefail

cd "$(dirname "$0")"

# 1. Check Go is installed
if ! command -v go >/dev/null 2>&1; then
  echo "error: Go is not installed. Install Go 1.22+ from https://go.dev/dl/" >&2
  exit 1
fi

# 2. Initialize go.mod if missing (first run only)
if [ ! -f go.mod ]; then
  echo "==> go mod init (first-run bootstrap)"
  # TODO: replace <owner> with the actual GitHub org/user when the repo is created
  go mod init github.com/odebodeopeyemi/gitbrag
fi

# 3. Tidy dependencies
echo "==> go mod tidy"
go mod tidy

# 4. Build the binary (only if cmd/gitbrag/main.go exists yet)
if [ -f cmd/gitbrag/main.go ]; then
  echo "==> building ./bin/gitbrag"
  mkdir -p bin
  go build -o ./bin/gitbrag ./cmd/gitbrag
  echo ""
  echo "Built ./bin/gitbrag"
  echo "Usage (v0.1 MVP): ./bin/gitbrag <repo-path>"
else
  echo ""
  echo "No cmd/gitbrag/main.go yet — scaffolding not implemented."
  echo "See features.json (feat-001) for the next step, or run: go test ./... once code exists."
fi

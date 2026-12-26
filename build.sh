#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
[[ "$(uname -sm)" == "Linux x86_64" ]] || { echo "Linux x86_64 build only" >&2; exit 1; }
version=$(git describe --tags --abbrev=0 2>/dev/null || echo dev)
(cd web && npm ci && npm run build)
export CGO_ENABLED=0
go test ./...
output="${1:-vodex}"
mkdir -p "$(dirname "$output")"
go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$version" -o "$output.next" ./cmd/vodex
mv -f "$output.next" "$output"
sha256sum "$output"

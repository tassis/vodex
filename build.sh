#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
[[ "$(uname -sm)" == "Linux x86_64" ]] || { echo "Linux x86_64 build only" >&2; exit 1; }
(cd web && npm ci && npm run build)
export CGO_ENABLED=0
go test ./...
output="${1:-yt-marker}"
mkdir -p "$(dirname "$output")"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$output.next" ./cmd/yt-marker
mv -f "$output.next" "$output"
sha256sum "$output"

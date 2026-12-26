#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
./build.sh release/vodex
install -m 0644 DEPLOY.md release/DEPLOY.md
cd release
chmod 0755 vodex
sha256sum vodex DEPLOY.md > SHA256SUMS
chmod 0644 SHA256SUMS
tar --owner=0 --group=0 --numeric-owner --mtime='@0' \
  --transform='s,^,vodex-linux-amd64/,' -cf - vodex DEPLOY.md SHA256SUMS \
  | gzip -n -6 > vodex-linux-amd64.tar.gz.next
chmod 0644 vodex-linux-amd64.tar.gz.next
mv -f vodex-linux-amd64.tar.gz.next vodex-linux-amd64.tar.gz
sha256sum vodex-linux-amd64.tar.gz

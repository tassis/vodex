#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
./build.sh release/yt-marker
install -m 0644 DEPLOY.md release/DEPLOY.md
cd release
chmod 0755 yt-marker
sha256sum yt-marker DEPLOY.md > SHA256SUMS
chmod 0644 SHA256SUMS
tar --owner=0 --group=0 --numeric-owner --mtime='@0' \
  --transform='s,^,yt-marker-linux-amd64/,' -cf - yt-marker DEPLOY.md SHA256SUMS \
  | gzip -n -6 > yt-marker-linux-amd64.tar.gz.next
chmod 0644 yt-marker-linux-amd64.tar.gz.next
mv -f yt-marker-linux-amd64.tar.gz.next yt-marker-linux-amd64.tar.gz
sha256sum yt-marker-linux-amd64.tar.gz

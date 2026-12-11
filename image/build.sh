#!/usr/bin/env bash
# Builds the Ckiiya Phone appliance disk image (raw + qcow2).
#
#   sudo ./image/build.sh            # needs: mkosi >= 24, docker, go, node, qemu-img
#
# Output: image/build/ckiiya-phone-1.0.0-amd64.qcow2
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$(cd .. && pwd)
VERSION=$(sed -n 's/^ImageVersion=//p' mkosi.conf)

echo "== building web UI and ckiiya-phone $VERSION"
(cd "$ROOT/web" && npm ci --no-audit --no-fund && npm run build)
mkdir -p "$ROOT/control/internal/webui/dist"
cp -r "$ROOT/web/dist/." "$ROOT/control/internal/webui/dist/"
mkdir -p mkosi.extra/usr/local/bin
(cd "$ROOT/control" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags timetzdata -trimpath \
	-ldflags "-s -w -X main.version=$VERSION" -o "$OLDPWD/mkosi.extra/usr/local/bin/ckiiya-phone" ./cmd/ckiiya-phone)
mkdir -p mkosi.extra/usr/local/lib/ckiiya-phone
install -m 0755 "$ROOT/asterisk/supervise.sh" mkosi.extra/usr/local/lib/ckiiya-phone/supervise-asterisk.sh

echo "== compiling Asterisk (debian:bookworm, same as the container)"
# The "dist" stage holds only what "make install" put in /usr and /var/lib/asterisk.
docker build --target dist -o type=local,dest=mkosi.extra "$ROOT/asterisk"

echo "== building the image"
mkosi --force build
cd build
RAW="ckiiya-phone-${VERSION}-amd64.raw"
zstd -dc "ckiiya-phone_${VERSION}.raw.zst" > "$RAW" 2>/dev/null || true
if command -v qemu-img >/dev/null && [ -s "$RAW" ]; then
	qemu-img convert -O qcow2 -c "$RAW" "ckiiya-phone-${VERSION}-amd64.qcow2"
	rm -f "$RAW"
fi
ls -lh

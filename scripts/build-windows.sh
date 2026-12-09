#!/bin/sh
# Builds dist/hy2-browser-windows.zip: hy2host.exe, the (unsigned) .xpi and the installer scripts.
# Usage: scripts/build-windows.sh [amd64|arm64]     (default: amd64)
set -eu

ARCH=${1:-amd64}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/dist"
STAGE="$OUT/hy2-browser-windows"

rm -rf "$STAGE" "$OUT/hy2-browser-windows.zip"
mkdir -p "$STAGE"

echo "==> host (windows/$ARCH)"
(cd "$ROOT/host" && GOOS=windows GOARCH="$ARCH" CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w" -o "$STAGE/hy2host.exe" .)

echo "==> extension (.xpi)"
(cd "$ROOT/extension" && zip -qr -X "$STAGE/hy2-browser.xpi" \
  manifest.json background.html background.js lib popup options)

echo "==> installer scripts"
cp "$ROOT"/installer/windows/install.ps1 "$ROOT"/installer/windows/install.cmd \
   "$ROOT"/installer/windows/uninstall.ps1 "$ROOT"/installer/windows/uninstall.cmd "$STAGE/"

(cd "$OUT" && zip -qr -X hy2-browser-windows.zip hy2-browser-windows)
echo "==> $OUT/hy2-browser-windows.zip"
unzip -l "$OUT/hy2-browser-windows.zip"

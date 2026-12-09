#!/bin/sh
# Registers the hy2host native-messaging host for Firefox (Linux / macOS).
# Usage: scripts/install-host.sh /absolute/path/to/hy2host [extension-id]
set -eu

HOST_BIN=${1:?usage: $0 /absolute/path/to/hy2host [extension-id]}
EXT_ID=${2:-hy2-browser@example.org}

case "$HOST_BIN" in
  /*) ;;
  *) echo "host path must be absolute" >&2; exit 1 ;;
esac
[ -x "$HOST_BIN" ] || { echo "not executable: $HOST_BIN" >&2; exit 1; }

case "$(uname -s)" in
  Linux)  DIR="$HOME/.mozilla/native-messaging-hosts" ;;
  Darwin) DIR="$HOME/Library/Application Support/Mozilla/NativeMessagingHosts" ;;
  *) echo "unsupported OS: $(uname -s) (Windows: see README)" >&2; exit 1 ;;
esac

mkdir -p "$DIR"
cat > "$DIR/hy2host.json" <<EOF
{
  "name": "hy2host",
  "description": "Hy2 Browser Proxy native host",
  "path": "$HOST_BIN",
  "type": "stdio",
  "allowed_extensions": ["$EXT_ID"]
}
EOF
echo "Installed: $DIR/hy2host.json"

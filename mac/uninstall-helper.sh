#!/bin/bash
set -euo pipefail

LABEL="com.binhy.binerp.helper"
PREFIX="/usr/local/libexec/binerp"
CONF_DIR="/usr/local/etc/binerp"
SOCKET="/var/run/binerp-helper.sock"
PLIST="/Library/LaunchDaemons/$LABEL.plist"

if [[ ${EUID} -ne 0 ]]; then
  echo "请用 sudo 运行：sudo $0" >&2
  exit 1
fi

if [[ -S "$SOCKET" ]]; then
  printf '{"protocol":1,"cmd":"stop"}\n' | nc -U -w 5 "$SOCKET" >/dev/null 2>&1 || true
fi
launchctl bootout "system/$LABEL" >/dev/null 2>&1 || true
launchctl disable "system/$LABEL" >/dev/null 2>&1 || true
pkill -TERM -f '^/usr/local/libexec/binerp/easytier-core' >/dev/null 2>&1 || true

rm -f "$PLIST"
rm -f "$SOCKET"
rm -rf "$PREFIX"
rm -rf "$CONF_DIR"
rm -f /var/log/binerp-core.log /var/log/binerp-helper.log

echo "uninstalled: $LABEL"
echo "removed: $PREFIX, $CONF_DIR, $SOCKET, launchd plist, logs"

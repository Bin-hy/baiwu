#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LABEL="com.binhy.binerp.helper"
PREFIX="/usr/local/libexec/binerp"
CONF_DIR="/usr/local/etc/binerp"
SOCKET="/var/run/binerp-helper.sock"
PLIST="/Library/LaunchDaemons/$LABEL.plist"
HELPER="$PREFIX/easytier-helper"
CORE="$PREFIX/easytier-core"
PUBKEY="$CONF_DIR/profile_pubkey"
HELPER_SRC="$SCRIPT_DIR/build/easytier-helper"
CORE_SRC=""
PUBKEY_FILE=""
SERVER_URL=""

usage() {
  echo "用法: sudo $0 --server https://binerp.example.com [--core /path/to/easytier-core] [--helper /path/to/easytier-helper] [--pubkey-file /path/to/profile_pubkey]" >&2
  exit 1
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --server) SERVER_URL="${2:-}"; shift 2 ;;
    --core) CORE_SRC="${2:-}"; shift 2 ;;
    --helper) HELPER_SRC="${2:-}"; shift 2 ;;
    --pubkey-file) PUBKEY_FILE="${2:-}"; shift 2 ;;
    -h|--help) usage ;;
    *) echo "未知参数: $1" >&2; usage ;;
  esac
done

if [[ ${EUID} -ne 0 ]]; then
  echo "请用 sudo 运行：sudo $0 --server <控制面地址>" >&2
  exit 1
fi

[[ -x "$HELPER_SRC" ]] || { echo "缺少 helper 二进制：$HELPER_SRC（先运行 mac/build.sh）" >&2; exit 1; }

if [[ -n "$PUBKEY_FILE" ]]; then
  [[ -r "$PUBKEY_FILE" ]] || { echo "无法读取公钥：$PUBKEY_FILE" >&2; exit 1; }
  PROFILE_PUBKEY="$(tr -d '[:space:]' < "$PUBKEY_FILE")"
else
  [[ -n "$SERVER_URL" ]] || usage
  SERVER_URL="${SERVER_URL%/}"
  PROFILE_PUBKEY="$(curl -fsS --max-time 15 "$SERVER_URL/api/profile/public-key" \
    | sed -n 's/.*"public_key"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
fi
[[ -n "$PROFILE_PUBKEY" ]] || { echo "无法获取 profile 公钥" >&2; exit 1; }

install -d -m 755 "$PREFIX" "$CONF_DIR"

if [[ -n "$CORE_SRC" ]]; then
  [[ -x "$CORE_SRC" ]] || { echo "easytier-core 不可执行：$CORE_SRC" >&2; exit 1; }
  install -m 755 "$CORE_SRC" "$CORE"
elif [[ -x "$CORE" ]]; then
  echo "使用已安装的 easytier-core：$CORE"
else
  echo "缺少 easytier-core：请用 --core 指定，或先安装到 $CORE" >&2
  exit 1
fi

if [[ -S "$SOCKET" ]]; then
  printf '{"protocol":1,"cmd":"stop"}\n' | nc -U -w 5 "$SOCKET" >/dev/null 2>&1 || true
fi
launchctl bootout "system/$LABEL" >/dev/null 2>&1 || true
for _ in $(seq 1 50); do
  launchctl print "system/$LABEL" >/dev/null 2>&1 || break
  sleep 0.2
done
pkill -TERM -f '^/usr/local/libexec/binerp/easytier-core' >/dev/null 2>&1 || true
rm -f "$SOCKET"

install -m 755 "$HELPER_SRC" "$HELPER"
printf '%s\n' "$PROFILE_PUBKEY" > "$PUBKEY"
chown root:wheel "$PUBKEY"
chmod 600 "$PUBKEY"

cat > "$PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>$HELPER</string>
    <string>--socket</string>
    <string>$SOCKET</string>
    <string>--core</string>
    <string>$CORE</string>
    <string>--config</string>
    <string>$CONF_DIR/client.toml</string>
    <string>--log</string>
    <string>/var/log/binerp-core.log</string>
    <string>--helper-log</string>
    <string>/var/log/binerp-helper.log</string>
    <string>--pubkey</string>
    <string>$PUBKEY</string>
    <string>--group</string>
    <string>staff</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>5</integer>
  <key>WorkingDirectory</key>
  <string>$CONF_DIR</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HOME</key>
    <string>/var/root</string>
  </dict>
  <key>StandardOutPath</key>
  <string>/var/log/binerp-helper.log</string>
  <key>StandardErrorPath</key>
  <string>/var/log/binerp-helper.log</string>
</dict>
</plist>
EOF
chown root:wheel "$PLIST"
chmod 644 "$PLIST"
plutil -lint "$PLIST" >/dev/null

launchctl enable "system/$LABEL" >/dev/null 2>&1 || true
launchctl bootstrap system "$PLIST"
launchctl enable "system/$LABEL" >/dev/null 2>&1 || true
launchctl kickstart -k "system/$LABEL"

for _ in $(seq 1 50); do
  [[ -S "$SOCKET" ]] && break
  sleep 0.2
done
[[ -S "$SOCKET" ]] || { echo "Helper socket 未创建，检查 /var/log/binerp-helper.log" >&2; exit 1; }
chown root:staff "$SOCKET" 2>/dev/null || true
chmod 660 "$SOCKET"

echo "installed: $LABEL"
echo "socket: $SOCKET (root:staff 660)"
echo "helper: $HELPER"
echo "core: $CORE"
printf '{"protocol":1,"cmd":"status"}\n' | nc -U -w 3 "$SOCKET" || true

#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MAC_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BUILD="$MAC_DIR/build"
APP="$BUILD/BinERP.app"
HELPER="$BUILD/easytier-helper"
WORK="$BUILD/packaging"
ROOT="$WORK/root"
COMPONENT="$WORK/BinERP-component.pkg"
OUT="$BUILD/BinERP-macos-universal.pkg"
VERSION="${BINERP_VERSION#v}"
if [[ -z "$VERSION" ]]; then
  VERSION="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$MAC_DIR/App/Info.plist")"
fi

if [[ -z "${BINERP_CORE:-}" && ( -z "${BINERP_CORE_ARM64:-}" || -z "${BINERP_CORE_X86_64:-}" ) ]]; then
  echo "set BINERP_CORE (universal) or BINERP_CORE_ARM64 + BINERP_CORE_X86_64" >&2
  exit 1
fi

"$MAC_DIR/build.sh"

rm -rf "$WORK"
mkdir -p "$ROOT/Applications" "$ROOT/usr/local/libexec/binerp" "$ROOT/Library/LaunchDaemons"
ditto "$APP" "$ROOT/Applications/BinERP.app"
install -m 755 "$HELPER" "$ROOT/usr/local/libexec/binerp/easytier-helper"

if [[ -n "${BINERP_CORE:-}" ]]; then
  install -m 755 "$BINERP_CORE" "$ROOT/usr/local/libexec/binerp/easytier-core"
  codesign --force --sign - "$ROOT/usr/local/libexec/binerp/easytier-core"
else
  lipo -create "$BINERP_CORE_ARM64" "$BINERP_CORE_X86_64" \
    -output "$ROOT/usr/local/libexec/binerp/easytier-core"
  chmod 755 "$ROOT/usr/local/libexec/binerp/easytier-core"
  codesign --force --sign - "$ROOT/usr/local/libexec/binerp/easytier-core"
fi

cat > "$ROOT/Library/LaunchDaemons/com.binhy.binerp.helper.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.binhy.binerp.helper</string>
  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/libexec/binerp/easytier-helper</string>
    <string>--socket</string>
    <string>/var/run/binerp-helper.sock</string>
    <string>--core</string>
    <string>/usr/local/libexec/binerp/easytier-core</string>
    <string>--config</string>
    <string>/usr/local/etc/binerp/client.toml</string>
    <string>--log</string>
    <string>/var/log/binerp-core.log</string>
    <string>--helper-log</string>
    <string>/var/log/binerp-helper.log</string>
    <string>--trust</string>
    <string>/usr/local/etc/binerp/trust.json</string>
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
  <string>/usr/local/etc/binerp</string>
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

chmod 755 "$ROOT/usr/local/libexec/binerp/easytier-helper" "$ROOT/usr/local/libexec/binerp/easytier-core"
chmod 644 "$ROOT/Library/LaunchDaemons/com.binhy.binerp.helper.plist"
codesign --force --deep --sign - "$ROOT/Applications/BinERP.app" >/dev/null

chmod +x "$SCRIPT_DIR/scripts/preinstall" "$SCRIPT_DIR/scripts/postinstall"
pkgbuild \
  --root "$ROOT" \
  --identifier "com.binhy.binerp.macos" \
  --version "$VERSION" \
  --scripts "$SCRIPT_DIR/scripts" \
  --component-plist "$SCRIPT_DIR/component.plist" \
  --ownership recommended \
  "$COMPONENT"

sed "s/__VERSION__/$VERSION/g" "$SCRIPT_DIR/distribution.xml" > "$WORK/distribution.xml"
productbuild \
  --distribution "$WORK/distribution.xml" \
  --package-path "$WORK" \
  "$OUT"

pushd "$BUILD" >/dev/null
shasum -a 256 "$(basename "$OUT")" > "$(basename "$OUT").sha256"
popd >/dev/null
echo "package: $OUT"
echo "checksum: $OUT.sha256"

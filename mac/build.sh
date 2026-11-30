#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_SRC="$SCRIPT_DIR/App"
HELPER_SRC="$SCRIPT_DIR/Helper"
BUILD="$SCRIPT_DIR/build"
SDK="$(xcrun --show-sdk-path)"
APP="$BUILD/百务.app"
HELPER="$BUILD/easytier-helper"

rm -rf "$BUILD"
mkdir -p "$BUILD/arm64" "$BUILD/x86_64" "$APP/Contents/MacOS" "$APP/Contents/Resources"

cp "$APP_SRC/Info.plist" "$APP/Contents/Info.plist"

if [[ -n "${BINERP_BASE_URL:-}" ]]; then
  plutil -replace BinERPBaseURL -string "$BINERP_BASE_URL" "$APP/Contents/Info.plist"
fi
if [[ -n "${BINERP_UPDATE_FEED:-}" ]]; then
  plutil -replace BinERPUpdateFeed -string "$BINERP_UPDATE_FEED" "$APP/Contents/Info.plist"
fi
if [[ -n "${BINERP_UPDATE_ASSET_NAME:-}" ]]; then
  plutil -replace BinERPUpdateAssetName -string "$BINERP_UPDATE_ASSET_NAME" "$APP/Contents/Info.plist"
fi
if [[ -n "${BINERP_VERSION:-}" ]]; then
  VERSION_VALUE="${BINERP_VERSION#v}"
  plutil -replace CFBundleShortVersionString -string "$VERSION_VALUE" "$APP/Contents/Info.plist"
fi

SWIFT_SOURCES=()
while IFS= read -r -d '' source; do
  SWIFT_SOURCES+=("$source")
done < <(find "$APP_SRC/Sources" -name '*.swift' -print0)

for arch in arm64 x86_64; do
  swiftc \
    -O \
    -parse-as-library \
    -target "${arch}-apple-macosx13.0" \
    -sdk "$SDK" \
    -o "$BUILD/$arch/BinERP" \
    "${SWIFT_SOURCES[@]}" \
    -framework SwiftUI \
    -framework AppKit \
    -framework Combine \
    -framework Network \
    -framework Security \
    -framework CryptoKit \
    -framework AuthenticationServices
done
lipo -create -output "$APP/Contents/MacOS/BinERP" "$BUILD/arm64/BinERP" "$BUILD/x86_64/BinERP"
chmod +x "$APP/Contents/MacOS/BinERP"
"$SCRIPT_DIR/Branding/make-icns.sh" "$APP/Contents/Resources/AppIcon.icns"
sips -s format png -z 256 256 "$SCRIPT_DIR/../assets/brand/baiwu-mark.svg" --out "$APP/Contents/Resources/BrandMark.png" >/dev/null
codesign --force --deep --sign - "$APP"

cd "$HELPER_SRC"
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$BUILD/helper-arm64" .
GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$BUILD/helper-amd64" .
lipo -create -output "$HELPER" "$BUILD/helper-arm64" "$BUILD/helper-amd64"
chmod 755 "$HELPER"
codesign --force --sign - "$HELPER"

if [[ -n "${EASYTIER_CORE:-}" && -x "${EASYTIER_CORE}" ]]; then
  cp "$EASYTIER_CORE" "$BUILD/easytier-core"
  chmod 755 "$BUILD/easytier-core"
  echo "bundled core: $BUILD/easytier-core"
else
  echo "warning: EASYTIER_CORE 未设置，安装时需用 --core 指定 easytier-core" >&2
fi

echo "app: $APP"
echo "helper: $HELPER"

#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "用法: $0 --arch x64|arm64 [--ui-binary /path/to/baiwu]" >&2
  exit 1
}

ARCH="x64"
UI_BINARY=""
ET_VERSION="v2.7.1"
VERSION="${BINERP_VERSION:-0.5.0}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:-}"; shift 2 ;;
    --ui-binary) UI_BINARY="${2:-}"; shift 2 ;;
    -h|--help) usage ;;
    *) echo "未知参数: $1" >&2; usage ;;
  esac
done

case "$ARCH" in
  x64) GOARCH="amd64"; ET_ARCH="x86_64"; DEB_ARCH="amd64" ;;
  arm64) GOARCH="arm64"; ET_ARCH="aarch64"; DEB_ARCH="arm64" ;;
  *) echo "不支持的架构: $ARCH" >&2; usage ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LINUX="$ROOT/linux"
BUILD="$LINUX/build"
ROOTFS="$BUILD/root"
DIST="$LINUX/dist"
BASE_URL="${BINERP_BASE_URL:-https://baiwu.gataccay.com}"

if [[ "$BASE_URL" != https://* ]]; then
  echo "BINERP_BASE_URL 必须是 https:// 地址" >&2
  exit 1
fi

for tool in dpkg-deb readelf sha256sum unzip curl python3; do
  command -v "$tool" >/dev/null || { echo "缺少工具: $tool" >&2; exit 1; }
done

CONF_VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$LINUX/ui/src-tauri/tauri.conf.json")"
if [[ "$CONF_VERSION" != "$VERSION" ]]; then
  echo "版本不一致：BINERP_VERSION=$VERSION，tauri.conf.json=$CONF_VERSION" >&2
  echo "发布前请同步 Cargo.toml、tauri.conf.json、package.json 和版本号" >&2
  exit 1
fi

echo "构建 BAIWU Linux $ARCH ($DEB_ARCH)，版本 $VERSION"
rm -rf "$ROOTFS"
mkdir -p "$ROOTFS/usr/bin" "$ROOTFS/usr/lib/baiwu" "$ROOTFS/usr/lib/tmpfiles.d" \
  "$ROOTFS/lib/systemd/system" "$ROOTFS/usr/share/applications" \
  "$ROOTFS/usr/share/icons/hicolor/128x128/apps" "$ROOTFS/etc/logrotate.d" \
  "$ROOTFS/usr/share/doc/baiwu" "$ROOTFS/DEBIAN" "$DIST"

echo "构建 Go Helper"
(
  cd "$LINUX/service"
  go test ./...
  CGO_ENABLED=0 GOOS=linux GOARCH="$GOARCH" go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$ROOTFS/usr/lib/baiwu/baiwu-helper" .
)

ET_ZIP="$ROOT/.ci/easytier-linux-$ET_ARCH-$ET_VERSION.zip"
if [[ ! -f "$ET_ZIP" ]]; then
  mkdir -p "$(dirname "$ET_ZIP")"
  ET_URL="https://github.com/EasyTier/EasyTier/releases/download/$ET_VERSION/easytier-linux-$ET_ARCH-$ET_VERSION.zip"
  echo "下载 $ET_URL"
  curl -fsSL -o "$ET_ZIP" "$ET_URL"
fi
ET_TMP="$(mktemp -d)"
trap 'rm -rf "$ET_TMP"' EXIT
unzip -oq "$ET_ZIP" -d "$ET_TMP"
CORE="$(find "$ET_TMP" -type f -name easytier-core | head -1)"
[[ -n "$CORE" ]] || { echo "EasyTier 包中缺少 easytier-core" >&2; exit 1; }
install -m 0755 "$CORE" "$ROOTFS/usr/lib/baiwu/easytier-core"

if [[ -n "$UI_BINARY" ]]; then
  [[ -x "$UI_BINARY" ]] || { echo "UI 二进制不可执行: $UI_BINARY" >&2; exit 1; }
  install -m 0755 "$UI_BINARY" "$ROOTFS/usr/bin/baiwu"
else
  echo "构建 Tauri UI"
  (
    cd "$LINUX/ui"
    npm ci
    BINERP_BASE_URL="$BASE_URL" npx tauri build --no-bundle
  )
  UI_SRC="$LINUX/ui/src-tauri/target/release/baiwu"
  if [[ ! -x "$UI_SRC" ]]; then
    UI_SRC="$LINUX/ui/src-tauri/target/release/baiwu-linux"
  fi
  [[ -x "$UI_SRC" ]] || { echo "Tauri 没有产出可执行文件（baiwu/baiwu-linux）" >&2; exit 1; }
  install -m 0755 "$UI_SRC" "$ROOTFS/usr/bin/baiwu"
fi

install -m 0644 "$LINUX/packaging/baiwu-helper.service" "$ROOTFS/lib/systemd/system/baiwu-helper.service"
install -m 0644 "$LINUX/packaging/tmpfiles.conf" "$ROOTFS/usr/lib/tmpfiles.d/baiwu.conf"
install -m 0644 "$LINUX/packaging/baiwu.desktop" "$ROOTFS/usr/share/applications/baiwu.desktop"
install -m 0644 "$LINUX/packaging/logrotate.conf" "$ROOTFS/etc/logrotate.d/baiwu"
install -m 0644 "$LINUX/ui/src-tauri/icons/128x128.png" "$ROOTFS/usr/share/icons/hicolor/128x128/apps/baiwu.png"
install -m 0644 "$LINUX/README.md" "$ROOTFS/usr/share/doc/baiwu/README.md" 2>/dev/null || true

SIZE="$(du -sk "$ROOTFS" | cut -f1)"
sed -e "s/__VERSION__/$VERSION/g" -e "s/__ARCH__/$DEB_ARCH/g" -e "s/__SIZE__/$SIZE/g" \
  "$LINUX/packaging/deb/control.template" > "$ROOTFS/DEBIAN/control"
install -m 0755 "$LINUX/packaging/deb/postinst" "$ROOTFS/DEBIAN/postinst"
install -m 0755 "$LINUX/packaging/deb/prerm" "$ROOTFS/DEBIAN/prerm"
install -m 0755 "$LINUX/packaging/deb/postrm" "$ROOTFS/DEBIAN/postrm"

OUT="$DIST/BAIWU-Linux-$ARCH.deb"
TMP_DEB="$(mktemp -d)"
dpkg-deb --root-owner-group --build "$ROOTFS" "$TMP_DEB/baiwu.deb" >/dev/null
install -m 0644 "$TMP_DEB/baiwu.deb" "$OUT"
rm -rf "$TMP_DEB"
(cd "$DIST" && sha256sum "BAIWU-Linux-$ARCH.deb" > "BAIWU-Linux-$ARCH.deb.sha256")

ACTUAL_ARCH="$(dpkg-deb -f "$OUT" Architecture)"
[[ "$ACTUAL_ARCH" == "$DEB_ARCH" ]] || { echo "deb 架构错误: $ACTUAL_ARCH" >&2; exit 1; }
DEB_LIST="$(mktemp)"
dpkg-deb -c "$OUT" > "$DEB_LIST"
grep -q "baiwu-helper" "$DEB_LIST" || { rm -f "$DEB_LIST"; echo "deb 缺少 baiwu-helper" >&2; exit 1; }
grep -q "easytier-core" "$DEB_LIST" || { rm -f "$DEB_LIST"; echo "deb 缺少 easytier-core" >&2; exit 1; }
rm -f "$DEB_LIST"

MAX_GLIBC="$(readelf --version-info "$ROOTFS/usr/bin/baiwu" | grep -o 'GLIBC_[0-9.]*' | sed 's/GLIBC_//' | sort -V | tail -1)"
if [[ -n "$MAX_GLIBC" ]]; then
  HIGHEST="$(printf '%s\n2.35\n' "$MAX_GLIBC" | sort -V | tail -1)"
  if [[ "$HIGHEST" != "2.35" ]]; then
    echo "GLIBC 符号上限为 $MAX_GLIBC，高于 2.35；请在 ubuntu:22.04 环境构建" >&2
    exit 1
  fi
fi

echo "产物: $OUT"
echo "校验: $OUT.sha256"

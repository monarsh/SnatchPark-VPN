#!/usr/bin/env bash
# Builds SnatchPark-VPN-<version>-x86_64.AppImage from the spvpn binary.
# Env: VERSION, BIN (path to spvpn), OUT (output dir). Needs appimagetool in PATH.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
APPDIR=$(mktemp -d)/SnatchPark-VPN.AppDir
mkdir -p "$APPDIR/usr/bin"
install -m 0755 "$BIN" "$APPDIR/usr/bin/spvpn"
install -m 0755 "$HERE/AppRun" "$APPDIR/AppRun"
cp "$HERE/snatchpark-vpn.desktop" "$APPDIR/"
cp "$HERE/../../server/web/img/snatchpark-icon.png" "$APPDIR/snatchpark-vpn.png"
ARCH=x86_64 appimagetool --appimage-extract-and-run "$APPDIR" "$OUT/SnatchPark-VPN-${VERSION}-x86_64.AppImage" \
  || ARCH=x86_64 appimagetool "$APPDIR" "$OUT/SnatchPark-VPN-${VERSION}-x86_64.AppImage"

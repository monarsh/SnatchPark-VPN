#!/usr/bin/env bash
# Packages the Flutter Linux bundle: spvpn-gui_<version>_<arch>.deb and,
# for amd64, SnatchPark-VPN-GUI-<version>-x86_64.AppImage.
# Env: VERSION, ARCH (amd64|arm64), BUNDLE (flutter build linux bundle), OUT.
# Needs nfpm, Pillow, and appimagetool for the AppImage.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
HERE=$ROOT/packaging/linux-gui
cd "$ROOT"
rm -rf build/gui && mkdir -p build/gui
cp -a "$BUNDLE" build/gui/bundle
test -x build/gui/bundle/spvpn-gui
ICON=apps/spvpn/assets/brand/icon-rounded.png
python3 - "$ICON" build/gui <<'PY'
import sys
from PIL import Image
im = Image.open(sys.argv[1]).convert("RGBA")
for s in (256, 512):
    im.resize((s, s), Image.LANCZOS).save(f"{sys.argv[2]}/icon-{s}.png")
PY
mkdir -p "$OUT"
VERSION=$VERSION ARCH=$ARCH nfpm package -f "$HERE/nfpm.yaml" -p deb -t "$OUT/"
if [ "$ARCH" = amd64 ]; then
  APPDIR=build/gui/SnatchPark-VPN-GUI.AppDir
  cp -a build/gui/bundle "$APPDIR"
  install -m 0755 "$HERE/AppRun" "$APPDIR/AppRun"
  cp "$HERE/snatchpark-vpn.desktop" "$APPDIR/"
  cp build/gui/icon-256.png "$APPDIR/snatchpark-vpn.png"
  A="$OUT/SnatchPark-VPN-GUI-${VERSION}-x86_64.AppImage"
  ARCH=x86_64 appimagetool --appimage-extract-and-run "$APPDIR" "$A" || ARCH=x86_64 appimagetool "$APPDIR" "$A"
fi
ls -la "$OUT"

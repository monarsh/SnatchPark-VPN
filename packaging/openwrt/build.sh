#!/usr/bin/env bash
# Builds the OpenWrt packages for SnatchPark VPN.
#
#   VERSION=0.3.0 ./packaging/openwrt/build.sh [OUT]
#
# Output in OUT (default dist/openwrt):
#   snatchpark_<ver>-r1_<arch>.ipk       OpenWrt 24.10 and older (opkg)
#   luci-app-snatchpark_<ver>-r1_all.ipk
#   stage/<pkg>-<arch>/ and stage/<pkg>-<arch>.meta   input for build-apk.sh (.apk)
#     (OpenWrt 25.12 and newer use apk; build-apk.sh runs in an OpenWrt image)
# Needs: go, GNU tar, gzip.
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
VERSION=${VERSION:-$(cat "$ROOT/VERSION")}
PKGVER="$(VERSION=$VERSION "$ROOT/scripts/version.sh" opkg)-r1"   # 0.8.8~rc1-r1 or 0.8.8-r1
OUT=$(realpath -m "${1:-$ROOT/dist/openwrt}")
STAGE="$OUT/stage"
SRC="$ROOT/clients/openwrt"
MAINT="SnatchPark VPN <https://github.com/monarsh/SnatchPark-VPN>"

# OpenWrt package arch | GOARCH | GOARM or GOMIPS
TARGETS=(
  "x86_64|amd64|"
  "aarch64_generic|arm64|"
  "aarch64_cortex-a53|arm64|"
  "aarch64_cortex-a72|arm64|"
  "arm_cortex-a7_neon-vfpv4|arm|7"
  "arm_cortex-a9_vfpv3-d16|arm|7"
  "arm_cortex-a15_neon-vfpv4|arm|7"
  "arm_cortex-a7|arm|5"
  "mipsel_24kc|mipsle|softfloat"
  "mips_24kc|mips|softfloat"
)
if [ -n "${ONLY_ARCH:-}" ]; then
  TARGETS=($(printf '%s\n' "${TARGETS[@]}" | grep "^${ONLY_ARCH}|"))
fi

rm -rf "$OUT" && mkdir -p "$STAGE"

# tar with root owner and a fixed order, like OpenWrt ipkg-build.
ptar() { tar --owner=0 --group=0 --numeric-owner --sort=name --mtime=@0 --format=gnu "$@"; }

# make_ipk NAME ARCH DEPENDS DESCRIPTION STAGEDIR SCRIPTDIR CONFFILES
# (also writes stage/NAME-ARCH.meta; stage/NAME-scripts holds the scripts)
make_ipk() {
  local name=$1 arch=$2 deps=$3 desc=$4 dir=$5 scripts=$6 conf=$7
  local w; w=$(mktemp -d)
  mkdir -p "$w/control"
  local size; size=$(du -sk --apparent-size "$dir" | cut -f1)
  {
    echo "Package: $name"
    echo "Version: $PKGVER"
    echo "Depends: $deps"
    echo "Source: https://github.com/monarsh/SnatchPark-VPN"
    echo "License: see repository"
    echo "Section: net"
    echo "Maintainer: $MAINT"
    echo "Architecture: $arch"
    echo "Installed-Size: $((size * 1024))"
    echo "Description: $desc"
  } > "$w/control/control"
  [ -n "$conf" ] && printf '%s\n' $conf > "$w/control/conffiles"
  for s in postinst prerm postrm; do
    [ -f "$scripts/$s" ] && install -m 755 "$scripts/$s" "$w/control/$s"
  done
  echo "2.0" > "$w/debian-binary"
  (cd "$dir" && ptar -czf "$w/data.tar.gz" .)
  (cd "$w/control" && ptar -czf "$w/control.tar.gz" .)
  (cd "$w" && ptar -czf "$OUT/${name}_${PKGVER}_${arch}.ipk" ./debian-binary ./data.tar.gz ./control.tar.gz)
  # Metadata for build-apk.sh.
  {
    echo "NAME='$name'"; echo "VERSION='$PKGVER'"; echo "ARCH='$arch'"
    echo "DEPENDS='$deps'"; echo "DESC='$desc'"; echo "SCRIPTS='$name-scripts'"
  } > "$STAGE/$name-$arch.meta"
  rm -rf "$w"
  echo "  $name ${PKGVER} $arch"
}

echo "==> snatchpark (peer daemon)"
for t in "${TARGETS[@]}"; do
  IFS='|' read -r arch goarch sub <<<"$t"
  d="$STAGE/snatchpark-$arch"
  mkdir -p "$d/usr/sbin"
  cp -a "$SRC/snatchpark/files/." "$d/"
  env CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" \
    GOARM="$([ "$goarch" = arm ] && echo "$sub" || true)" \
    GOMIPS="$([[ $goarch == mips* ]] && echo "$sub" || true)" \
    go build -C "$ROOT" -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$d/usr/sbin/spvpn" ./clients/linux/cmd/spvpn
  make_ipk snatchpark "$arch" "libc, kmod-tun, ip-full, nftables" \
    "SnatchPark VPN peer: WireGuard mesh with NAT traversal and site routing." \
    "$d" "$SRC/snatchpark/scripts" "/etc/config/snatchpark"
done
cp -a "$SRC/snatchpark/scripts" "$STAGE/snatchpark-scripts"

echo "==> luci-app-snatchpark"
d="$STAGE/luci-app-snatchpark-all"
mkdir -p "$d/www/luci-static/resources/snatchpark"
cp -a "$SRC/luci-app-snatchpark/files/." "$d/"
cp "$ROOT/server/web/img/snatchpark-logo.png" "$d/www/luci-static/resources/snatchpark/logo.png"
make_ipk luci-app-snatchpark all "libc, luci-base, rpcd, snatchpark" \
  "LuCI pages for SnatchPark VPN: enroll, status, peers and settings." \
  "$d" "$SRC/luci-app-snatchpark/scripts" ""
cp -a "$SRC/luci-app-snatchpark/scripts" "$STAGE/luci-app-snatchpark-scripts"
echo "==> packages in $OUT"

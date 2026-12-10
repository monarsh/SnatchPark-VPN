#!/bin/sh
# Prints one form of the version in VERSION (or in $VERSION).
# VERSION is semver: X.Y.Z (production) or X.Y.Z-rc.N (pre-release, N 1..98).
#   full    0.8.8-rc.1   tag v0.8.8-rc.1, file names
#   num     0.8.8        Flutter --build-name, MSI version
#   n       1 (rc.1) or 99 (production): Windows build number (max 65535)
#   code    80801 / 80899: Android versionCode, Apple build number. It grows
#           with each release: rc.1 < rc.2 < production < next version.
#   pre     true for a pre-release, false for production
#   opkg    0.8.8~rc1 / 0.8.8   (opkg and dpkg sort "~" first)
#   apk     0.8.8_rc1 / 0.8.8   (apk-tools pre-release suffix)
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
V=${VERSION:-$(cat "$ROOT/VERSION")}
V=$(echo "$V" | tr -d '[:space:]')
echo "$V" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-rc\.([1-9]|[1-8][0-9]|9[0-8]))?$' \
  || { echo "version.sh: bad version '$V' (use X.Y.Z or X.Y.Z-rc.N, N 1..98)" >&2; exit 1; }
NUM=${V%%-*}
case "$V" in *-rc.*) N=${V##*-rc.}; PRE=true ;; *) N=99; PRE=false ;; esac
MA=${NUM%%.*}; R=${NUM#*.}; MI=${R%%.*}; PA=${R#*.}
case "${1:-full}" in
  full) echo "$V" ;;
  num) echo "$NUM" ;;
  n) echo "$N" ;;
  code) echo $(( (MA * 10000 + MI * 100 + PA) * 100 + N )) ;;
  pre) echo "$PRE" ;;
  opkg) [ "$PRE" = true ] && echo "${NUM}~rc$N" || echo "$NUM" ;;
  apk) [ "$PRE" = true ] && echo "${NUM}_rc$N" || echo "$NUM" ;;
  *) echo "version.sh: unknown form '$1'" >&2; exit 1 ;;
esac

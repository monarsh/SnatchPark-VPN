#!/bin/sh
# Makes .apk packages (OpenWrt 25.12 and newer) from the stage of build.sh.
# It needs apk-tools 3 with "apk mkpkg". The OpenWrt image has no mkpkg, so
# run it in Alpine (apk-tools 3 since Alpine 3.23):
#
#   docker run --rm -v "$PWD/dist/openwrt:/w" -v "$PWD/packaging/openwrt:/s:ro" \
#     alpine:3.23 sh /s/build-apk.sh /w
#
# The packages are not signed: install with  apk add --allow-untrusted FILE.apk
set -eu
W=${1:-/w}
apk --version
cd "$W/stage"
for meta in *.meta; do
	NAME= VERSION= ARCH= DEPENDS= DESC= SCRIPTS=
	. "./$meta"
	# opkg pre-release "0.8.8~rc1-r1" is "0.8.8_rc1-r1" in apk-tools.
	VERSION=$(echo "$VERSION" | sed 's/~rc/_rc/')
	dir="$NAME-$ARCH"
	deps=$(echo "$DEPENDS" | tr -d ',')
	# apk names arch-independent packages "noarch" (opkg: "all").
	[ "$ARCH" = all ] && ARCH=noarch
	set -- \
		--info "name:$NAME" \
		--info "version:$VERSION" \
		--info "arch:$ARCH" \
		--info "description:$DESC" \
		--info "license:see repository" \
		--info "url:https://github.com/monarsh/SnatchPark-VPN" \
		--info "depends:$deps" \
		--files "$dir"
	[ -f "$SCRIPTS/postinst" ] && set -- "$@" --script "post-install:$SCRIPTS/postinst" --script "post-upgrade:$SCRIPTS/postinst"
	[ -f "$SCRIPTS/prerm" ] && set -- "$@" --script "pre-deinstall:$SCRIPTS/prerm"
	[ -f "$SCRIPTS/postrm" ] && set -- "$@" --script "post-deinstall:$SCRIPTS/postrm"
	apk mkpkg "$@" --output "$W/$NAME-$VERSION-$ARCH.apk"
	echo "  $NAME-$VERSION-$ARCH.apk"
done

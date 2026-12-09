#!/bin/sh
# Makes .apk packages (OpenWrt 25.12 and newer) from the stage of build.sh.
# Run it inside an OpenWrt 25.12 image, which has apk-tools 3 (apk mkpkg):
#
#   docker run --rm -v "$PWD/dist/openwrt:/w" -v "$PWD/packaging/openwrt:/s:ro" \
#     openwrt/rootfs:x86_64-openwrt-25.12 sh /s/build-apk.sh /w
#
# The packages are not signed: install with  apk add --allow-untrusted FILE.apk
set -eu
W=${1:-/w}
cd "$W/stage"
for meta in *.meta; do
	NAME= VERSION= ARCH= DEPENDS= DESC= SCRIPTS=
	. "./$meta"
	dir="$NAME-$ARCH"
	deps=$(echo "$DEPENDS" | tr -d ',')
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

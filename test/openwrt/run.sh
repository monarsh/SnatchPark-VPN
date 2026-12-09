#!/usr/bin/env bash
# OpenWrt package test in the official OpenWrt image (x86_64) under Docker.
#
#   sudo ./test/openwrt/run.sh 24.10    (.ipk with opkg)
#   sudo ./test/openwrt/run.sh 25.12    (.apk with apk)
#
# Set LUCI_TEST=1 to also open the LuCI pages with Playwright (node).
# Needs: docker, python3, curl, bin/ from "make build", and the packages from
# "ONLY_ARCH=x86_64 ./packaging/openwrt/build.sh" in dist/openwrt.
# The test runs the server and one peer on this host, boots OpenWrt (procd,
# ubus, rpcd, fw4), installs the packages, enrolls the router through the
# LuCI rpcd plugin and checks a direct path and pings both ways.
set -uo pipefail
REL=${1:?usage: run.sh 24.10|25.12}
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BIN=${BIN:-$ROOT/bin}
PKGS=${PKGS:-$ROOT/dist/openwrt}
VERSION=$(cat "$ROOT/VERSION")
IMG=openwrt/rootfs:x86_64-openwrt-$REL
W=/tmp/spvpn-owrt
NET=spvpn-owrt
GW=172.30.0.1
IP=172.30.0.2
URL=http://$GW:18080
PASS=0
FAIL=0

ok()  { echo "PASS: $*"; PASS=$((PASS+1)); }
bad() { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
die() { echo "ERROR: $*"; exit 1; }
X()   { docker exec owrt "$@"; }
XS()  { docker exec owrt sh -c "$*"; }
API() { python3 "$ROOT/test/e2e/api.py" http://127.0.0.1:18080 "$@"; }

cleanup() {
	docker rm -f owrt owrt-prep >/dev/null 2>&1
	docker network rm "$NET" >/dev/null 2>&1
	[ -n "${SRV:-}" ] && kill "$SRV" 2>/dev/null
	[ -n "${HP:-}" ] && kill "$HP" 2>/dev/null
	wait 2>/dev/null
}
trap cleanup EXIT

dump() {
	echo "--- server log"; tail -n 30 "$W/server.log"
	echo "--- host peer log"; tail -n 30 "$W/host.log"
	echo "--- OpenWrt log"; XS 'logread | tail -n 60' 2>/dev/null
}

rm -rf "$W" /tmp/spvpn-e2e && mkdir -p "$W" /tmp/spvpn-e2e
cleanup
docker network create --subnet 172.30.0.0/24 --gateway "$GW" "$NET" >/dev/null || die "docker network"

if [ "$REL" = 24.10 ]; then
	PREP='mkdir -p /var/lock /var/run && opkg update && opkg install luci rpcd ip-full kmod-tun nftables'
	INSTALL='opkg install /pkgs/snatchpark_*_x86_64.ipk /pkgs/luci-app-snatchpark_*_all.ipk'
else
	echo "==> build .apk packages with apk mkpkg"
	docker run --rm -v "$PKGS:/w" -v "$ROOT/packaging/openwrt:/s:ro" alpine:3.23 sh /s/build-apk.sh /w || die "apk mkpkg"
	PREP='mkdir -p /var/lock /var/run && apk update && apk add luci rpcd ip-full kmod-tun nftables'
	INSTALL='apk add --allow-untrusted /pkgs/snatchpark-*-x86_64.apk /pkgs/luci-app-snatchpark-*-noarch.apk'
fi

echo "==> OpenWrt $REL: install dependencies from the OpenWrt feeds"
docker run --name owrt-prep "$IMG" sh -c "$PREP" > "$W/prep.log" 2>&1 || { tail -n 30 "$W/prep.log"; die "prepare image"; }
docker commit owrt-prep spvpn-owrt-ready >/dev/null && docker rm owrt-prep >/dev/null

echo "==> server and host peer"
cat > "$W/server.yaml" <<YAML
listen: "0.0.0.0:18080"
db_path: "$W/spvpn.db"
stun_listen: "0.0.0.0:3478"
turn_public_ip: "$GW"
YAML
"$BIN/spvpn-server" -config "$W/server.yaml" > "$W/server.log" 2>&1 &
SRV=$!
for _ in $(seq 50); do curl -sf http://127.0.0.1:18080/api/health >/dev/null && break; sleep 0.2; done
API login admin admin && API password admin 'owrt-test-pass' || die "admin login"
KEY=$(API authkey owrt) || die "auth key"
API rule '*' '*' >/dev/null || die "rule"
"$BIN/spvpn" login --state "$W/host.json" --server "$URL" --authkey "$KEY" --hostname hostpeer >/dev/null || die "host login"
"$BIN/spvpn" daemon --state "$W/host.json" --socket "$W/host.sock" --tun sphost0 --port 41700 > "$W/host.log" 2>&1 &
HP=$!

echo "==> boot OpenWrt $REL (procd)"
cat > "$W/network" <<NETCFG
config interface 'loopback'
	option device 'lo'
	option proto 'static'
	option ipaddr '127.0.0.1'
	option netmask '255.0.0.0'

config interface 'lan'
	option device 'eth0'
	option proto 'static'
	option ipaddr '$IP'
	option netmask '255.255.255.0'
	option gateway '$GW'
NETCFG
docker create --privileged --network "$NET" --ip "$IP" --name owrt -v "$PKGS:/pkgs:ro" spvpn-owrt-ready /sbin/init >/dev/null || die "create"
docker cp "$W/network" owrt:/etc/config/network >/dev/null
docker start owrt >/dev/null || die "start"
for _ in $(seq 60); do X ubus call system board >/dev/null 2>&1 && break; sleep 1; done
X ubus call system board >/dev/null 2>&1 || { dump; die "procd/ubus did not start"; }
sleep 3

echo "==> install packages"
XS "$INSTALL" > "$W/install.log" 2>&1 && ok "packages install ($REL)" || { cat "$W/install.log"; bad "packages install"; }
[ "$(X spvpn version 2>/dev/null)" = "$VERSION" ] && ok "spvpn version $VERSION" || bad "spvpn version"
X /etc/init.d/snatchpark enabled && ok "service enabled at boot" || bad "service not enabled"
[ "$(X uci -q get firewall.spvpn.name)" = spvpn ] && ok "firewall zone spvpn added" || bad "firewall zone missing"
[ "$(X uci -q get network.spvpn.device)" = spvpn0 ] && ok "network interface spvpn added" || bad "network interface missing"
X test -f /www/luci-static/resources/view/snatchpark/status.js && X test -f /www/luci-static/resources/snatchpark/logo.png \
	&& ok "LuCI views and logo installed" || bad "LuCI files missing"
X ubus list snatchpark >/dev/null 2>&1 && ok "rpcd object snatchpark" || bad "rpcd object missing"
# rpcd can reload the plugin after install: retry for up to 10 s.
ST=""
for _ in $(seq 10); do ST=$(X ubus call snatchpark status 2>&1); echo "$ST" | grep -q '"enrolled": false' && break; sleep 1; done
echo "$ST" | grep -q '"enrolled": false' && ok "status: not enrolled" || { echo "$ST"; bad "status before enroll"; }

echo "==> enroll through the rpcd plugin"
X ubus -t 60 call snatchpark login "{\"server\":\"$URL\",\"authkey\":\"$KEY\",\"hostname\":\"owrt\"}" > "$W/login.out" 2>&1
grep -q '"ok": true' "$W/login.out" && ok "enroll (ubus login)" || { cat "$W/login.out"; bad "enroll"; }
[ "$(X uci -q get snatchpark.main.enabled)" = 1 ] && ok "enabled=1 after enroll" || bad "enabled not set"

RUN=0
for _ in $(seq 30); do X ubus call snatchpark status 2>/dev/null | grep -q '"running": true' && { RUN=1; break; }; sleep 1; done
[ $RUN = 1 ] && ok "daemon runs under procd" || bad "daemon not running"
OVL=$(X ubus call snatchpark status 2>/dev/null | python3 -c "import json,sys;print(json.load(sys.stdin)['status']['overlay_ip'])" 2>/dev/null)
HOVL=$("$BIN/spvpn" status --json --socket "$W/host.sock" | python3 -c "import json,sys;print(json.load(sys.stdin)['overlay_ip'])")
echo "router overlay $OVL, host overlay $HOVL"

PATHV=missing
for _ in $(seq 30); do
	PATHV=$("$BIN/spvpn" status --json --socket "$W/host.sock" | python3 -c "import json,sys;s=json.load(sys.stdin);print(next((p['path'] for p in s['peers'] if p['name']=='owrt'),'missing'))")
	[ "$PATHV" = direct ] && break
	sleep 1
done
[ "$PATHV" = direct ] && ok "host -> router direct path" || bad "host -> router path is $PATHV"
# Retry: when both peers start the WireGuard handshake at once, WireGuard
# retries after about 5 s.
retry() { local i; for i in 1 2 3 4 5 6; do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }
retry ping -c 2 -W 2 "$OVL" && ok "host pings router ($OVL)" || bad "host -> router ping"
retry X ping -c 2 -W 2 "$HOVL" && ok "router pings host ($HOVL)" || bad "router -> host ping"
# fw4 cannot load rules in Docker; check the rules it makes from the config.
XS 'fw4 print' > "$W/fw4.nft" 2>&1
grep -q 'iifname "spvpn0"' "$W/fw4.nft" && grep -q 'Allow-SnatchPark-UDP' "$W/fw4.nft" \
	&& ok "fw4 rules: zone spvpn0 and WAN UDP rule" || { grep -n spvpn "$W/fw4.nft" | head; bad "fw4 rules for spvpn0 missing"; }

if [ -n "${LUCI_TEST:-}" ]; then
	echo "==> LuCI pages in a browser (screenshots in $W/shots)"
	mkdir -p "$W/shots"
	node "$ROOT/test/openwrt/luci.mjs" "http://$IP" "$W/shots" && ok "LuCI status and settings pages" || bad "LuCI pages"
fi

echo "==> log out"
X ubus -t 30 call snatchpark logout > "$W/logout.out" 2>&1
OUT=""
for _ in 1 2 3 4 5; do
	OUT=$(X ubus call snatchpark status 2>&1)
	echo "$OUT" | grep -q '"enrolled": false' && break
	sleep 1
done
echo "$OUT" | grep -q '"enrolled": false' && ok "logout" \
	|| { echo "logout: $(cat "$W/logout.out")"; echo "status: $OUT"; bad "logout"; }

[ $FAIL -gt 0 ] && dump
echo "OpenWrt $REL: $PASS passed, $FAIL failed"
[ $FAIL -eq 0 ]

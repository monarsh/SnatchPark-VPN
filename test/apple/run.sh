#!/usr/bin/env bash
# Apple utun test (macOS, sudo). utunpeer runs core/mobile on a real utun,
# like the iOS/macOS packet tunnel. echopeer (no OS tunnel) answers pings.
# The Mac pings echopeer through the utun: this checks the 4-byte header.
#   BIN=$PWD/bin ./test/apple/run.sh
set -uo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BIN=${BIN:-$ROOT/bin}
W=/tmp/spvpn-apple
PORT=18092
PASS=0
FAIL=0
ok()  { echo "PASS: $*"; PASS=$((PASS+1)); }
bad() { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
die() { echo "ERROR: $*"; exit 1; }
export SPVPN_COOKIES=$W/cookies.txt
API() { python3 "$ROOT/test/e2e/api.py" "http://127.0.0.1:$PORT" "$@"; }
J() { python3 -c "import json,sys;s=json.load(open(sys.argv[2]));print(eval(sys.argv[1]))" "$1" "$2" 2>/dev/null; }

PIDS=""
cleanup() {
	for p in $PIDS; do sudo kill "$p" 2>/dev/null; done
	sleep 1
}
trap cleanup EXIT
rm -rf "$W" && mkdir -p "$W/m"

cat > "$W/server.yaml" <<YAML
listen: "127.0.0.1:$PORT"
db_path: "$W/spvpn.db"
stun_listen: "127.0.0.1:3481"
turn_public_ip: "127.0.0.1"
turn_min_port: 49610
turn_max_port: 49650
YAML
"$BIN/spvpn-server" -config "$W/server.yaml" > "$W/server.log" 2>&1 & PIDS="$PIDS $!"
for _ in $(seq 50); do curl -sf "http://127.0.0.1:$PORT/api/health" >/dev/null && break; sleep 0.2; done
API login admin admin && API password admin 'apple-test-pass' || die "admin"
KEY=$(API authkey) || die "authkey"
API rule '*' '*' >/dev/null || die "rule"

"$BIN/echopeer" -state "$W/echo.json" -server "http://127.0.0.1:$PORT" -authkey "$KEY" > "$W/echo.log" 2>&1 & PIDS="$PIDS $!"
sudo "$BIN/utunpeer" -state-dir "$W/m" -server "http://127.0.0.1:$PORT" -authkey "$KEY" \
	-status "$W/m/status.json" > "$W/utun.log" 2>&1 & PIDS="$PIDS $!"

S=$W/m/status.json
for _ in $(seq 30); do [ "$(J "bool(s.get('status') and s['status']['overlay_ip'] and s['status']['peers'])" "$S")" = True ] && break; sleep 1; done
[ "$(J "s['running']" "$S")" = True ] && ok "mobile core runs on utun" || bad "core not running"
MOVL=$(J "s['status']['overlay_ip']" "$S")
EOVL=$(J "next(p['overlay_ip'] for p in s['status']['peers'] if p['name']=='echopeer')" "$S")
echo "utun peer $MOVL, echopeer $EOVL"
grep -q "configure" "$W/utun.log" && ok "utun created and configured" || bad "no utun"
UT=$(grep -o "on utun[0-9]*" "$W/utun.log" | head -1 | cut -d' ' -f2)
ifconfig "$UT" 2>/dev/null | grep -q "inet $MOVL" && ok "$UT has $MOVL" || bad "utun address"
route -n get "$EOVL" 2>/dev/null | grep -q "interface: $UT" && ok "route to the overlay via $UT" || bad "no route via utun"

P=none
for _ in $(seq 20); do
	P=$(J "next((p['path'] for p in s['status']['peers'] if p['name']=='echopeer'),'none')" "$S")
	[ "$P" = direct ] && break
	sleep 1
done
[ "$P" = direct ] && ok "direct path to echopeer" || bad "path is $P"
PINGOK=0
for _ in 1 2 3 4 5 6 7 8; do ping -c 2 -t 3 "$EOVL" > "$W/ping.txt" 2>&1 && { PINGOK=1; break; }; sleep 1; done
[ $PINGOK = 1 ] && ok "ping through the utun (header in and out)" || { cat "$W/ping.txt"; bad "ping $EOVL"; }

if [ $FAIL -gt 0 ]; then
	echo "--- utun log"; tail -n 40 "$W/utun.log"
	echo "--- echo log"; tail -n 20 "$W/echo.log"
fi
echo "apple utun: $PASS passed, $FAIL failed"
[ $FAIL -eq 0 ]

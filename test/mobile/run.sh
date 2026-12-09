#!/usr/bin/env bash
# core/mobile end-to-end test on Linux (root): server and a Linux peer on
# this host, the mobile core (test/mobile/mobilepeer) in a network namespace.
# Checks a direct path and pings both ways.
#   sudo BIN=$PWD/bin ./test/mobile/run.sh
set -uo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BIN=${BIN:-$ROOT/bin}
W=/tmp/spvpn-mobile
NS=spm
GW=172.31.0.1
IP=172.31.0.2
PORT=18090
PASS=0
FAIL=0
ok()  { echo "PASS: $*"; PASS=$((PASS+1)); }
bad() { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
die() { echo "ERROR: $*"; exit 1; }
API() { python3 "$ROOT/test/e2e/api.py" "http://127.0.0.1:$PORT" "$@"; }
retry() { local i; for i in 1 2 3 4 5 6 7 8; do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }

cleanup() {
	for p in ${PIDS:-}; do kill "$p" 2>/dev/null; done
	wait 2>/dev/null
	ip netns del $NS 2>/dev/null
	ip link del spm-h 2>/dev/null
}
trap cleanup EXIT
cleanup
rm -rf "$W" /tmp/spvpn-e2e && mkdir -p "$W/m" /tmp/spvpn-e2e

ip netns add $NS
ip link add spm-h type veth peer name spm-n
ip link set spm-n netns $NS
ip addr add $GW/24 dev spm-h && ip link set spm-h up
ip netns exec $NS ip addr add $IP/24 dev spm-n
ip netns exec $NS ip link set spm-n up
ip netns exec $NS ip link set lo up

cat > "$W/server.yaml" <<YAML
listen: "0.0.0.0:$PORT"
db_path: "$W/spvpn.db"
stun_listen: "0.0.0.0:3479"
turn_public_ip: "$GW"
turn_min_port: 49500
turn_max_port: 49550
YAML
"$BIN/spvpn-server" -config "$W/server.yaml" > "$W/server.log" 2>&1 & PIDS="$!"
for _ in $(seq 50); do curl -sf "http://127.0.0.1:$PORT/api/health" >/dev/null && break; sleep 0.2; done
API login admin admin && API password admin 'mobile-test-pass' || die "admin"
KEY=$(API authkey) || die "authkey"
API rule '*' '*' >/dev/null || die "rule"

"$BIN/spvpn" login --state "$W/host.json" --server "http://$GW:$PORT" --authkey "$KEY" --hostname hostpeer >/dev/null || die "host login"
"$BIN/spvpn" daemon --state "$W/host.json" --socket "$W/host.sock" --tun sphm0 --port 41710 > "$W/host.log" 2>&1 & PIDS="$PIDS $!"

ip netns exec $NS "$BIN/mobilepeer" -state-dir "$W/m" -server "http://$GW:$PORT" -authkey "$KEY" \
	-hostname mobile -status "$W/m/status.json" > "$W/mobile.log" 2>&1 & PIDS="$PIDS $!"

mstat() { python3 -c "import json,sys;s=json.load(open('$W/m/status.json'));print(eval(sys.argv[1]))" "$1" 2>/dev/null; }
for _ in $(seq 20); do [ "$(mstat "s['running'] and bool(s['status']['overlay_ip'])")" = True ] && break; sleep 1; done
[ "$(mstat "s['running']")" = True ] && ok "mobile core runs" || bad "mobile core not running"
MOVL=$(mstat "s['status']['overlay_ip']")
HOVL=$("$BIN/spvpn" status --json --socket "$W/host.sock" | python3 -c "import json,sys;print(json.load(sys.stdin)['overlay_ip'])")
echo "mobile $MOVL, host $HOVL"
grep -q "configure" "$W/mobile.log" && ok "Platform.Configure gave a tunnel" || bad "no Configure call"

P=missing
for _ in $(seq 20); do
	P=$(mstat "next((p['path'] for p in s['status']['peers'] if p['name']=='hostpeer'),'missing')")
	[ "$P" = direct ] && break
	sleep 1
done
[ "$P" = direct ] && ok "mobile -> host direct path" || bad "mobile -> host path is $P"
retry ping -c 2 -W 2 "$MOVL" && ok "host pings mobile ($MOVL)" || bad "host -> mobile ping"
retry ip netns exec $NS ping -c 2 -W 2 "$HOVL" && ok "mobile pings host ($HOVL)" || bad "mobile -> host ping"

if [ $FAIL -gt 0 ]; then
	echo "--- mobile log"; tail -n 40 "$W/mobile.log"
	echo "--- host log"; tail -n 20 "$W/host.log"
fi
echo "mobile core: $PASS passed, $FAIL failed"
[ $FAIL -eq 0 ]

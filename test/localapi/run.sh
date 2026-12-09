#!/usr/bin/env bash
# core/localapi end-to-end test on Linux (root). The Windows peer uses the
# same service and API. A Linux peer on this host; lapeer in a namespace.
# Checks login, up, down, logout over the local API, and pings.
#   sudo BIN=$PWD/bin ./test/localapi/run.sh
set -uo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
BIN=${BIN:-$ROOT/bin}
W=/tmp/spvpn-localapi
NS=spl
GW=172.31.1.1
IP=172.31.1.2
PORT=18091
PASS=0
FAIL=0
ok()  { echo "PASS: $*"; PASS=$((PASS+1)); }
bad() { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
die() { echo "ERROR: $*"; exit 1; }
export SPVPN_COOKIES=$W/cookies.txt
API() { python3 "$ROOT/test/e2e/api.py" "http://127.0.0.1:$PORT" "$@"; }
retry() { local i; for i in 1 2 3 4 5 6 7 8; do "$@" >/dev/null 2>&1 && return 0; sleep 1; done; return 1; }
# Local API inside the namespace.
LA() { local m=$1 p=$2; shift 2; ip netns exec $NS curl -s -m 60 -X "$m" -H "X-SPVPN-Token: $(cat "$W/la/localapi.token")" "http://127.0.0.1:41112$p" "$@"; }
J() { python3 -c "import json,sys;d=json.load(sys.stdin);print(eval(sys.argv[1]))" "$1" 2>/dev/null; }

cleanup() {
	for p in ${PIDS:-}; do kill "$p" 2>/dev/null; done
	wait 2>/dev/null
	ip netns del $NS 2>/dev/null
	ip link del spl-h 2>/dev/null
}
trap cleanup EXIT
cleanup
rm -rf "$W" && mkdir -p "$W/la"

ip netns add $NS
ip link add spl-h type veth peer name spl-n
ip link set spl-n netns $NS
ip addr add $GW/24 dev spl-h && ip link set spl-h up
ip netns exec $NS ip addr add $IP/24 dev spl-n
ip netns exec $NS ip link set spl-n up
ip netns exec $NS ip link set lo up

cat > "$W/server.yaml" <<YAML
listen: "0.0.0.0:$PORT"
db_path: "$W/spvpn.db"
stun_listen: "0.0.0.0:3480"
turn_public_ip: "$GW"
turn_min_port: 49560
turn_max_port: 49600
YAML
"$BIN/spvpn-server" -config "$W/server.yaml" > "$W/server.log" 2>&1 & PIDS="$!"
for _ in $(seq 50); do curl -sf "http://127.0.0.1:$PORT/api/health" >/dev/null && break; sleep 0.2; done
API login admin admin && API password admin 'localapi-test-pass' || die "admin"
KEY=$(API authkey) || die "authkey"
API rule '*' '*' >/dev/null || die "rule"

"$BIN/spvpn" login --state "$W/host.json" --server "http://$GW:$PORT" --authkey "$KEY" --hostname hostpeer >/dev/null || die "host login"
"$BIN/spvpn" daemon --state "$W/host.json" --socket "$W/host.sock" --tun splh0 --port 41711 > "$W/host.log" 2>&1 & PIDS="$PIDS $!"

ip netns exec $NS "$BIN/lapeer" -dir "$W/la" > "$W/lapeer.log" 2>&1 & PIDS="$PIDS $!"
for _ in $(seq 50); do [ -s "$W/la/localapi.token" ] && LA GET /status >/dev/null && break; sleep 0.2; done

[ "$(ip netns exec $NS curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:41112/status)" = 401 ] && ok "no token: 401" || bad "no token accepted"
[ "$(LA GET /status | J "d['enrolled']")" = False ] && ok "status: not enrolled" || bad "status before login"

OUT=$(LA POST /login -d "{\"server\":\"http://$GW:$PORT\",\"authkey\":\"$KEY\",\"hostname\":\"lapeer\"}")
[ "$(echo "$OUT" | J "d['approved']")" = True ] && ok "login over the local API" || bad "login: $OUT"

ovl() { LA GET /status | J "d['status']['overlay_ip'] if d.get('status') else ''"; }
for _ in $(seq 20); do [ -n "$(ovl)" ] && break; sleep 1; done
LOVL=$(ovl)
HOVL=$("$BIN/spvpn" status --json --socket "$W/host.sock" | J "d['overlay_ip']")
echo "lapeer $LOVL, host $HOVL"
[ -n "$LOVL" ] && ok "tunnel up after login" || bad "no overlay IP"
retry ping -c 2 -W 2 "$LOVL" && ok "host pings lapeer" || bad "host -> lapeer ping"
retry ip netns exec $NS ping -c 2 -W 2 "$HOVL" && ok "lapeer pings host" || bad "lapeer -> host ping"

LA POST /down >/dev/null
[ "$(LA GET /status | J "d['running']")" = False ] && ok "down: not running" || bad "still running after down"
ip netns exec $NS ip link show spl0 >/dev/null 2>&1 && bad "TUN still there after down" || ok "down: TUN removed"
[ "$(J "d['want_up']" < "$W/la/prefs.json")" = False ] && ok "down kept in prefs" || bad "prefs after down"

LA POST /up >/dev/null
for _ in $(seq 20); do [ -n "$(ovl)" ] && break; sleep 1; done
retry ip netns exec $NS ping -c 2 -W 2 "$HOVL" && ok "up again: ping works" || bad "ping after up"

LA POST /logout >/dev/null
ST=$(LA GET /status)
[ "$(echo "$ST" | J "d['enrolled'] or d['running']")" = False ] && ok "logout: not enrolled, not running" || bad "logout: $ST"
[ ! -e "$W/la/private/state.json" ] && ok "logout: state removed" || bad "state file left"
[ -n "$(LA GET /logs | J "len(d['lines'])")" ] && ok "logs" || bad "logs"

if [ $FAIL -gt 0 ]; then
	echo "--- lapeer log"; tail -n 40 "$W/lapeer.log"
	echo "--- host log"; tail -n 20 "$W/host.log"
fi
echo "local API: $PASS passed, $FAIL failed"
[ $FAIL -eq 0 ]

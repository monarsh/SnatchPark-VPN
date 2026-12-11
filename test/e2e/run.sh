#!/usr/bin/env bash
# End-to-end test in Linux network namespaces (run as root).
#
#            203.0.113.0/24 ("internet", bridge in ns inet)
#   srv .1        nat1 .11      nat2 .12 cone nat3 .13        rA .21        rB .22
#   control,      |             |             | UDP blocked   |             |
#   STUN, TURN    p1 (admin)    p2 (field)    p3 (relay only) hA 10.1.1.1   hB 10.1.1.1
#
#   nat4 .14: hard NAT (new port per destination) with NAT-PMP -> p4
#
# System A and System B both use 10.0.0.0/8 and the same host address.
# Checks: NAT traversal (p1<->p2 direct), relay (p1<->p3), port mapping
# (p1<->p4 direct through a hard NAT, via NAT-PMP), both sites reachable
# from admins and field peers, A and B isolated, deny by default.
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
W=/tmp/spvpn-e2e
BIN=${BIN:-$W/bin}
NS="inet srv nat1 nat2 nat3 nat4 p1 p2 p3 p4 rA rB hA hB"
PASS=0
FAIL=0

cleanup() {
  for n in $NS; do
    ip netns pids "$n" 2>/dev/null | xargs -r kill 2>/dev/null || true
  done
  sleep 0.5
  for n in $NS; do ip netns del "$n" 2>/dev/null || true; done
}
trap cleanup EXIT

ok()   { echo "PASS: $*"; PASS=$((PASS+1)); }
bad()  { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
x()    { ip netns exec "$@"; }

cleanup
rm -rf "$W"; mkdir -p "$W" "$BIN"
if [ ! -x "$BIN/spvpn" ]; then
  (cd "$ROOT" && go build -o "$BIN/spvpn" ./clients/linux/cmd/spvpn && go build -o "$BIN/spvpn-server" ./server/cmd/spvpn-server)
fi
[ -x "$BIN/pmpd" ] || (cd "$ROOT" && go build -o "$BIN/pmpd" ./test/e2e/pmpd)

for n in $NS; do ip netns add "$n"; x "$n" ip link set lo up; done
x inet ip link add br0 type bridge
x inet ip link set br0 up

# wire NS IFACE [ADDR] — a veth from ns inet's bridge to NS.
wan() {
  local ns=$1 addr=$2
  ip link add "w-$ns" netns inet type veth peer name wan netns "$ns"
  x inet ip link set "w-$ns" master br0 up
  x "$ns" ip addr add "$addr/24" dev wan
  x "$ns" ip link set wan up
}
# lan A B ADDR_A ADDR_B PREFIX — a point-to-point LAN between two namespaces.
lan() {
  ip link add lan netns "$1" type veth peer name lan netns "$2"
  x "$1" ip addr add "$3/$5" dev lan; x "$1" ip link set lan up
  x "$2" ip addr add "$4/$5" dev lan; x "$2" ip link set lan up
}

wan srv 203.0.113.1
for i in 1 2 3 4; do
  wan "nat$i" "203.0.113.1$i"
  lan "nat$i" "p$i" "192.168.$i.1" "192.168.$i.2" 24
  x "p$i" ip route add default via "192.168.$i.1"
  x "nat$i" sysctl -qw net.ipv4.ip_forward=1
  x "nat$i" nft -f - <<EOF
table ip nat {
  chain post {
    type nat hook postrouting priority 100;
    oifname "wan" masquerade
  }
}
EOF
done
# nat2 is a full-cone NAT (endpoint-independent filtering, like many home
# routers): UDP to its port 41641 goes to p2. nat1 stays a port-restricted
# Linux NAT, so p1 must punch its own NAT first.
x nat2 nft -f - <<'EOF'
table ip cone {
  chain pre {
    type nat hook prerouting priority -100;
    iifname "wan" udp dport 41641 dnat to 192.168.2.2:41641
  }
}
EOF
# nat3 lets UDP reach only the server: no direct path, relay only.
x nat3 nft -f - <<'EOF'
table ip f {
  chain filt {
    type filter hook forward priority 0; policy accept;
    iifname "lan" ip protocol udp ip daddr != 203.0.113.1 drop
    iifname "wan" ip protocol udp ip saddr != 203.0.113.1 drop
  }
}
EOF
# nat4 is a hard NAT: a new random port for each destination, so a hole
# punch cannot work. Its NAT-PMP service (pmpd) forwards the port p4 asks for.
x nat4 nft flush ruleset
x nat4 nft -f - <<'EOF'
table ip nat {
  chain post {
    type nat hook postrouting priority 100;
    oifname "wan" masquerade random
  }
}
EOF
x nat4 "$BIN/pmpd" -listen 192.168.4.1:5351 -ext 203.0.113.14 > "$W/pmpd.log" 2>&1 &
wan rA 203.0.113.21
wan rB 203.0.113.22

lan rA hA 10.0.0.1 10.1.1.1 8
lan rB hB 10.0.0.1 10.1.1.1 8
# Hosts send everything to their router (to try to cross sites).
x hA ip route add default via 10.0.0.1
x hB ip route add default via 10.0.0.1

# Site hosts serve their name.
mkdir -p "$W/www-A" "$W/www-B"
echo A > "$W/www-A/id.txt"; echo B > "$W/www-B/id.txt"
x hA python3 -m http.server 8000 --bind 10.1.1.1 --directory "$W/www-A" >/dev/null 2>&1 &
x hB python3 -m http.server 8000 --bind 10.1.1.1 --directory "$W/www-B" >/dev/null 2>&1 &

# Control server.
cat > "$W/server.yaml" <<EOF
listen: ":8080"
db_path: "$W/server.db"
stun_listen: ":3478"
turn_public_ip: "203.0.113.1"
idle_minutes: 0
EOF
x srv "$BIN/spvpn-server" -config "$W/server.yaml" > "$W/server.log" 2>&1 &
URL=http://203.0.113.1:8080
for _ in $(seq 50); do x p1 python3 -c "import urllib.request;urllib.request.urlopen('$URL/api/health',timeout=1)" 2>/dev/null && break; sleep 0.2; done

API() { x p1 python3 "$ROOT/test/e2e/api.py" "$URL" "$@"; }
API login admin admin
API password admin 'e2e-admin-pass'
KEY=$(API authkey)
FIELD=$(API authkey field)

enroll() { # ns key
  mkdir -p "$W/$1"
  x "$1" "$BIN/spvpn" login --state "$W/$1/state.json" --server "$URL" --authkey "$2" --hostname "$1" >/dev/null
  x "$1" "$BIN/spvpn" daemon --state "$W/$1/state.json" --socket "$W/$1/sock" > "$W/$1/log" 2>&1 &
}
enroll p1 "$KEY"
enroll p2 "$FIELD"
enroll p3 "$KEY"
enroll p4 "$KEY"
enroll rA "$KEY"
enroll rB "$KEY"

SA=$(API site "System A")
SB=$(API site "System B")
MA=$(API subnet "$SA" 10.0.0.0/8 ra)
MB=$(API subnet "$SB" 10.0.0.0/8 rb)
echo "System A 10.0.0.0/8 -> $MA ; System B 10.0.0.0/8 -> $MB"
[ "$MA" != "$MB" ] && ok "sites got different mapped ranges" || bad "mapped ranges equal"
G=$(API group admins p1)
API rule "group:$G,tag:field" "site:$SA,site:$SB" >/dev/null
API rule "peer:p2" "peer:p1" >/dev/null
API rule "peer:p3" "peer:p1" >/dev/null
API rule "peer:p4" "peer:p1" >/dev/null
API operator-check >/dev/null && ok "operator cannot read users" || bad "operator role"

addr() { python3 -c "import ipaddress,sys;n=ipaddress.ip_network(sys.argv[1]);print(n.network_address+int(ipaddress.ip_address('10.1.1.1'))-int(ipaddress.ip_address('10.0.0.0')))" "$1"; }
HA=$(addr "$MA"); HB=$(addr "$MB")
# fetch retries: the first packets can wait for the hole punch (relay is the last option).
fetch() { local i; for i in 1 2 3 4 5; do x "$1" python3 -c "import urllib.request,sys;print(urllib.request.urlopen('http://$2:8000/id.txt',timeout=3).read().decode().strip())" 2>/dev/null && return; done; echo "-"; }
ovl() { x "$1" "$BIN/spvpn" status --json --socket "$W/$1/sock" | python3 -c "import json,sys;print(json.load(sys.stdin)['overlay_ip'])"; }

# Wait for the network to settle.
for _ in $(seq 60); do [ "$(fetch p1 "$HA")" = A ] && break; sleep 1; done

[ "$(fetch p1 "$HA")" = A ] && ok "admin p1 reaches System A host ($HA)" || bad "admin p1 -> System A"
[ "$(fetch p1 "$HB")" = B ] && ok "admin p1 reaches System B host ($HB)" || bad "admin p1 -> System B"
[ "$(fetch p2 "$HA")" = A ] && ok "field p2 reaches System A host" || bad "field p2 -> System A"
[ "$(fetch p2 "$HB")" = B ] && ok "field p2 reaches System B host" || bad "field p2 -> System B"
[ "$(fetch p3 "$HA")" = - ] && ok "p3 (no rule) cannot reach System A" || bad "p3 reached System A"

P1=$(ovl p1)
x p2 ping -c 2 -W 2 "$P1" >/dev/null && ok "p2 pings p1 (rule p2 -> p1)" || bad "p2 -> p1"
x p3 ping -c 2 -W 3 "$P1" >/dev/null && ok "p3 pings p1 through the relay" || bad "p3 -> p1"
P2=$(ovl p2)
x p1 ping -c 1 -W 2 "$P2" >/dev/null && bad "p1 opened a connection to p2 (one-way rule)" || ok "p1 cannot open to p2 (one-way rule)"

# Isolation: hosts of one site cannot reach the other site.
x hA ping -c 1 -W 2 "$HB" >/dev/null && bad "System A reached System B" || ok "System A cannot reach System B"
x hB ping -c 1 -W 2 "$HA" >/dev/null && bad "System B reached System A" || ok "System B cannot reach System A"
x rA ping -c 1 -W 2 "$HB" >/dev/null 2>&1 && bad "router A reached System B" || ok "router A cannot reach System B"
x rA ip route add "$MB" dev spvpn0 2>/dev/null || true
x rA ping -c 1 -W 2 "$HB" >/dev/null && bad "router A reached System B with a forced route" || ok "router A blocked even with a forced route"

path() { x "$1" "$BIN/spvpn" status --json --socket "$W/$1/sock" | python3 -c "import json,sys;s=json.load(sys.stdin);print(next((p['path'] for p in s['peers'] if p['name']==sys.argv[1]),'missing'))" "$2"; }
# Paths: p1<->p2 direct through two NATs, p1<->p3 relayed.
for _ in $(seq 30); do [ "$(path p1 p2)" = direct ] && break; sleep 1; done
[ "$(path p1 p2)" = direct ] && ok "p1 -> p2 direct (through NAT and cone NAT)" || bad "p1 -> p2 path is $(path p1 p2)"
[ "$(path p1 p3)" = relay ] && ok "p1 -> p3 through the TURN relay" || bad "p1 -> p3 path is $(path p1 p3)"
[ "$(path p1 ra)" = direct ] && ok "p1 -> router A direct" || bad "p1 -> ra path is $(path p1 ra)"

# Port mapping: p4 is behind a hard NAT; NAT-PMP on its router gives it a
# fixed public port, and p1 reaches p4 directly on that port.
pmap() { x p4 "$BIN/spvpn" status --json --socket "$W/p4/sock" | python3 -c "import json,sys;print(json.load(sys.stdin).get('port_map',''))"; }
paddr() { x "$1" "$BIN/spvpn" status --json --socket "$W/$1/sock" | python3 -c "import json,sys;s=json.load(sys.stdin);print(next((p.get('addr','') for p in s['peers'] if p['name']==sys.argv[1]),''))" "$2"; }
for _ in $(seq 30); do [ "$(pmap)" = "nat-pmp 203.0.113.14:41641" ] && break; sleep 1; done
[ "$(pmap)" = "nat-pmp 203.0.113.14:41641" ] && ok "p4 got a NAT-PMP port mapping on its router" || bad "p4 port map is '$(pmap)'"
x p4 ping -c 2 -W 3 "$P1" >/dev/null || true
for _ in $(seq 30); do [ "$(path p1 p4)" = direct ] && break; sleep 1; done
[ "$(path p1 p4)" = direct ] && [ "$(paddr p1 p4)" = 203.0.113.14:41641 ] \
  && ok "p1 -> p4 direct through a hard NAT, on the mapped port" \
  || bad "p1 -> p4 path is $(path p1 p4) via $(paddr p1 p4)"

# spvpn netcheck: UDP and the public address from the server's STUN, and the
# NAT-PMP service on p4's router.
NC1=$(x p1 "$BIN/spvpn" netcheck --json --no-public-stun --socket "$W/p1/sock" | python3 -c "import json,sys;r=json.load(sys.stdin);print(r['udp'],r.get('ipv4','').split(':')[0])")
[ "$NC1" = "True 203.0.113.11" ] && ok "netcheck on p1: UDP and public IPv4 203.0.113.11" || bad "netcheck on p1: $NC1"
NC4=$(x p4 "$BIN/spvpn" netcheck --json --no-public-stun --socket "$W/p4/sock" | python3 -c "import json,sys;r=json.load(sys.stdin);print(','.join(r['port_mapping']),r.get('port_map_external',''))")
[ "$NC4" = "NAT-PMP 203.0.113.14" ] && ok "netcheck on p4: router offers NAT-PMP (WAN 203.0.113.14)" || bad "netcheck on p4: $NC4"

# Optional: web UI screenshots with this live data (docs/manual.md).
if [ -n "${SPVPN_SHOTS:-}" ]; then
  mkdir -p "$SPVPN_SHOTS"
  x p1 env NODE_PATH="$(npm root -g)" node "$ROOT/test/ui/shots.mjs" "$URL" admin e2e-admin-pass "$SPVPN_SHOTS" || echo "screenshots failed"
fi

echo
echo "Result: $PASS passed, $FAIL failed"
if [ "$FAIL" -gt 0 ]; then
  for f in server pmpd p1 p2 p3 p4 rA rB; do echo "--- $f log"; tail -n 25 "$W/$f/log" 2>/dev/null || tail -n 25 "$W/$f.log"; done
  exit 1
fi

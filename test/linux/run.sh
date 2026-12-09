#!/usr/bin/env bash
# Linux daemon socket test: everyone reads the status; only root and the
# group "snatchpark" change the tunnel. Needs root (creates two test users).
set -u
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
W=$(mktemp -d /tmp/spvpn-linux.XXXX)
chmod 755 "$W"
BIN=${BIN:-$W/bin}
pass=0 fail=0
check() { if eval "$2" >/dev/null 2>&1; then echo "PASS: $1"; pass=$((pass+1)); else echo "FAIL: $1"; fail=$((fail+1)); fi; }
if [ ! -x "$BIN/spvpn" ]; then mkdir -p "$BIN"; (cd "$ROOT" && go build -o "$BIN/spvpn" ./clients/linux/cmd/spvpn); fi
cp "$BIN/spvpn" "$W/spvpn"; chmod 755 "$W/spvpn"
S=$W/run/spvpn.sock
getent group snatchpark >/dev/null || groupadd snatchpark
id spvtest_out >/dev/null 2>&1 || useradd -M spvtest_out
id spvtest_op >/dev/null 2>&1 || useradd -M -G snatchpark spvtest_op
cleanup() { kill "$DPID" 2>/dev/null; wait "$DPID" 2>/dev/null; userdel spvtest_out 2>/dev/null; userdel spvtest_op 2>/dev/null; rm -rf "$W"; }
trap cleanup EXIT
as() { local u=$1; shift; runuser -u "$u" -- "$W/spvpn" "$@" --socket "$S"; }

mkdir -p "$W/state"
"$W/spvpn" daemon --state "$W/state/state.json" --socket "$S" --tun spvtest0 > "$W/daemon.log" 2>&1 &
DPID=$!
for _ in $(seq 50); do [ -S "$S" ] && break; sleep 0.1; done

check "socket exists with mode 666" '[ "$(stat -c %a "$S")" = 666 ]'
check "root reads the status" '"$W/spvpn" status --socket "$S" | grep -q "not enrolled"'
check "status --json fails while the tunnel is down" '! "$W/spvpn" status --json --socket "$S"'
check "outside user reads the status" 'as spvtest_out status | grep -q "not enrolled"'
check "outside user reads the logs" 'as spvtest_out logs'
check "outside user cannot stop the tunnel" '! as spvtest_out down'
check "refusal names the group" 'as spvtest_out down 2>&1 | grep -q "usermod -aG snatchpark"'
check "outside user cannot log in" '! as spvtest_out login --server http://127.0.0.1:1 --authkey x'
check "group member stops the tunnel" 'as spvtest_op down'
check "want_up is saved as false" 'grep -q "\"want_up\": *false" "$W/state/prefs.json"'
check "group member passes the check for up (not enrolled yet)" 'as spvtest_op up 2>&1 | grep -q "not enrolled"'
check "root stops the tunnel" '"$W/spvpn" down --socket "$S"'
kill "$DPID"; wait "$DPID" 2>/dev/null
check "daemon removes the socket on exit" '[ ! -e "$S" ]'

echo; echo "Result: $pass passed, $fail failed"
[ "$fail" = 0 ]

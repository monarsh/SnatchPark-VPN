#!/usr/bin/env bash
# GUI smoke test: start the spvpn daemon (root, not enrolled) and the Flutter
# Linux app under Xvfb. The app must stay up and draw the sign-in screen.
# Usage (inside xvfb-run): test/linux/gui-smoke.sh BUNDLE_DIR SPVPN_BIN OUT_DIR
set -u
BUNDLE=$1 SPVPN=$2 OUT=$3
mkdir -p "$OUT"
W=$(mktemp -d); chmod 755 "$W"
S=$W/spvpn.sock
sudo "$SPVPN" daemon --state "$W/state.json" --socket "$S" --tun spvsmoke0 > "$OUT/daemon.log" 2>&1 &
for _ in $(seq 50); do [ -S "$S" ] && break; sleep 0.1; done
SPVPN_SOCKET=$S "$BUNDLE/spvpn-gui" > "$OUT/gui.log" 2>&1 &
GUI=$!
sleep 20
fail=0
if kill -0 "$GUI" 2>/dev/null; then echo "PASS: the app runs after 20 s"; else echo "FAIL: the app exited"; fail=1; fi
import -window root "$OUT/screen.png" && colors=$(identify -format %k "$OUT/screen.png") || colors=0
if [ "$colors" -gt 50 ]; then echo "PASS: the window draws ($colors colors)"; else echo "FAIL: the screen is blank ($colors colors)"; fail=1; fi
xwininfo -root -tree | grep -q '"SnatchPark VPN"' && echo "PASS: the window title is SnatchPark VPN" || { echo "FAIL: no window SnatchPark VPN"; fail=1; }
kill "$GUI" 2>/dev/null; sudo pkill -f "spvpn daemon --state $W" ; sleep 1
cat "$OUT/gui.log"
exit $fail

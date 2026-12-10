#!/usr/bin/env bash
# Live test against a real SnatchPark server: a Linux peer (this machine,
# package spvpn, already signed in) and the Android app in an emulator.
# Env: SPVPN_LIVE_SERVER, SPVPN_LIVE_AUTHKEY, APK, OUT. Needs adb and sudo.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
NAME="gh-android-${GITHUB_RUN_ID:-local}"
LNAME="gh-linux-${GITHUB_RUN_ID:-local}"
mkdir -p "$OUT"
PASS=0 FAIL=0
ok()  { echo "PASS: $1"; PASS=$((PASS+1)); echo "- ✅ $1" >> "$OUT/summary.md"; }
bad() { echo "FAIL: $1"; FAIL=$((FAIL+1)); echo "- ❌ $1" >> "$OUT/summary.md"; }
peer() { # field of the peer NAME in the Linux status: path, online, overlay_ip
  spvpn status --json 2>/dev/null | python3 -c "import json,sys;s=json.load(sys.stdin);p=[x for x in s['peers'] if x['name']==sys.argv[1]];print(p[0].get(sys.argv[2],'') if p else '')" "$1" "$2"
}

adb wait-for-device
adb install -r "$APK" >/dev/null && ok "Android: app installed" || bad "Android: install"
adb shell appops set com.snatchpark.spvpn ACTIVATE_VPN allow || true

AIP=$(python3 "$HERE/android_ui.py" signin "$SPVPN_LIVE_SERVER" "$SPVPN_LIVE_AUTHKEY" "$NAME" "$OUT" | tail -n 1)
if [[ $AIP =~ ^[0-9.]+$ ]]; then ok "Android: signed in and connected, overlay IP $AIP"; else
  bad "Android: sign in and connect ($AIP)"
  case "$AIP" in *already\ used*) echo "- ℹ️ The auth key is one-use. The Linux peer used it. Make a **reusable** key with tag \`livetest\` and put it in the secret SPVPN_LIVE_AUTHKEY." >> "$OUT/summary.md";; esac
fi
LIP=$(spvpn status --json | python3 -c "import json,sys;print(json.load(sys.stdin)['overlay_ip'])")
echo "Linux overlay IP: $LIP"

for _ in $(seq 60); do [ "$(peer "$NAME" online)" = True ] && break; sleep 2; done
[ "$(peer "$NAME" online)" = True ] && ok "Linux sees $NAME online" || bad "Linux does not see $NAME online (access rule tag:livetest → tag:livetest?)"

# Without the Android tunnel, the emulator's ping to $LIP goes to this
# machine's own tunnel address and gets a reply: that is no proof. So ping
# only when Android has an overlay IP.
if [[ $AIP =~ ^[0-9.]+$ ]]; then
  if ping -c 5 -W 3 "$AIP" > "$OUT/ping-linux-to-android.txt" 2>&1; then ok "Linux pings Android ($AIP)"; else bad "Linux pings Android ($AIP)"; fi
  if adb shell ping -c 5 -W 3 "$LIP" > "$OUT/ping-android-to-linux.txt" 2>&1; then ok "Android pings Linux ($LIP)"; else bad "Android pings Linux ($LIP)"; fi
  tail -n 2 "$OUT"/ping-*.txt
else
  bad "Pings not run: Android has no overlay IP"
fi

P=$(peer "$NAME" path); L=$(peer "$NAME" latency_ms)
echo "- Path Linux → Android: **${P:-none}**, latency ${L:-?} ms" >> "$OUT/summary.md"
python3 "$HERE/android_ui.py" page Peers "$OUT" || true
python3 "$HERE/android_ui.py" page Status "$OUT" || true
spvpn status > "$OUT/linux-status.txt" 2>&1 || true
adb logcat -d -s spvpn:* > "$OUT/android-logcat.txt" 2>&1 || true

echo; echo "Result: $PASS passed, $FAIL failed"
[ "$FAIL" = 0 ]

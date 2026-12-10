#!/usr/bin/env python3
"""Drives the SnatchPark VPN Android app in an emulator through adb.

  android_ui.py signin SERVER KEY NAME OUT_DIR   sign in and connect; prints the overlay IP
  android_ui.py page NAME OUT_DIR                open Status, Peers or Settings, take a screenshot
  android_ui.py shot NAME OUT_DIR                take a screenshot

Uses `uiautomator dump`: Flutter shows its widgets there as accessibility
nodes. Never prints the auth key.
"""
import re
import shlex
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

PKG = "com.snatchpark.spvpn"


def adb(*args, out=False):
    r = subprocess.run(["adb", *args], capture_output=True, text=not out, timeout=60)
    return r.stdout


def shell(cmd):
    return adb("shell", cmd)


def dump():
    for _ in range(3):
        shell("uiautomator dump /sdcard/ui.xml >/dev/null 2>&1")
        xml = shell("cat /sdcard/ui.xml")
        if xml.strip().startswith("<?xml"):
            try:
                return ET.fromstring(xml)
            except ET.ParseError:
                pass
        time.sleep(1)
    return ET.fromstring("<hierarchy/>")


def nodes(root):
    for n in root.iter("node"):
        m = re.match(r"\[(\d+),(\d+)\]\[(\d+),(\d+)\]", n.get("bounds", ""))
        if not m:
            continue
        x1, y1, x2, y2 = map(int, m.groups())
        label = (n.get("text") or "") + "\n" + (n.get("content-desc") or "")
        yield n, label, ((x1 + x2) // 2, (y1 + y2) // 2), (y1, x1)


def find(pred, timeout=60):
    end = time.time() + timeout
    while time.time() < end:
        for n, label, center, _ in nodes(dump()):
            if pred(n, label):
                return n, label, center
        time.sleep(1)
    return None


def has_label(text):
    return lambda n, label: text in [s.strip() for s in label.split("\n")]


def tap(c):
    shell(f"input tap {c[0]} {c[1]}")
    time.sleep(0.8)


def type_text(s):
    # `input text` needs %s for spaces; quote the rest for the device shell.
    shell("input text " + shlex.quote(s.replace(" ", "%s")))
    time.sleep(0.5)


def shot(name, out):
    with open(f"{out}/{name}.png", "wb") as f:
        f.write(adb("exec-out", "screencap", "-p", out=True))


def fail(msg, out):
    shot("failure", out)
    print("FAIL:", msg)
    sys.exit(1)


def edit_texts():
    fields = [(pos, c) for n, _, c, pos in nodes(dump()) if n.get("class") == "android.widget.EditText"]
    return [c for _, c in sorted(fields)]


def signin(server, key, name, out):
    shell(f"am start -n {PKG}/.MainActivity")
    end = time.time() + 120
    while len(edit_texts()) < 3:
        if time.time() > end:
            fail("the sign-in screen did not show 3 text fields", out)
        time.sleep(2)
    shot("android-1-start", out)
    for i, value in enumerate([server, key, name]):
        tap(edit_texts()[i])
        type_text(value)
    shell("input keyevent 111")  # hide the keyboard
    time.sleep(1)
    shot("android-2-filled", out)
    b = find(has_label("Sign in"), 20)
    if not b:
        fail("no Sign in button", out)
    tap(b[2])
    # Either the status page (Connect button) or an error under the fields.
    r = find(lambda n, l: has_label("Connect")(n, l) or "control:" in l or "error" in l.lower(), 60)
    if not r or not has_label("Connect")(r[0], r[1]):
        fail("sign-in failed: " + (r[1].strip() if r else "no answer in 60 s"), out)
    shot("android-3-signed-in", out)
    tap(r[2])
    # The VPN consent dialog shows when appops did not pre-allow it.
    ok = find(lambda n, l: n.get("package") == "com.android.vpndialogs" and has_label("OK")(n, l), 8)
    if ok:
        tap(ok[2])
    ip = find(lambda n, l: re.search(r"\b100\.\d+\.\d+\.\d+\b", l) is not None, 90)
    if not ip:
        fail("no overlay IP after Connect", out)
    shot("android-4-connected", out)
    print(re.search(r"\b(\d+\.\d+\.\d+\.\d+)\b", ip[1]).group(1))


def page(name, out):
    p = find(has_label(name), 20)
    if not p:
        fail(f"no {name} tab", out)
    tap(p[2])
    time.sleep(2)
    shot(f"android-page-{name.lower()}", out)


if __name__ == "__main__":
    cmd = sys.argv[1]
    if cmd == "signin":
        signin(*sys.argv[2:6])
    elif cmd == "page":
        page(*sys.argv[2:4])
    elif cmd == "shot":
        shot(*sys.argv[2:4])
    else:
        sys.exit("unknown command")

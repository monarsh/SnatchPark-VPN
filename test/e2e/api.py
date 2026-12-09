#!/usr/bin/env python3
"""Small admin API client for the e2e test (standard library only)."""
import http.cookiejar
import json
import sys
import urllib.request

BASE = sys.argv[1]
CMD = sys.argv[2]
ARGS = sys.argv[3:]

import os
jar = http.cookiejar.MozillaCookieJar(os.environ.get("SPVPN_COOKIES", "/tmp/spvpn-e2e/cookies.txt"))
try:
    jar.load(ignore_discard=True)
except FileNotFoundError:
    pass
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method)
    req.add_header("X-SP-Request", "1")
    req.add_header("Content-Type", "application/json")
    try:
        with opener.open(req, timeout=10) as res:
            raw = res.read()
            jar.save(ignore_discard=True)
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path}: {e.code} {e.read().decode()}")


def peer_id(name):
    for p in call("GET", "/api/peers"):
        if p["name"] == name:
            return p["id"]
    sys.exit(f"peer {name} not found")


if CMD == "login":
    call("POST", "/api/auth/login", {"username": ARGS[0], "password": ARGS[1]})
elif CMD == "password":
    call("POST", "/api/auth/password", {"current_password": ARGS[0], "new_password": ARGS[1]})
elif CMD == "authkey":  # tags...
    k = call("POST", "/api/authkeys", {"reusable": True, "pre_approved": True, "tags": ARGS, "expires_hours": 1})
    print(k["key"])
elif CMD == "site":
    print(call("POST", "/api/sites", {"name": ARGS[0]})["id"])
elif CMD == "subnet":  # site_id real router_name
    r = call("POST", "/api/subnets", {"site_id": int(ARGS[0]), "real_cidr": ARGS[1], "router_peer_id": peer_id(ARGS[2])})
    print(r["mapped_cidr"])
elif CMD == "group":  # name members...
    print(call("POST", "/api/groups", {"name": ARGS[0], "members": [peer_id(n) for n in ARGS[1:]]})["id"])
elif CMD == "rule":  # src dst (comma lists; peer names as peer:NAME)
    def sel(s):
        out = []
        for x in s.split(","):
            if x.startswith("peer:") and not x[5:].isdigit():
                x = f"peer:{peer_id(x[5:])}"
            out.append(x)
        return out
    print(call("POST", "/api/rules", {"src": sel(ARGS[0]), "dst": sel(ARGS[1]), "proto": "any"})["id"])
elif CMD == "operator-check":
    # An operator must not see users.
    call("POST", "/api/users", {"username": "op1", "password": "operator-pass", "role": "operator"})
    jar.clear()
    call("POST", "/api/auth/login", {"username": "op1", "password": "operator-pass"})
    req = urllib.request.Request(BASE + "/api/users", headers={"X-SP-Request": "1"})
    try:
        opener.open(req, timeout=10)
        sys.exit("operator could read /api/users")
    except urllib.error.HTTPError as e:
        assert e.code == 403, e.code
    print("ok")
else:
    sys.exit("unknown command " + CMD)

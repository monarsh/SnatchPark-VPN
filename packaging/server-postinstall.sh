#!/bin/sh
set -e
if ! getent passwd spvpn >/dev/null; then
  useradd --system --home-dir /var/lib/spvpn-server --shell /usr/sbin/nologin spvpn
fi
chgrp spvpn /etc/spvpn/server.yaml || true
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
fi
echo "Edit /etc/spvpn/server.yaml (turn_public_ip), then: sudo systemctl enable --now spvpn-server"
echo "Open the web UI and sign in as admin / admin. You must set a new password."

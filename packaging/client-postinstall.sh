#!/bin/sh
set -e
# Group "snatchpark": its members can change the VPN (login, up, down,
# logout) through the daemon socket without sudo. Root always can.
if ! getent group snatchpark >/dev/null 2>&1; then
  groupadd --system snatchpark 2>/dev/null || addgroup --system snatchpark 2>/dev/null || true
fi
if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ] && getent group snatchpark >/dev/null 2>&1; then
  usermod -aG snatchpark "$SUDO_USER" 2>/dev/null || true
  echo "Added $SUDO_USER to the group snatchpark (log out and in to use it)."
fi
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
  # Restart a running daemon after an upgrade.
  systemctl try-restart spvpn 2>/dev/null || true
fi
echo "SnatchPark VPN installed."
echo "Enroll:  sudo spvpn login --server https://YOUR-SERVER --authkey KEY"
echo "Start:   sudo systemctl enable --now spvpn"

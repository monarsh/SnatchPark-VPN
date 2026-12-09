#!/bin/sh
set -e
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
fi
echo "SnatchPark VPN installed."
echo "Enroll:  sudo spvpn login --server https://YOUR-SERVER --authkey KEY"
echo "Start:   sudo systemctl enable --now spvpn"

#!/usr/bin/env bash
# Runs on the server as root. Called by deploy.sh, reset.sh and uninstall.sh.
#   remote.sh install PUBLIC_IP [HOST]
#   remote.sh reset
#   remote.sh uninstall PURGE(0|1)
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }

HERE=$(cd "$(dirname "$0")" && pwd)
CONF=/etc/spvpn/server.yaml
DATA=/var/lib/spvpn-server
UNIT=/etc/systemd/system/spvpn-server.service

conf_value() { # key default
  local v
  v=$(sed -n "s/^$1:[[:space:]]*\"\{0,1\}\([^\"#]*\)\"\{0,1\}.*/\1/p" "$CONF" 2>/dev/null | head -1 | tr -d ' ')
  echo "${v:-$2}"
}
web_port() { local l; l=$(conf_value listen ":8080"); echo "${l##*:}"; }

firewall() { # allow|delete
  command -v ufw >/dev/null 2>&1 || return 0
  ufw status 2>/dev/null | grep -q "Status: active" || return 0
  local port min max op=$1
  port=$(web_port); min=$(conf_value turn_min_port 49160); max=$(conf_value turn_max_port 49360)
  for rule in "$port/tcp" "$(conf_value stun_listen :3478 | sed 's/.*://')/udp" "$min:$max/udp"; do
    if [ "$op" = allow ]; then ufw allow "$rule" >/dev/null; else ufw delete allow "$rule" >/dev/null 2>&1 || true; fi
  done
  echo "    firewall (ufw): $op done"
}

wait_health() {
  local port; port=$(web_port)
  for _ in $(seq 30); do
    if out=$(curl -fsS "http://127.0.0.1:$port/api/health" 2>/dev/null); then
      echo "    health: $out"
      return 0
    fi
    sleep 1
  done
  echo "    the server does not answer: journalctl -u spvpn-server -n 50" >&2
  return 1
}

backup_db() {
  [ -e "$DATA/spvpn.db" ] || return 0
  local dir; dir=/var/backups/spvpn-$(date +%Y%m%d-%H%M%S)
  mkdir -p "$dir"
  cp -a "$DATA"/spvpn.db* "$dir/"
  echo "    database backup: $dir"
}

case "${1:-}" in
install)
  PUBLIC_IP=$2
  HOST=${3:-}
  getent passwd spvpn >/dev/null || useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin spvpn
  install -d -o spvpn -g spvpn -m 0750 "$DATA"
  install -d -m 0755 /etc/spvpn
  if [ ! -e "$CONF" ]; then
    sed -e "s|^turn_public_ip: \"\"|turn_public_ip: \"$PUBLIC_IP\"|" \
        -e "s|^public_host: \"\"|public_host: \"$HOST\"|" "$HERE/config.example.yaml" > "$CONF"
    chgrp spvpn "$CONF"; chmod 0640 "$CONF"
    echo "    new config: $CONF (turn_public_ip $PUBLIC_IP)"
  else
    echo "    config kept: $CONF"
  fi
  if systemctl is-active -q spvpn-server; then backup_db; fi
  install -m 0755 "$HERE/spvpn-server" /usr/bin/spvpn-server
  install -m 0644 "$HERE/spvpn-server.service" "$UNIT"
  systemctl daemon-reload
  systemctl enable -q spvpn-server
  systemctl restart spvpn-server
  firewall allow
  wait_health
  echo "==> Done. Web UI: http://$PUBLIC_IP:$(web_port)  (first sign-in: admin / admin)"
  echo "    Open UDP $(conf_value stun_listen :3478 | sed 's/.*://') and $(conf_value turn_min_port 49160)-$(conf_value turn_max_port 49360) in the cloud firewall too."
  ;;
reset)
  systemctl stop spvpn-server || true
  backup_db
  rm -f "$DATA"/spvpn.db "$DATA"/spvpn.db-wal "$DATA"/spvpn.db-shm
  systemctl start spvpn-server
  wait_health
  echo "==> Reset done. Sign in as admin / admin and set a new password."
  ;;
uninstall)
  PURGE=${2:-0}
  systemctl disable --now -q spvpn-server 2>/dev/null || true
  rm -f "$UNIT" /lib/systemd/system/spvpn-server.service /usr/bin/spvpn-server
  systemctl daemon-reload
  if [ "$PURGE" = 1 ]; then
    firewall delete
    backup_db
    rm -rf /etc/spvpn "$DATA"
    userdel spvpn 2>/dev/null || true
    echo "==> Removed with config and data."
  else
    echo "==> Removed. Config ($CONF) and data ($DATA) stay."
  fi
  ;;
*)
  echo "usage: remote.sh install PUBLIC_IP [HOST] | reset | uninstall 0|1" >&2
  exit 2
  ;;
esac
rm -rf "$HERE"

#!/usr/bin/env bash
# Removes the SnatchPark VPN server.
#
#   ./scripts/uninstall.sh user@server [--purge] [-y]
#
# Stops and removes the service and the binary. The config (/etc/spvpn) and
# the database (/var/lib/spvpn-server) stay, so a new deploy continues.
#   --purge  also delete the config, the database, the spvpn user and the
#            firewall rules (a backup of the database goes to /var/backups).
source "$(dirname "$0")/lib.sh"

TARGET=${1:-}
need_target
shift
PURGE=0
YES=0
for a in "$@"; do
  case "$a" in
    --purge) PURGE=1 ;;
    -y) YES=1 ;;
    *) die "unknown option $a" ;;
  esac
done
if [ $YES = 0 ]; then
  if [ $PURGE = 1 ]; then echo "This removes the server, its config and its database on $TARGET."
  else echo "This removes the server from $TARGET (config and database stay)."; fi
  read -r -p "Type UNINSTALL to continue: " answer
  [ "$answer" = UNINSTALL ] || die "cancelled"
fi
push_remote_helper
rssh_t "sudo bash $REMOTE_DIR/remote.sh uninstall $PURGE"

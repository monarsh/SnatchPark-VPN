#!/usr/bin/env bash
# Resets the SnatchPark VPN server to a fresh start.
#
#   ./scripts/reset.sh user@server [-y]
#
# Stops the service, moves the database to /var/backups/spvpn-<time>/ and
# starts again with an empty database: all peers, sites, rules, keys and users
# are gone, and the sign-in is admin / admin again. The config file stays.
# Every peer must enroll again.
source "$(dirname "$0")/lib.sh"

TARGET=${1:-}
need_target
if [ "${2:-}" != "-y" ]; then
  echo "This deletes all peers, sites, rules, auth keys and users on $TARGET."
  read -r -p "Type RESET to continue: " answer
  [ "$answer" = RESET ] || die "cancelled"
fi
push_remote_helper
rssh_t "sudo bash $REMOTE_DIR/remote.sh reset"

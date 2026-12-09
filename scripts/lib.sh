# Shared helpers for deploy.sh, reset.sh and uninstall.sh (sourced).
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
SSH_OPTS=${SSH_OPTS:-}
REMOTE_DIR=/tmp/spvpn-deploy

die() { echo "error: $*" >&2; exit 1; }
need_target() {
  [ -n "${TARGET:-}" ] || die "usage: $0 user@server [options]"
  case "$TARGET" in *@*) ;; *) die "target must be user@server" ;; esac
}
# shellcheck disable=SC2086
rssh() { ssh $SSH_OPTS "$TARGET" "$@"; }
# Interactive (sudo may ask for a password).
# shellcheck disable=SC2086
rssh_t() { ssh -t $SSH_OPTS "$TARGET" "$@"; }

# Copies the remote helper to the server.
push_remote_helper() {
  rssh "rm -rf $REMOTE_DIR && mkdir -p $REMOTE_DIR"
  # shellcheck disable=SC2086
  scp -q $SSH_OPTS "$ROOT/scripts/remote.sh" "$TARGET:$REMOTE_DIR/remote.sh"
}

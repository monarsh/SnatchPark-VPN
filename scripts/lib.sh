# Shared helpers for deploy.sh, reset.sh and uninstall.sh (sourced).
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
SSH_OPTS=${SSH_OPTS:-}
REMOTE_DIR=/tmp/spvpn-deploy
REPO_URL=https://github.com/monarsh/SnatchPark-VPN

# One SSH connection for all steps: the password is asked once.
SSH_CTL_DIR=$(mktemp -d)
SSH_MUX="-o ControlMaster=auto -o ControlPath=$SSH_CTL_DIR/c -o ControlPersist=300"
TMP_DIRS=("$SSH_CTL_DIR")

cleanup() {
  # shellcheck disable=SC2086
  [ -S "$SSH_CTL_DIR/c" ] && ssh -o ControlPath="$SSH_CTL_DIR/c" -O exit "${TARGET:-x}" >/dev/null 2>&1 || true
  rm -rf "${TMP_DIRS[@]}"
}
trap cleanup EXIT

die() { echo "error: $*" >&2; exit 1; }
need_target() {
  [ -n "${TARGET:-}" ] || die "usage: $0 user@server [options]"
  case "$TARGET" in *@*) ;; *) die "target must be user@server" ;; esac
}
# shellcheck disable=SC2086
rssh() { ssh $SSH_MUX $SSH_OPTS "$TARGET" "$@"; }
# Interactive (sudo may ask for a password).
# shellcheck disable=SC2086
rssh_t() { ssh -t $SSH_MUX $SSH_OPTS "$TARGET" "$@"; }
# shellcheck disable=SC2086
rscp() { scp -q $SSH_MUX $SSH_OPTS "$@"; }

# Copies the remote helper to the server.
push_remote_helper() {
  rssh "rm -rf $REMOTE_DIR && mkdir -p $REMOTE_DIR"
  rscp "$ROOT/scripts/remote.sh" "$TARGET:$REMOTE_DIR/remote.sh"
}

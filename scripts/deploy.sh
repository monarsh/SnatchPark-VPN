#!/usr/bin/env bash
# Deploys (installs or upgrades) the SnatchPark VPN server from this machine.
#
#   ./scripts/deploy.sh user@server [--public-ip IP] [--host NAME]
#
# Builds spvpn-server for the server's CPU, copies it with the systemd unit
# and the example config, and starts the service. An upgrade keeps the config
# and the database. Needs: go, ssh, scp. The user needs sudo on the server.
#   --public-ip IP  public IP for the TURN relay (default: the server address)
#   --host NAME     host name peers use for STUN/TURN (optional)
# Env SSH_OPTS adds ssh/scp options, for example SSH_OPTS="-p 2222 -i key".
source "$(dirname "$0")/lib.sh"

TARGET=${1:-}
need_target
shift
PUBLIC_IP=""
HOST=""
while [ $# -gt 0 ]; do
  case "$1" in
    --public-ip) PUBLIC_IP=$2; shift 2 ;;
    --host) HOST=$2; shift 2 ;;
    *) die "unknown option $1" ;;
  esac
done

SERVER=${TARGET#*@}
if [ -z "$PUBLIC_IP" ]; then
  if [[ $SERVER =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    PUBLIC_IP=$SERVER
  else
    PUBLIC_IP=$(getent ahostsv4 "$SERVER" 2>/dev/null | awk 'NR==1{print $1}' || true)
    [ -n "$HOST" ] || HOST=$SERVER
  fi
fi
[ -n "$PUBLIC_IP" ] || die "cannot find the public IP of $SERVER: use --public-ip"

echo "==> Server CPU"
case "$(rssh uname -m)" in
  x86_64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l) ARCH=arm ;;
  *) die "unsupported CPU $(rssh uname -m)" ;;
esac
VERSION=$(cat "$ROOT/VERSION")
echo "    $ARCH, version $VERSION, public IP $PUBLIC_IP"

echo "==> Build spvpn-server"
BUILD=$(mktemp -d)
trap 'rm -rf "$BUILD"' EXIT
(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" -o "$BUILD/spvpn-server" ./server/cmd/spvpn-server)
cp "$ROOT/packaging/spvpn-server.service" "$ROOT/deploy/config.example.yaml" "$ROOT/scripts/remote.sh" "$BUILD/"

echo "==> Copy to $TARGET:$REMOTE_DIR"
rssh "rm -rf $REMOTE_DIR && mkdir -p $REMOTE_DIR"
# shellcheck disable=SC2086
scp -q $SSH_OPTS "$BUILD"/* "$TARGET:$REMOTE_DIR/"

echo "==> Install (sudo)"
rssh_t "sudo bash $REMOTE_DIR/remote.sh install '$PUBLIC_IP' '$HOST'"

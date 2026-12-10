#!/usr/bin/env bash
# Deploys (installs or upgrades) the SnatchPark VPN server from this machine.
#
#   ./scripts/deploy.sh user@server [--port N] [--local] [--public-ip IP] [--host NAME] [--download]
#
# Gets spvpn-server for the server's CPU, copies it with the systemd unit
# and the example config, and starts the service. An upgrade keeps the config
# and the database. Needs: ssh, scp, and Go or curl. The user needs sudo on
# the server.
#   --port N        TCP port of the web UI and API (default 8080). On an
#                   upgrade, a new port replaces the port in the config.
#   --local         web UI/API on 127.0.0.1 only, for a machine that already
#                   runs nginx/Caddy for other systems (see deploy/nginx-snatchpark.conf)
#   --public-ip IP  public IPv4 for the TURN relay (default: the server address;
#                   for 127.0.0.1 or localhost: the server's own LAN address).
#                   A domain is looked up here; it then also sets --host.
#   --host NAME     host name peers use for STUN/TURN (optional; new config only)
#   --download      use the release binary even when Go is installed
# Without Go, the script downloads the binary of release vVERSION from GitHub
# (amd64 and arm64).
# Env SSH_OPTS adds ssh/scp options, for example SSH_OPTS="-p 2222 -i key".
source "$(dirname "$0")/lib.sh"

TARGET=${1:-}
need_target
shift
PUBLIC_IP=""
HOST=""
DOWNLOAD=0
PORT=""
LOCAL=0
while [ $# -gt 0 ]; do
  case "$1" in
    --public-ip) PUBLIC_IP=$2; shift 2 ;;
    --host) HOST=$2; shift 2 ;;
    --download) DOWNLOAD=1; shift ;;
    --port) PORT=$2; shift 2 ;;
    --local) LOCAL=1; shift ;;
    *) die "unknown option $1" ;;
  esac
done

if [ -n "$PORT" ]; then
  [[ $PORT =~ ^[0-9]+$ ]] && [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] || die "--port must be 1-65535"
fi

SERVER=${TARGET#*@}
if [ -z "$PUBLIC_IP" ]; then
  if [[ $SERVER =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    PUBLIC_IP=$SERVER
  else
    PUBLIC_IP=$(getent ahostsv4 "$SERVER" 2>/dev/null | awk 'NR==1{print $1}' || true)
    [ -n "$HOST" ] || [ "$SERVER" = localhost ] || HOST=$SERVER
  fi
fi
# The relay needs an IP: look up a domain given to --public-ip.
if [ -n "$PUBLIC_IP" ] && ! [[ $PUBLIC_IP =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  NAME=$PUBLIC_IP
  PUBLIC_IP=$(getent ahostsv4 "$NAME" 2>/dev/null | awk 'NR==1{print $1}' || true)
  [ -n "$PUBLIC_IP" ] || die "--public-ip $NAME: not an IPv4 address, and the name does not resolve"
  [ -n "$HOST" ] || [ "$NAME" = localhost ] || HOST=$NAME
  echo "    --public-ip $NAME is a name: the relay uses $PUBLIC_IP, peers use $NAME"
fi
[ -n "$PUBLIC_IP" ] || die "cannot find the public IP of $SERVER: use --public-ip"

echo "==> Server CPU and address"
UNAME=$(rssh uname -m)
case "$UNAME" in
  x86_64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  armv7l) ARCH=arm ;;
  *) die "unsupported CPU $UNAME" ;;
esac
# Peers cannot use 127.0.0.1 for STUN/TURN: use the server's own address.
if [[ $PUBLIC_IP == 127.* ]]; then
  LAN_IP=$(rssh "ip -4 route get 1.1.1.1 2>/dev/null" | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}' | head -n 1)
  [ -n "$LAN_IP" ] || die "cannot find the server address: use --public-ip"
  echo "    $PUBLIC_IP is a loopback address: the TURN relay uses $LAN_IP."
  echo "    Peers outside this network need --public-ip PUBLIC_IP (and port forwarding)."
  PUBLIC_IP=$LAN_IP
fi
VERSION=$(cat "$ROOT/VERSION")
echo "    $ARCH, version $VERSION, public IP $PUBLIC_IP"

BUILD=$(mktemp -d)
TMP_DIRS+=("$BUILD")
if [ $DOWNLOAD = 0 ] && command -v go >/dev/null 2>&1; then
  echo "==> Build spvpn-server (Go $(go env GOVERSION))"
  (cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -trimpath \
    -ldflags "-s -w -X main.version=$VERSION" -o "$BUILD/spvpn-server" ./server/cmd/spvpn-server)
else
  [ $DOWNLOAD = 1 ] || echo "    Go is not installed: the script downloads the release binary."
  case "$ARCH" in amd64|arm64) ;; *) die "no release binary for $ARCH: install Go 1.26 or newer" ;; esac
  command -v curl >/dev/null 2>&1 || die "install curl (or Go 1.26 or newer)"
  FILE="spvpn-server_${VERSION}_linux_${ARCH}.tar.gz"
  URL="$REPO_URL/releases/download/v$VERSION/$FILE"
  echo "==> Download $URL"
  curl -fsSL -o "$BUILD/$FILE" "$URL" \
    || die "download failed. Run 'git pull' to get a released VERSION, or install Go 1.26 or newer."
  tar -xzf "$BUILD/$FILE" -C "$BUILD" spvpn-server
  rm -f "$BUILD/$FILE"
fi
cp "$ROOT/packaging/spvpn-server.service" "$ROOT/deploy/config.example.yaml" "$ROOT/scripts/remote.sh" "$BUILD/"

echo "==> Copy to $TARGET:$REMOTE_DIR"
rssh "rm -rf $REMOTE_DIR && mkdir -p $REMOTE_DIR"
rscp "$BUILD"/* "$TARGET:$REMOTE_DIR/"

echo "==> Install (sudo)"
rssh_t "sudo bash $REMOTE_DIR/remote.sh install '$PUBLIC_IP' '$HOST' '$PORT' '$LOCAL'"

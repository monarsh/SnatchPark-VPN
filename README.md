# SnatchPark VPN

A peer-to-peer mesh VPN. Peers connect directly with WireGuard through NAT
(STUN and UDP hole punching). When no direct path works, traffic goes through
the TURN relay on the server. Admins decide in a web UI which peers reach which
peers, sites and local subnets.

**User manual:** [docs/manual.md](docs/manual.md) — from server install and new
peers to a working peer connection.

## Parts

| Part | Path | What it does |
|---|---|---|
| Control server | `server/` | Web UI, admin API, peer API, STUN server, TURN relay, SQLite database |
| Web UI | `server/web/` | Plain HTML/CSS/JS modules (same theme as Mainboard OTA), built into the server binary |
| Peer core | `core/` | WireGuard (wireguard-go), NAT traversal (`magicsock`, `disco`), packet filter, site NAT |
| Flutter app | `apps/spvpn/` | Peer GUI app (theme, logo and widgets of the web UI): sign-in, Status, Peers, Settings |
| Android peer | `apps/spvpn/android/`, `core/mobile/` | Flutter app + `VpnService` + Go core (`.aar`). Android 7 and later: phone, tablet, car head unit. Per-ABI and universal APK |
| Windows peer | `clients/windows/`, `core/localapi/`, `apps/spvpn/windows/` | Service `spvpn.exe` (wintun) + Flutter app, MSI installer. Windows 10 and 11, x64 |
| iOS and macOS peer | `apps/spvpn/ios/`, `apps/spvpn/macos/`, `apps/spvpn/apple/` | Flutter app + packet tunnel extension + Go core (`.xcframework`). iOS 15+, macOS 12+. Unsigned builds |
| OpenWrt peer | `clients/openwrt/` | `snatchpark` package (procd service, firewall zone) and `luci-app-snatchpark` (LuCI pages) |
| Linux peer | `clients/linux/`, `apps/spvpn/linux/` | `spvpn` CLI and daemon (.deb, AppImage, tar.gz) + Flutter app `spvpn-gui` (.deb, AppImage). Debian, Ubuntu, Mint |

Every peer runs the tunnel in the Go core, with a thin native part per OS.

### Android

1. Download `spvpn-android-VERSION-arm64-v8a.apk` from the release (most
   phones). Old 32-bit head units: `armeabi-v7a`. Not sure: `universal`.
2. Install it. Allow "install unknown apps" for your browser or file app.
3. In the web UI, make an auth key. In the app, enter the server URL and the
   key, then tap **Connect** and allow the VPN request.

The APK is signed with a debug key. Sign it again before you publish it in a store.

### iOS and macOS

The release has unsigned builds. Apple runs a VPN extension only when it is
signed. Sign it with your Apple Developer team: see "Sign the Apple apps" in
`docs/manual.md`.

### Windows

1. Download `spvpn-windows-VERSION-x64.msi` from the release and run it
   (administrator). Windows SmartScreen can warn: the MSI is not signed.
2. Open **SnatchPark VPN** from the Start menu. Enter the server URL and an
   auth key, then **Sign in**. The tunnel starts.
3. CLI (any terminal): `"C:\Program Files\SnatchPark VPN\spvpn.exe" status`.

### Linux desktop

1. Install both packages: `sudo apt install ./spvpn_VERSION_amd64.deb ./spvpn-gui_VERSION_amd64.deb`.
2. Start the daemon: `sudo systemctl enable --now spvpn`.
3. Log out and in once (the package adds you to the group `snatchpark`).
4. Open **SnatchPark VPN** from the menu. Enter the server URL and an auth key.

## How it works

1. A peer enrolls with an auth key and gets an overlay address (`100.64.0.0/16`).
2. The peer long-polls the server. It sends its UDP endpoints (LAN addresses and
   the STUN address) and its TURN relay address. It gets a netmap: the peers it
   may talk to, routes, inbound filter rules and (for site routers) NAT mappings.
3. Peers ping each other's endpoints with signed disco packets. The first pong
   gives a direct path. The TURN relay is the last option: traffic goes relay
   to relay only after 6 seconds with no direct path.
4. Every peer drops inbound packets that no rule allows (deny by default).
   Replies to connections the peer opened are allowed.

### Sites with the same LAN range

System A and System B can both use `10.0.0.0/8`. Each site subnet gets a unique
**mapped** range (for example A = `240.0.0.0/8`, B = `241.0.0.0/8`). Peers use the
mapped address; the site router translates it 1:1 to the real LAN address
(`240.1.2.3` → `10.1.2.3`) and masquerades, so LAN hosts need no routes.
A and B have no route and no rule to each other, so they stay apart. The web UI
has a "Find address" button that gives the mapped address of a LAN host.

## Quick start

Server, deployed from your machine over SSH (needs ssh, sudo on the server,
and Go or curl; without Go the script downloads the release binary):

```bash
./scripts/deploy.sh user@server            # install or upgrade (web port 8080)
./scripts/deploy.sh user@server --port 9443   # use another web port
./scripts/deploy.sh user@server --public-ip 203.0.113.10 --host vpn.example.com  # relay IP and domain
./scripts/reset.sh user@server             # delete all data (backup first)
./scripts/uninstall.sh user@server --purge # remove everything (backup first)
```

Server, from the package (Debian/Ubuntu):

```bash
sudo apt install ./spvpn-server_0.4.3_amd64.deb
sudo nano /etc/spvpn/server.yaml        # set turn_public_ip
sudo systemctl enable --now spvpn-server
```

To use another web port, set `listen: ":PORT"` in `/etc/spvpn/server.yaml`
(or the env `SPVPN_LISTEN=:PORT`) and restart the service.

Open `http://SERVER:8080` (or your port), sign in as `admin` / `admin`, and set a new password.
Open UDP 3478 and UDP 49160-49360. Put HTTPS in front (Caddy or nginx), or set
`tls_cert` and `tls_key`.

### Share a machine with other systems

The server can run next to other web front-ends and back-ends. It uses its
own user (`spvpn`), data folder (`/var/lib/spvpn-server`) and systemd service.

| Use | Default | Change it with |
|---|---|---|
| Web UI and API (TCP) | 8080 | `deploy.sh --port N` or `listen` |
| STUN and TURN (UDP) | 3478 | `stun_listen` |
| TURN relay ports (UDP) | 49160-49360 | `turn_min_port`, `turn_max_port` |

If nginx or Caddy already serves ports 80/443, keep the web UI local and
publish it through the proxy:

```bash
./scripts/deploy.sh user@server --local --port 8080
```

Then add a server block from `deploy/nginx-snatchpark.conf` (own host name, or
a path such as `/vpn` with `base_path`). The proxy must send `X-Real-IP` or
`X-Forwarded-For`; the server trusts these headers only from 127.0.0.1.
STUN and TURN are UDP and do not go through the proxy.

Docker: `docker compose -f deploy/docker-compose.yml up -d` (image
`ghcr.io/monarsh/snatchpark-vpn`).

Peer (Linux):

```bash
sudo apt install ./spvpn_0.8.0_amd64.deb
sudo spvpn login --server https://SERVER --authkey spk_...
sudo systemctl enable --now spvpn
spvpn status
```

Peer (OpenWrt 24.10, opkg): copy the files for your router's architecture
(see `opkg print-architecture`) to `/tmp`, then:

```bash
opkg update
opkg install /tmp/snatchpark_*.ipk /tmp/luci-app-snatchpark_*_all.ipk
```

OpenWrt 25.12 (apk; the files are not signed):

```bash
apk update
apk add --allow-untrusted /tmp/snatchpark-*.apk /tmp/luci-app-snatchpark-*-noarch.apk
```

Open LuCI, VPN, SnatchPark VPN, and enroll with the server URL and an auth key.
The package adds the firewall zone `spvpn` and allows UDP 41641 from the WAN.
The Go binary needs about 8 MB of flash.

A site router is a normal peer. In the web UI: add the site, add its subnets,
and choose the peer as router of each subnet. Then add rules, for example
`group:admins → site:System A`.

## Build and test

```bash
make build          # bin/spvpn-server, bin/spvpn
make test           # go vet + unit tests
make e2e            # namespaces: NAT traversal, relay, System A/B isolation (root)
sudo BIN=$PWD/bin ./test/mobile/run.sh   # Go mobile core in a namespace (root)
sudo BIN=$PWD/bin ./test/localapi/run.sh # local API service (Windows logic) in a namespace (root)
sudo BIN=$PWD/bin ./test/linux/run.sh    # Linux daemon socket rights (root)
cd apps/spvpn && flutter build linux     # Linux GUI (GTK 3 dev files, ninja)
pwsh packaging/windows/build.ps1         # on Windows: MSI and zip (Go, Flutter, .NET)
make apple-core                          # on macOS: Go core .xcframework (gomobile, Xcode)
BIN=$PWD/bin ./test/apple/run.sh         # on macOS: core on a real utun (sudo)
make android-core   # Go core .aar (needs gomobile, Android SDK and NDK)
cd apps/spvpn && flutter test && flutter build apk --split-per-abi
make dist ARCH=amd64  # tar.gz, .deb, AppImage (needs nfpm, appimagetool)
```

Live test on a real server (Linux peer and Android app, GitHub Actions):
Actions → "Live test (real server)" → Run workflow. It needs the secrets
`SPVPN_LIVE_SERVER` and `SPVPN_LIVE_AUTHKEY` (see `releases.md`, v0.8.5).

`test/ui/smoke.mjs` drives the web UI with Playwright.

Versions, release notes and the handover for the next session are in
`VERSION`, `releases.md` and `handover.md`.
Each change is a pre-release `vX.Y.Z-rc.N`. The production release `vX.Y.Z`
is the "Latest" release on GitHub.

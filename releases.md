# Release notes

Versions follow [semantic versioning](https://semver.org): `MAJOR.MINOR.PATCH`.

- **MAJOR:** a change that needs action on the server or on the peers
  (protocol, config or database changes that are not backward compatible).
- **MINOR:** a new feature or a new client platform that works with the
  current server and peers.
- **PATCH:** a fix or a docs change with no new feature.

Each fix or change is a **pre-release** `X.Y.Z-rc.N` (for example
`0.8.8-rc.1`, `0.8.8-rc.2`). The owner decides when to release the
**production** version `X.Y.Z`. Its section concludes all its pre-releases.

Each release: bump `VERSION`, add a section here, update `handover.md`, run the
tests, commit and push to `main`. The `VERSION` change on `main` starts
`.github/workflows/release.yml`. It creates tag `vX.Y.Z-rc.N` (a GitHub
pre-release) or `vX.Y.Z` (the latest release), builds the files and publishes
the release with this section as its notes.

## v0.9.0-rc.3 — 2026-12-11

Pre-release. v0.9.0-rc.1 and v0.9.0-rc.2 were not published: their CI failed.
This pre-release contains both (see their sections below).

### Fixes
- **A ping over IPv6 crashed the peer** (`As4 called on IPv6 address` in
  `disco.Seal`). A pong now carries an IPv6 observed address as 16 bytes +
  port; IPv4 stays 4 bytes + port, as in older versions. The IPv6 path test
  in CI found this.

## v0.9.0-rc.2 — 2026-12-11

Pre-release.

Not published (CI failed: the IPv6 ping crash fixed in v0.9.0-rc.3).

### New
- **`spvpn netcheck`** (Linux, OpenWrt, Windows), like `tailscale netcheck`:
  UDP, public IPv4 and IPv6, `MappingVariesByDestIP` (hard NAT), the
  router's port mapping protocols (UPnP, NAT-PMP, PCP) and its WAN
  address, the latency to each STUN server, a NAT verdict and advice.
  Flags: `--json`, `--no-public-stun`, `--server URL`. No root needed.
- Apps: **Settings** → **Check network** shows the same report (Android,
  iOS, macOS through the Go core; Windows and Linux through the service).
- Local API: `GET /netcheck?public=0|1`. Mobile API: `Netcheck()`.
- The engine status has `stun` (the STUN servers of the netmap).
- New packages: `core/netcheck`, and `Probe` in `core/portmap` (asks the
  router for each protocol without a mapping).

### Fixes
- The IPv6 path unit test did not read its sockets, so it failed in CI. It
  now runs the receive loops like wireguard-go, and an IPv4 twin of the
  test checks the test itself.
- CI, Windows: install `unzip` before `flutter-action` (the new Windows
  runner image has none).

### Tests
- e2e: `netcheck` on p1 (UDP, public IPv4) and on p4 (NAT-PMP, router WAN);
  21 checks.
- Unit tests: easy NAT, hard NAT and UDP blocked with fake STUN servers;
  router probe; app widget test for **Check network**; local API test for
  `/netcheck`.

## v0.9.0-rc.1 — 2026-12-11

Pre-release.

### New
- **Router port mapping:** each peer asks its router to forward its UDP port,
  with PCP, NAT-PMP or UPnP IGD (new package `core/portmap`). The mapped
  public address becomes an endpoint. Peers behind a "hard" NAT (a new port
  for each destination) now get a direct path when one router offers port
  mapping. The peer renews the mapping at half its lifetime and removes it
  when it stops. A mapping with a private or CGNAT WAN address is not used
  (the router is behind another NAT).
- **IPv6 paths:** each peer opens an IPv6 UDP socket on the same port and
  gives its global and unique-local IPv6 addresses to the server. Two peers
  with IPv6 get a direct path without NAT. The server accepts IPv6
  endpoints (no link-local).
- `spvpn status` shows the line `Port map:`; the status JSON has
  `port_map`.
- Manual, section 8: table of endpoint types and "Get a direct path".

### Tests
- e2e: new peer `p4` behind a hard NAT (`masquerade random`) whose router
  runs a NAT-PMP test service (`test/e2e/pmpd`). Checks: p4 gets the
  mapping, and p1 -> p4 is direct on the mapped port (19 checks). Without
  NAT-PMP the same pair uses the relay.
- Unit tests: PCP, NAT-PMP fallback, UPnP (lease-0 retry, port conflict),
  refusal of a double-NAT mapping, a direct path over IPv6 (required in CI),
  server endpoint validation.

### Fixes
- iOS and macOS file names on a pre-release now carry `-rc.N`.

## v0.8.8-rc.1 — 2026-12-10

Pre-release.

### Changes
- Releases: each fix or change is now a pre-release `X.Y.Z-rc.N` with tag
  `vX.Y.Z-rc.N`. GitHub marks it "Pre-release". The production release
  `X.Y.Z` comes only when the owner asks, and its notes conclude its
  pre-releases.
- New `scripts/version.sh` gives each package its version form:
  - deb and ipk: `0.8.8~rc1` inside the package, so it sorts before `0.8.8`.
  - apk (OpenWrt 25.12): `0.8.8_rc1`.
  - Android and Apple build number: `(X*10000 + Y*100 + Z)*100 + N`, with
    N = 99 for production. It grows with each release.
  - Windows MSI: version `X.Y.Z.N`. The production MSI replaces a
    pre-release of the same `X.Y.Z`.
- File names on a release use the tag form, for example
  `spvpn_0.8.8-rc.1_amd64.deb`.
- Docker: only a production release moves the tag `latest`.

## v0.8.7 — 2026-12-10

### Fixes
- Live test: when the Android app did not connect, the step "Android pings
  Linux" passed by mistake. The emulator reached the runner's own tunnel
  address, not the Linux peer through the VPN. Now the pings run only when
  Android has an overlay IP.
- Live test: the summary tells you to use a **reusable** auth key when the
  server answers "Auth key was already used". The Linux peer and the Android
  app both sign in with the key from `SPVPN_LIVE_AUTHKEY`.

## v0.8.6 — 2026-12-10

### Fixes
- Web UI, **Add rule**: a tag could be chosen only when a peer already had
  it. A rule for the peers of a new auth key (for example `tag:livetest`)
  was not possible before they joined. The lists now also show the tags of
  auth keys and of rules, and each side has a field **Other tags** for any
  tag.

### Tests
- The web UI test makes a key with a tag, finds that tag in the rule form,
  and saves a rule with a typed tag.

## v0.8.5 — 2026-12-10

### Tests
- New manual workflow "Live test (real server)" (`.github/workflows/live-test.yml`).
  On one GitHub runner, the released Linux package and the released Android
  app (in an emulator) sign in on a server, connect, and ping each other.
  The app is driven through its real screens (`test/live/android_ui.py`).
  - `target: live`: your server, from the repository secrets
    `SPVPN_LIVE_SERVER` and `SPVPN_LIVE_AUTHKEY` (reusable, pre-approved key
    with tag `livetest`; rule `tag:livetest` → `tag:livetest`).
  - `target: local`: a server on the runner. First run: 5 of 5 checks
    passed, path direct, 2 ms.
- The run summary shows each check and the path. The artifact `live-test`
  has screenshots, ping output and logs.

## v0.8.4 — 2026-12-10

### Fixes
- Web UI: **Copy key** and **Copy commands** (dialog "Auth key created")
  did nothing useful on plain HTTP (`http://SERVER:8080`). The browser gives
  the Clipboard API only on HTTPS and localhost. The buttons now fall back to
  a hidden text area, which works on HTTP too. The command box can also be
  selected with one click.

### Tests
- The web UI test removes the Clipboard API, clicks both buttons and pastes
  the result.

## v0.8.3 — 2026-12-10

### Docs
- `docs/manual.md`: new part "Choose the overlay range". The default
  `100.64.0.0/16` is in the CGNAT block `100.64.0.0/10`. It explains the
  risk with ISP gateways in that block, how to check it, how to choose
  another range before peers enroll, and that a later change needs a reset.
  New row in "Problems".

## v0.8.2 — 2026-12-10

### Docs
- `docs/manual.md` is complete: requirements, what `deploy.sh` does, HTTPS
  (Caddy, nginx, built-in TLS), shared machines, Docker, users and roles,
  groups, peer edit and delete, rule protocol and status, the Settings page,
  site limits, upgrade, back up and restore, reset, remove, and a reference
  (all `server.yaml` keys, peer commands, files and ports).
- Diagrams (Mermaid, GitHub draws them): system overview, order of work,
  sign-in sequence, path choice (direct or relay), rule check, Linux parts,
  two sites with the same LAN range.
- Pictures in `docs/images/`: 16 web UI pages (real data from the e2e
  test), the app on a phone, a desktop and a car head unit, and LuCI.

### Fixes
- App: the theme kept no font family in its own text styles. Now every
  style uses the platform font of the Material typography (Roboto on
  Android and Linux, Segoe UI on Windows, the system font on Apple).

### Tests and tools
- `test/ui/shots.mjs`: web UI screenshots. `test/e2e/run.sh` runs it when
  `SPVPN_SHOTS=DIR` is set.
- `apps/spvpn/test_screens/`: app screenshots with demo data. CI uploads
  them as the artifact `app-screenshots`.

## v0.8.1 — 2026-12-10

### Fixes
- `deploy.sh --public-ip NAME`: a domain made the TURN relay use 127.0.0.1
  with no error. The script now looks up the domain's IPv4 address and uses
  the domain as `--host`. A name that does not resolve stops the script.

### Docs
- `docs/manual.md` and `README.md`: `--host`, `--download` and examples for
  a server with a domain.

## v0.8.0 — 2026-12-09

New: the Flutter GUI app on Linux (package `spvpn-gui`). The Linux daemon
now has the same local API as the Windows service.

### Linux GUI
- `spvpn-gui_VERSION_amd64.deb`: the app in `/opt/snatchpark-vpn`, the
  command `spvpn-gui`, a menu entry "SnatchPark VPN" and the icon. It needs
  the package `spvpn` of the same version.
- `SnatchPark-VPN-GUI-VERSION-x86_64.AppImage`: the same app. The `spvpn`
  daemon must run on the machine.
- The app talks to the daemon on `/run/spvpn/spvpn.sock`. It shows the
  status and peers, signs in, connects and disconnects.

### Linux daemon and CLI
- The daemon serves the local API (`core/localapi`) on its unix socket.
- Everyone can read the status and the logs. Only root and members of the
  new group `snatchpark` can sign in, connect, disconnect or log out.
- The `.deb` creates the group and adds the user who ran `sudo apt install`.
  Other users: `sudo usermod -aG snatchpark USER`, then log out and in.
- The daemon now waits for an enrollment: `sudo spvpn login ...` with a
  running daemon enrolls through the daemon, and the tunnel starts.
- New commands: `spvpn up`, `spvpn down`, `spvpn logs`. `down` keeps the
  tunnel down after a restart, until `spvpn up`.
- Changed: `up` and `down` were aliases of `login` and `logout`. Now `down`
  only stops the tunnel. Use `spvpn logout` to forget the enrollment.
  (`spvpn up --server URL --authkey KEY` still enrolls.)
- `spvpn status --json` prints the same JSON as before. OpenWrt and LuCI
  work as before.

### Tests
- `test/linux/run.sh`: socket rights for root, a group member and another
  user (13 checks).
- `test/linux/gui-smoke.sh`: the app starts under Xvfb with a real daemon.
- Dart tests for the unix socket mode of the app.

## v0.7.0 — 2026-12-09

New platforms: iOS and iPadOS 15+, macOS 12+. Unsigned builds: the owner
signs them before they can run.

### iOS and macOS
- The same Flutter GUI app. The tunnel runs in a packet tunnel extension
  (`NEPacketTunnelProvider`) with the Go core (gomobile `.xcframework`).
- `spvpn-ios-VERSION-unsigned.ipa` and `spvpn-macos-VERSION-unsigned.zip`.
  A Network Extension runs only when Apple signing is in place: an Apple
  Developer team, the Network Extension capability and an App Group. See
  "Sign the Apple apps" in `docs/manual.md`.
- Sign-in runs in the app. Connect asks iOS or macOS to add the VPN
  configuration ("SnatchPark VPN" in Settings → VPN).

### Core
- `core/mobile` can read and write an Apple utun (4-byte address family
  header on each packet): `UseUTUNHeader`.

### Tests
- `test/apple/run.sh` on a macOS runner: the Go core on a real utun pings a
  test peer through the tunnel (6 checks).
- `test/echopeer`: a test peer that answers pings without an OS tunnel.
- CI builds the `.xcframework` and both unsigned apps, and checks that each
  app holds the `PacketTunnel` extension.

## v0.6.0 — 2026-12-09

New platform: Windows 10 and 11 (x64). The peer app is the same Flutter GUI app.

### Windows
- `spvpn-windows-VERSION-x64.msi` installs the app, the service and
  `wintun.dll`. The service "SnatchPark VPN" starts with Windows and runs the
  tunnel. A firewall rule allows UDP 41641 for direct paths.
- The app talks to the service over a local API (127.0.0.1:41112). Normal
  users can connect and disconnect; they do not need administrator rights.
- The WireGuard key is in `%ProgramData%\SnatchPark\private`. Only SYSTEM
  and Administrators can open it.
- `spvpn.exe` is also a CLI: `login`, `up`, `down`, `status`, `logs`,
  `logout`, `install`, `uninstall`, `run`.
- `spvpn-windows-VERSION-x64.zip`: `spvpn.exe` and `wintun.dll` without the
  app, for servers.
- Limits: a Windows peer cannot be a site router. No tray icon yet.

### Core
- New `core/localapi`: one engine with login, up, down, logout, status and
  logs over a local HTTP API with a token. The tunnel state (up or down)
  stays after a restart. Requests from web pages (with `Origin`) are refused.

### Tests
- `test/localapi/run.sh`: the local API service in a Linux namespace (13
  checks: token, login, pings, down, up, logout).
- `test/windows/run.ps1` on a Windows runner: installs the MSI, enrolls,
  checks the adapter address, route and MTU, down/up across service
  restarts, starts the app, logs out and uninstalls.
- Flutter: tests for the local API client.

## v0.5.0 — 2026-12-09

New platform: Android. The peer app is a Flutter GUI app.

### Android
- APKs for Android 7 (API 24) and later: `arm64-v8a`, `armeabi-v7a`,
  `x86_64` and `universal`. One app for phone, tablet and car head unit.
- The tunnel runs in the Go core (`core/mobile`, gomobile `.aar`) inside an
  Android `VpnService`. Its UDP sockets stay outside the VPN (`protect`).
- The APKs use a debug signing key. Sign them again for a store.

### Flutter app
- Screens: sign-in (server, auth key, device name), Status (connect,
  counts, this device, routes), Peers (path direct/relay, latency), Settings
  (account, logs, sign out).
- Layouts: phone with a bottom bar; tablet and car with the web sidebar.
  The car layout has larger buttons and menu rows.
- Theme, logo and launcher icons are the same as the web UI.

### Core
- New `core/mobile`: Login, Start, Stop, Status, Logs, and a `Platform`
  interface (Protect, Configure, Log) for the OS part.
- New `engine.Enroll`, shared by the Linux CLI and the mobile core.

### Docs
- New user manual `docs/manual.md`: install the server, make auth keys,
  enroll peers (Linux, Android, OpenWrt), approve, add rules, check the
  path, connect a site LAN, and fix problems.

### Tests
- `test/mobile/run.sh`: the mobile core in a network namespace connects to a
  Linux peer. It checks the direct path and pings both ways.
- 6 Flutter tests: sign-in, connect, peers, sign out, tablet and car layouts.
- OpenWrt test: retries the first rpcd status call.

## v0.4.3 — 2026-12-09

Run the server on a machine that also hosts other systems.

### Server
- Behind a reverse proxy on the same machine, the server takes the client
  address from `X-Real-IP` or `X-Forwarded-For`. It trusts these headers only
  from a loopback address. Before, all users shared one sign-in rate limit
  (127.0.0.1) and the audit log showed 127.0.0.1.

### Deploy
- `deploy.sh --local`: the web UI and API listen on `127.0.0.1` only, and
  ufw does not open the web port. Use it with your nginx or Caddy.
- New `deploy/nginx-snatchpark.conf`: own host name, or a path (`/vpn`) on a
  shared host name with `base_path`.
- README: "Share a machine with other systems" lists the ports and how to
  change them.

## v0.4.2 — 2026-12-09

Fix: a flaky OpenWrt test stopped the v0.4.1 release.

### Tests
- `test/openwrt/run.sh` retries the pings for 6 s. When both peers start the
  WireGuard handshake at once, WireGuard retries after about 5 s.
- The log-out check retries for 5 s and prints the output when it fails.
- v0.4.1 has no GitHub release. v0.4.2 has the v0.4.1 changes (Users page).

## v0.4.1 — 2026-12-09

Users page: clearer password button and role descriptions.

### Web UI
- The "PW" button on the Users page is now "Change password". The dialog
  title and its button say "Change password" too.
- New "Roles" card on the Users page: what an admin and an operator can
  change, can only view, and cannot open.
- The Role field in "Add user" and "Edit user" shows a short description
  of the chosen role.

### Tests
- The web UI smoke test checks the button and the Roles card.

## v0.4.0 — 2026-12-09

The server web port is easy to change.

### Deploy scripts
- `./scripts/deploy.sh user@server --port 9443` sets the web UI and API port
  (`listen` in `/etc/spvpn/server.yaml`). A host part such as `127.0.0.1`
  stays. Without `--port`, the port in the config stays (default 8080).
- Before the change, the script checks that no other program uses the port.
- On an upgrade with a new port, the script saves the old config, moves the
  ufw rule to the new port and warns that enrolled peers keep the old URL.

### Docs
- `config.example.yaml` and the README explain `listen` and `SPVPN_LISTEN`.

### Plan
- The next phases move up one version: Flutter + Android v0.5.0, Windows
  v0.6.0, iOS + macOS v0.7.0, Flutter Linux GUI v0.8.0.

## v0.3.2 — 2026-12-09

Fix: LuCI "Log out" could still show the router as running.

### LuCI app
- Log out waits (at most 5 s) until the daemon has exited.
- Status reports "not enrolled" as soon as the peer state is deleted.
- v0.3.1 has no GitHub release: this fault stopped its release run. v0.3.2
  has the v0.3.1 deploy script changes too.

## v0.3.1 — 2026-12-09

Fix: `deploy.sh` failed on a machine without Go.

### Deploy scripts
- `deploy.sh` downloads the server binary of release `vVERSION` from GitHub
  when Go is not installed (amd64, arm64). `--download` forces this.
- A target of `127.0.0.1` or `localhost` no longer sets the TURN relay to a
  loopback address. The script uses the server's own LAN address and tells
  you to use `--public-ip` for peers outside the network.
- All scripts use one SSH connection, so SSH asks for the password once.

## v0.3.0 — 2026-12-09

OpenWrt peer with a LuCI app.

### OpenWrt packages
- `snatchpark`: the `spvpn` daemon as a procd service with UCI config
  `/etc/config/snatchpark` (enabled, server, port). It adds the network
  interface `spvpn`, the firewall zone `spvpn` (device `spvpn0`) with
  forwardings to and from `lan`, and a WAN rule for UDP 41641 (better hole
  punching). The state stays in `/etc/spvpn/` across reboots and sysupgrade.
- `luci-app-snatchpark`: VPN, SnatchPark VPN in LuCI. The Status page
  enrolls the router (server URL and auth key) and shows the overlay IP,
  endpoints, relay, routes, site NAT, traffic and each peer's path
  (direct, relay, offline). Settings: enable, UDP port. Restart and log out.
- Formats: `.ipk` for OpenWrt 24.10, `.apk` for OpenWrt 25.12 (not signed:
  `apk add --allow-untrusted`).
- Targets: x86_64, aarch64_generic, aarch64_cortex-a53, aarch64_cortex-a72,
  arm_cortex-a7_neon-vfpv4, arm_cortex-a9_vfpv3-d16, arm_cortex-a15_neon-vfpv4,
  arm_cortex-a7, mipsel_24kc, mips_24kc.

### Peer CLI
- On OpenWrt, `spvpn` uses `/etc/spvpn/state.json` and `/var/run/spvpn.sock`
  and prints OpenWrt service hints.

### Plan
- Every Flutter peer app is a GUI app, also on Linux (v0.7.0 is required,
  not optional). OpenWrt uses LuCI.

### Tests
- `test/openwrt/run.sh`: boots the official OpenWrt 24.10 and 25.12 images
  in Docker, installs the packages, enrolls through the LuCI rpcd plugin,
  checks a direct path, pings both ways, the fw4 rules and log out.
- `test/openwrt/luci.mjs`: opens the LuCI Status and Settings pages in a
  browser and saves screenshots. 17 checks per OpenWrt release.

### Known limits
- Tested in Docker on x86_64 only, not on router hardware.
- Removing the package keeps the config, state and firewall zone.

## v0.2.4 — 2026-12-09

The Flutter app has the theme and style of the web UI. The tunnel screens
come in v0.4.0, so this release changes nothing for users.

### Flutter app (`apps/spvpn/`)
- `lib/theme/sp_colors.dart`: the web UI colors and sizes
  (`server/web/css/style.css`, `:root`): background `#1E1E1D`, cards
  `#262626`, controls `#2E2E2E`, border `#3A3A3A`, accent `#FFE30A`, and
  the ok/warn/danger/info colors.
- `lib/theme/sp_theme.dart`: dark Material theme. Buttons, inputs, cards,
  dialogs, toasts, navigation, switches and progress bars look like the web UI.
- `lib/widgets/sp_widgets.dart`: `SpCard`, `SpStat`, `SpChip`,
  `SpConnDot`, `SpBrand` (web logo), `SpPageHead`, `showSpToast`.
- `lib/style_preview.dart`: one screen with all parts. Wide screens (tablet,
  car, desktop) get the web sidebar; phones get a bottom bar.
- Uses the `material_ui` package (Flutter 3.47 and later).

### CI
- New job: `flutter analyze` and `flutter test` (4 tests) on a GitHub-hosted runner.
- CI also runs on `claude/**` branches, to test before a release.

## v0.2.3 — 2026-12-09

The Flutter app uses the web UI logo and icon.

### App brand files (`apps/spvpn/assets/brand/`)
- `scripts/brand-icons.py` makes the app logo and icons from
  `server/web/img/snatchpark-logo.png` and `snatchpark-icon.png`.
- Icons: square 1024 px for iOS and Android, adaptive foreground for Android
  (background `#FFD203`), rounded 1024 px for macOS, Windows and Linux.
- `apps/spvpn/flutter_launcher_icons.yaml` makes the platform icons when the
  Flutter app is built (v0.4.0).
- CI checks that the app logo and icon are the same files as the web UI ones.

## v0.2.2 — 2026-12-09

Plan change: peer apps use Flutter. No code change.

### Plan
- One Flutter app gives the peer screens on Android, iOS, macOS, Windows and
  Linux. The VPN tunnel stays in the Go core, with a thin native part per OS
  (Android `VpnService`, Apple Network Extension, Windows service).
- OpenWrt stays a Go package with a LuCI page.
- New order: v0.3.0 OpenWrt, v0.4.0 Flutter + Android, v0.5.0 Windows,
  v0.6.0 iOS + macOS, v0.7.0 Flutter Linux GUI, v1.0.0 hardening.

## v0.2.1 — 2026-12-09

Fix: the release job failed to download the build files.

### Release workflow
- The release job downloads only the `linux-*` build files. Before, it also
  tried to download the Docker build record, and the download failed.
- v0.2.0 has no GitHub release because of this fault. Use v0.2.1.

## v0.2.0 — 2026-12-09

Relay is the last option; server deploy scripts; tags made by the release workflow.

### Peer core
- The TURN relay is now the last option. A peer first tries a direct
  (peer-to-peer) path for 6 seconds: it pings all endpoints and asks the
  server for a coordinated punch. Only then does traffic use the relay.
- When a direct path is lost, the peer searches for a new direct path for
  6 seconds before it uses the relay. New endpoints start a new search.
- Peers with no endpoints (relay only) use the relay at once.
- The status shows `relay` only when the relay carries traffic.

### Server deploy scripts (`scripts/`)
- `./scripts/deploy.sh user@server [--public-ip IP] [--host NAME]`: builds the
  server for the server's CPU, copies it over SSH, installs the systemd unit,
  writes `/etc/spvpn/server.yaml` on the first install, opens ufw ports and
  checks `/api/health`. An upgrade keeps the config and backs up the database.
- `./scripts/reset.sh user@server [-y]`: backs up and deletes the database.
  The server starts empty with `admin`/`admin`.
- `./scripts/uninstall.sh user@server [--purge] [-y]`: removes the service and
  binary. `--purge` also removes the config, data, ufw rules and user
  (after a backup in `/var/backups`).
- `SSH_OPTS` adds ssh options, for example `SSH_OPTS="-p 2222"`.

### Release workflow
- A `VERSION` change on `main` starts the release. The workflow creates the
  tag `vX.Y.Z` and the GitHub release. A tag push or a manual run also works.
  An existing release is not built again.

### Tests
- Unit test: the relay is not used while the direct search runs.
- e2e: web fetches retry while the hole punch runs (the relay waits 6 s).

## v0.1.0 — 2026-12-09

First release: server, web UI, peer core and the Linux peer.

### Server (`spvpn-server`)
- Control API for peers: enroll with an auth key, long-poll for the netmap,
  call-me-maybe for coordinated hole punching.
- STUN server and TURN relay on one UDP port (3478). TURN credentials are
  short-lived (TURN REST style, HMAC). The relay forwards only between
  allocations on this server.
- Access rules, deny by default. Sources and destinations: everyone, peer,
  group, tag, site, subnet. Protocol any/tcp/udp/icmp and port ranges.
- Sites with many local subnets. Each subnet gets a unique mapped range, so
  two sites can use the same LAN range (System A and System B on 10.0.0.0/8).
  Subnets of one site can talk to each other (option per site). Sites never
  talk to other sites without a rule.
- SQLite database (pure Go). Audit log of admin changes.
- Users with roles admin and operator. Seeded `admin`/`admin` must set a new
  password first. Session cookie (HttpOnly, SameSite=Strict), `X-SP-Request`
  header against cross-site posts, sign-in rate limit, idle sign-out.

### Web UI
- Same theme, layout and code structure as the Mainboard OTA portal.
- Pages: Dashboard, Peers (approve, tags, site router), Sites & Subnets
  (mapped address finder), Groups, Access Rules (with a reachability matrix),
  Auth Keys, Settings, Audit Log, Users, Change password.
- Operators manage peers, subnets and auth keys; they only view groups and rules.

### Peer core and Linux peer (`spvpn`)
- WireGuard (wireguard-go) over one UDP socket that also carries disco
  pings/pongs and STUN. Direct path first, TURN relay as fallback, re-checked
  every 4 seconds.
- Hole punching: both peers ping all candidates when the netmap arrives;
  the lower peer ID starts a coordinated punch through the server every 40 s
  while there is no direct path. Addresses that do not answer are only tried
  in a punch, so stale NAT entries expire.
- Inbound packet filter with connection tracking; site NAT (1:1 mapped↔real)
  with masquerade to the LAN (nftables).
- `spvpn login | daemon | status | logout`, systemd service.
- Packages: `.deb` (amd64, arm64), AppImage (x86_64), tar.gz.

### Tests
- Unit tests: policy (System A/B isolation), IPAM, site NAT checksums,
  filter, disco, config, API flow.
- `test/e2e/run.sh`: 12 network namespaces. Checks direct paths through NAT,
  relay-only peer, both sites reachable, A and B isolated, one-way rules,
  deny by default. 17 checks.
- `test/ui/smoke.mjs`: Playwright test of the web UI.

### Known limits
- Two Linux NATs with port-restricted filtering can collide on simultaneous
  pings (conntrack port clash). The coordinated punch helps when the path has
  real latency; else the peers use the relay.
- Windows and Apple devices do not route `240.0.0.0/4`. Sites they must reach
  need mapped ranges from `100.96.0.0/11` (LAN ranges up to /11) or a mapped
  CIDR set by hand.
- IPv4 only inside the tunnel.

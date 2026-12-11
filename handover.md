# Handover — SnatchPark VPN

Read this first in a new session. Then read `README.md` and `releases.md`.

## Working rules (from the owner)

- **Reply format** (every reply, in English, Simplified Technical English):
  1. Answer first, then reason, then steps.
  2. One screen, at most 15 lines.
  3. One idea per sentence, at most 20 words.
  4. Active voice; steps are commands.
  5. One word for one meaning; no synonyms.
  6. No preamble, proverbs or empty sentences.
  7. Do not repeat the owner's question.
- **Every fix or change is a pre-release** (owner rule since 0.8.8; semantic
  versioning; `releases.md` header explains MAJOR/MINOR/PATCH):
  1. Bump `VERSION` to the next `X.Y.Z-rc.N` (the next rc of the coming
     production version; N starts at 1). Also `apps/spvpn/pubspec.yaml`.
  2. Add a `## vX.Y.Z-rc.N — YYYY-MM-DD` section at the top of `releases.md`.
  3. Update this file (current version, state, open items).
  4. Run the tests (`make test`, `make e2e` as root, UI smoke test).
  5. Commit, push to `main` (`git push origin HEAD:main`), also push the
     session branch if the session names one.
  6. The `VERSION` change on `main` starts `.github/workflows/release.yml`.
     It creates tag `vX.Y.Z-rc.N` and a GitHub **pre-release**. A session
     cannot push tags (the git proxy refuses them), so do not push tags.
- **Production release only when the owner asks.** Set `VERSION` to `X.Y.Z`.
  Add `## vX.Y.Z — date` at the top of `releases.md`: it concludes all
  `vX.Y.Z-rc.*` sections since the previous production version (merge them
  into one list; keep the rc sections below). The workflow then makes the
  release "Latest" and moves the Docker tag `latest`.
- **Version forms:** `scripts/version.sh full|num|n|code|pre|opkg|apk`.
  deb/ipk use `X.Y.Z~rcN` inside (sorts before `X.Y.Z`); apk uses
  `X.Y.Z_rcN`; file names on the release use `X.Y.Z-rc.N`. Android/Apple
  build number = `(MA*10000+MI*100+PA)*100 + N` (production N = 99). MSI
  version `X.Y.Z.N` with `AllowSameVersionUpgrades`.
- **CI runners:** the repository is public, so workflows use GitHub-hosted
  runners (`ubuntu-latest`; later `windows-latest`, `macos-latest`). Use a
  self-hosted runner only if the repository becomes private.
- **Front-end:** follow the theme, style and code format of the Mainboard OTA
  portal (`monarsh/Mainboard-OTA-Firmware`, `front-end/`): plain JS modules,
  `css/style.css`, `js/api.js`, `js/ui.js`, `js/pages/*.js`, dark theme with
  yellow accent, sidebar navigation, cards, data tables, modals and toasts.
- **Commit trailer:** end commit messages with the session's attribution lines.
  Put no model names in code, commits or docs.
- **Secrets:** never commit keys, passwords or a real `server.yaml`.

## Current version: 0.9.0-rc.3 (pre-release; last production: 0.8.7)

Phase 1 is done: server, web UI, peer core, Linux peer, packages, Docker
image, CI and release workflows. v0.2.0 adds:

- **Relay last:** `core/magicsock/magicsock.go` (`directGrace` 6 s,
  `relayAllowed`, `searchFrom`). Traffic uses the TURN relay only after
  6 s with no direct path. Test: `core/magicsock/path_test.go`.
- **Deploy scripts:** `scripts/deploy.sh`, `reset.sh`, `uninstall.sh`
  (run from a local machine with `user@server`); `scripts/remote.sh` runs
  on the server with sudo; `scripts/lib.sh` has shared ssh helpers.
- **Release workflow** creates the tag from `VERSION`.
- v0.9.0-rc.3: disco pong carries IPv6 observed addresses (16 bytes + port;
  IPv4 keeps 4 + port). rc.2 CI showed a panic in `disco.Seal` on an IPv6
  ping. rc.1 and rc.2 were never published (no tags).
- v0.9.0-rc.2: `spvpn netcheck` (`core/netcheck`: STUN over udp4 and udp6
  to the server STUN + `netcheck.PublicSTUN`; MappingVariesByDestIP needs two
  server IPs; `portmap.Probe`; `Report.Text()` in the tailscale layout).
  CLI runs it in its own process (STUN list from the daemon status `stun`, or
  `--server`). Local API `GET /netcheck`, mobile `Netcheck()`, app Settings
  card (keys `netcheck-run`, `netcheck-report`). Kotlin `MainActivity` and
  Swift `TunnelChannel` handle "netcheck". e2e 21 checks.
  - v0.9.0-rc.1 CI had two failures, fixed here: the IPv6 unit test never read
    its sockets (now `openConn` runs the receive funcs); the Windows runner
    lacked `unzip` for flutter-action.
- v0.9.0-rc.1: router port mapping and IPv6 paths.
  - `core/portmap`: PCP -> NAT-PMP (on "unsupported version") -> UPnP IGD
    (SSDP multicast + unicast to the gateway, SOAP AddPortMapping, lease-0
    retry on 725, new port on 718/727). Gateways: `/proc/net/route`, then
    x.y.z.1 of each private address. A non-public external IP is refused.
  - `core/magicsock`: `pc6` (udp6 socket, same port, optional),
    `socks.write` picks the family; `LocalAddrs6`; `updatePortMap` runs from
    `maintain` (renew at lifetime/2, retry 5 min); `PortMapping()`;
    `Options.NoPortMap`. Unmap in `Shutdown`.
  - Server `validEndpoints` accepts global/ULA IPv6.
  - e2e: `nat4` hard NAT + `test/e2e/pmpd`; control run without pmpd gives
    relay. The container here has no IPv6 kernel support: the IPv6 path
    test runs only in CI (`SPVPN_REQUIRE_IPV6=1`).
  - Owner's real network (Tailscale netcheck): hard NAT on the PC, no IPv6,
    no UPnP/NAT-PMP; Tailscale also relays (DERP sin). A direct path there
    needs UPnP/NAT-PMP on the router, a UDP 41641 forward, or IPv6.
- v0.8.8-rc.1: pre-release process (`scripts/version.sh`, `release.yml`
  `--prerelease`, Docker `latest` only for production).
- Live test on the real server: the owner's second run did not appear in
  Actions (last run 48538095408). Wait for the owner to start it again with a
  **reusable** key in `SPVPN_LIVE_AUTHKEY`.
- v0.8.7: `test/live/run.sh` pings only when Android has an overlay IP (a
  ping to the runner's own tunnel IP gave a false pass). The secret
  `SPVPN_LIVE_AUTHKEY` must be a **reusable** key with tag `livetest`; two
  peers sign in with it. First real-server run (48538095408) failed for a
  one-use key.
- v0.8.6: rule form tags = peers + auth keys + rules, plus a free field
  "Other tags" per side (`#r-src-tags`, `#r-dst-tags` in
  `server/web/js/pages/rules.js`).
- v0.8.5: workflow "Live test (real server)" (manual, `workflow_dispatch`):
  Linux .deb + Android APK in an emulator (API 30, x86_64) on one runner.
  `test/live/run.sh` and `android_ui.py` (adb + uiautomator; Flutter nodes are
  visible there). Secrets `SPVPN_LIVE_SERVER`, `SPVPN_LIVE_AUTHKEY`; input
  `target: local` runs its own server. Logs of this public repo are public.
  The test peers stay on the server: delete them on the Peers page.
- v0.8.4: `UI.copyText` (`server/web/js/ui.js`) falls back to a hidden
  textarea + `execCommand("copy")` when there is no secure context (plain
  HTTP). Test: step "copy buttons work without the Clipboard API" in
  `test/ui/smoke.mjs`.
- v0.8.3: manual part "Choose the overlay range" (CGNAT block, change only
  before peers enroll: `overlay_cidr` goes to peers as the tunnel route, and
  old addresses are not moved).
- v0.8.2: complete user manual (sections 1-11 and Problems) with Mermaid
  diagrams and pictures in `docs/images/` (web, app, luci). Keep section 11
  (config keys, commands, files, ports) in step with the code.
  New pictures: web UI with `sudo SPVPN_SHOTS=DIR BIN=$PWD/bin ./test/e2e/run.sh`
  (`test/ui/shots.mjs`); app from the CI artifact `app-screenshots`
  (`apps/spvpn/test_screens/`, needs `SHOT_FONTS`); LuCI from the CI
  artifact `openwrt-24.10-screenshots`. The app theme now sets the platform
  font family on all styles (`t()` in `sp_theme.dart`): without it, styles
  with no family render as boxes in widget tests.
- v0.8.1: `deploy.sh --public-ip` accepts a domain (looks it up, sets `--host`).
  The relay (`server/internal/relay/relay.go`) needs an IP in `turn_public_ip`:
  a name there falls back to 127.0.0.1. `public_host` is written only in a new config.
- v0.8.0: Linux GUI and the Linux daemon on `core/localapi`. See "Linux GUI" below.
- v0.7.0: iOS and macOS. See "iOS and macOS" below.
- v0.6.0: Windows. See "Windows" below.
- `docs/manual.md`: user manual (server to peer connection). Update it when
  a web UI label, CLI command or install step changes.
- v0.5.0: Android. See "Android" below. The Flutter app now has the real
  screens (`apps/spvpn/lib/screens/`) and the style preview is gone.
- v0.4.3: shared machines. `clientIP` (`server/internal/api/server.go`)
  trusts `X-Real-IP`/`X-Forwarded-For` from loopback only (test
  `clientip_test.go`). `deploy.sh --local` sets `listen: "127.0.0.1:PORT"`
  and skips the ufw web rule. Example proxy: `deploy/nginx-snatchpark.conf`.
- v0.4.2: OpenWrt test retries pings (WireGuard handshake race, about 5 s)
  and the log-out check. v0.4.1 has no release (its run failed on that test).
  Open item: the first WireGuard handshake can take 5 s when both peers
  start it at once ("handshakeZeroed" in the log).
- v0.4.1: Users page: "PW" button renamed "Change password"; Roles card and
  role hints (`ROLE_INFO` in `server/web/js/pages/users.js`). Keep
  `ROLE_INFO` in step with the `admin(...)`/`op(...)` routes in
  `server/internal/api/server.go` and `ROLE_ACCESS` in `main.js`.
- v0.4.0: `deploy.sh --port N` sets the web UI/API port (`listen` in
  `/etc/spvpn/server.yaml`, host part kept). `remote.sh` checks that no other
  program uses the port, moves the ufw rule and saves the old config. The
  phase versions below moved up by one (semver: a new option is MINOR).
- v0.3.2: fixes a race in the LuCI rpcd plugin log out (flaky OpenWrt test).
  v0.3.1 has no release (its release run failed on that test).
- v0.3.1: `deploy.sh` works without Go (downloads the release binary),
  replaces a loopback TURN address with the server's LAN address, and all
  scripts share one SSH connection (`scripts/lib.sh`, ControlMaster).
  Tested here with stand-in ssh/scp commands; `remote.sh install` still
  needs a test on a real server with systemd.
- v0.3.0 adds OpenWrt: `snatchpark` (Go daemon, procd service, UCI config,
  firewall zone) and `luci-app-snatchpark` (rpcd plugin + Status/Settings
  views). `.ipk` for OpenWrt 24.10, `.apk` for OpenWrt 25.12, 10 targets.
  See "OpenWrt" below.
- **Owner rule:** every Flutter peer app is a GUI app (Android, iOS, macOS,
  Windows and Linux). OpenWrt is the only exception: it uses LuCI.
- v0.2.4 adds the Flutter app theme (`apps/spvpn/lib/theme/`) and web-style
  widgets (`apps/spvpn/lib/widgets/sp_widgets.dart`), with a style preview
  screen and 4 widget tests. Change `sp_colors.dart` when `style.css`
  `:root` changes. Flutter 3.50 moved Material to package `material_ui`:
  import `package:material_ui/material_ui.dart`, not `flutter/material.dart`.
  This container cannot download the Flutter SDK (blocked); CI job
  "Flutter app" runs analyze and test. Push to the session branch first:
  CI runs on `claude/**`.
- v0.2.3 adds the Flutter app brand files: `apps/spvpn/assets/brand/`
  (made by `scripts/brand-icons.py` from the web logo) and
  `apps/spvpn/flutter_launcher_icons.yaml`. The app must use the same logo
  and icon as the web UI. CI checks the copies.
- v0.2.2 changes the plan: peer apps use Flutter (see "Next phases").
- v0.2.1 fixes the release job (download only `linux-*` artifacts).
  v0.2.0 built, but its release step failed, so it has no GitHub release.
- v0.1.0 has no tag and no GitHub release (the tag push failed). Run the
  release workflow by hand only if v0.1.0 files are needed.

### Layout

| Path | Content |
|---|---|
| `pkg/proto` | JSON types shared by server and peers (register, poll, netmap) |
| `server/cmd/spvpn-server` | Server main: config, DB, relay, API, web UI |
| `server/internal/api` | Admin API (`/api/...`), peer API (`/api/v1/register`, `/poll`, `/callmemaybe`), sessions |
| `server/internal/policy` | Rules → per-peer view (peers, routes, filter, NAT). Deny by default |
| `server/internal/ipam` | Overlay IPs, mapped ranges for site subnets |
| `server/internal/relay` | STUN + TURN (pion/turn), relay-to-relay only |
| `server/internal/db` | SQLite schema (modernc, no cgo) |
| `server/web` | Web UI (embedded with `go:embed`) |
| `core/magicsock` | `conn.Bind` for wireguard-go: direct path / relay / spray, disco, STUN, TURN client |
| `core/disco` | Sealed ping/pong (NaCl box) |
| `core/filter` | Inbound filter + connection tracking |
| `core/sitenat` | 1:1 mapped↔real NAT with checksum update |
| `core/engine` | Runs a peer: WireGuard device, TUN wrapper, poll loop, status |
| `core/control` | HTTP client for the peer API |
| `clients/linux` | `spvpn` CLI/daemon, Linux router (`ip`, `nft`) |
| `packaging/` | nfpm (.deb), systemd units, AppImage |
| `deploy/` | `config.example.yaml`, Dockerfile, docker-compose |
| `scripts/` | `deploy.sh`, `reset.sh`, `uninstall.sh` (local → server over SSH) |
| `test/e2e/run.sh` | Namespace test (17 checks) |
| `test/ui/smoke.mjs` | Playwright web UI test |
| `test/mobile/run.sh` | Mobile core namespace test (5 checks) |
| `test/localapi/run.sh` | Local API service namespace test (13 checks) |

### Key design points

- Overlay `100.64.0.0/16`. Mapped pools `100.96.0.0/11` then `240.0.0.0/4`.
- Site router = peer with `site_id`; each subnet names its router peer.
  The router gets `site_nat` mappings and `snat` in its netmap.
- Peers route only mapped ranges, never real LAN ranges, so equal LANs in
  two sites never clash.
- Policy: `server/internal/policy/policy.go` `Compute`. Each rule adds an inbound
  filter on the destination owner, peers on both sides, and routes for mapped
  ranges. Intra-site rule is implicit when the site option is on.
- The netmap version changes on every config change, endpoint change or peer
  coming online; polls wake at once.
- wireguard-go roaming is off (`DisableSomeRoamingForBrokenMobileSemantics`);
  the endpoint is always `peer-<id>` and magicsock chooses the path.

### OpenWrt

| Path | Content |
|---|---|
| `clients/openwrt/snatchpark/files/` | `/etc/init.d/snatchpark` (procd), `/etc/config/snatchpark`, `uci-defaults` (network `spvpn`, firewall zone `spvpn` on device `spvpn0`, forwardings with `lan`, WAN UDP rule), `keep.d` |
| `clients/openwrt/snatchpark/scripts/` | `postinst`, `prerm` (shared by opkg and apk) |
| `clients/openwrt/luci-app-snatchpark/files/` | rpcd plugin `/usr/libexec/rpcd/snatchpark` (status, login, logout, restart), menu, ACL, views `status.js` and `settings.js` |
| `packaging/openwrt/build.sh` | Builds `.ipk` for 10 targets and the stage; `ONLY_ARCH=x86_64` for one |
| `packaging/openwrt/build-apk.sh` | Builds `.apk` from the stage in `alpine:3.23` (OpenWrt's apk has no `mkpkg`); arch `all` becomes `noarch` |
| `test/openwrt/run.sh` | Boots the official OpenWrt image (procd) in Docker, installs, enrolls via ubus, checks direct path, pings, fw4 rules (`fw4 print`), LuCI pages (`luci.mjs`, Playwright) |

- State is in `/etc/spvpn/state.json` (flash; `/var` is RAM). Socket
  `/var/run/spvpn.sock`. The CLI picks these paths on OpenWrt itself.
- Depends: `kmod-tun ip-full nftables`; LuCI app: `luci-base rpcd`.
- `.apk` files are not signed: `apk add --allow-untrusted`.
- Not tested on real router hardware; only in the Docker image (x86_64).
- Removing the package keeps the config, state and firewall zone.

### Android (v0.5.0)

| Path | Content |
|---|---|
| `core/mobile/` | gomobile API: `Login`, `Logout`, `IsEnrolled`, `Server`, `Start(stateDir, hostname, os, Platform)`, `Stop`, `Running`, `Status` (JSON `{running, error, version, status}`), `Logs`. `Platform` = `Protect(fd)`, `Configure(json) fd`, `Log`. `tun.go`: swappable fd TUN; `router.go`: calls `Configure` only when the address or routes change |
| `core/engine/enroll.go` | `Enroll`: shared by the Linux CLI and `core/mobile` |
| `apps/spvpn/android/` | Flutter Android project (from `flutter create`). `SpVpnService.kt` (VpnService, implements `Platform`), `MainActivity.kt` (channel `spvpn/tunnel`). minSdk 24. `app/libs/spvpncore.aar` is built, not committed |
| `apps/spvpn/lib/tunnel/` | `TunnelApi`, `ChannelTunnel` (MethodChannel), `FakeTunnel` (tests), `TunnelController` (polls status each second) |
| `apps/spvpn/lib/screens/` | sign-in, `HomeShell`, Status, Peers, Settings; `layout.dart`: phone < 720 px wide, car = wide and height <= 600 |
| `test/mobile/` | `mobilepeer` (Linux `Platform` on `/dev/net/tun`) and `run.sh` (netns test, 5 checks) |
| `tools/tools.go` | Keeps `golang.org/x/mobile` in `go.mod` for `gomobile bind` |

- Channel methods: `platform`, `version`, `isEnrolled`, `server`, `login
  {server, authkey, hostname}`, `logout`, `connect` (asks VPN permission;
  returns false when refused), `disconnect`, `status`, `logs`.
- Build: CI job "Android APK" runs `gomobile init`, `make android-core`
  (NDK 27 on the runner), then `flutter build apk`
  (split per ABI and universal). `-checklinkname=0` is needed: pion uses
  `wlynxg/anet`, which links to `net.zoneCache` on Android. versionCode = MAJOR*10000+MINOR*100+PATCH.
  Artifact `pkg-android` goes into the release.
- Launcher icons: `python3 scripts/brand-icons.py` also writes the Android
  `mipmap-*` icons and the adaptive icon.
- APKs use the debug key. Not tested on a real device or emulator here:
  only the Go core (netns test) and Flutter widget tests run in CI.
- No foreground notification: the system binds the VpnService. Android may
  still stop the app under memory pressure; add a notification if needed.
- No EventChannel: the app polls `status` each second.

### Linux GUI (v0.8.0)

- **Daemon:** `clients/linux/cmd/spvpn/main.go` runs `localapi.Service`
  (`DefaultUp: true`, `Watch` every 5 s starts the tunnel when the state
  file appears). The API is on the unix socket `/run/spvpn/spvpn.sock`
  (OpenWrt: `/var/run/spvpn.sock`), mode 0666. The socket is removed on exit
  (the OpenWrt rpcd logout waits for that).
- **Rights:** `authorize()` reads SO_PEERCRED. GET is open. Other methods
  need uid 0, or the group `snatchpark` (primary or extra group). Do not use
  the group `spvpn`: the server package uses it for the server account.
- **CLI:** `login` with a running daemon and no `--state` calls POST /login;
  with `--state` (OpenWrt rpcd, e2e) it writes the state file, then calls
  POST /up. `status --json` prints `engine.Status` and fails when the tunnel
  is down (LuCI and the tests use it). `up`/`down`/`logs`/`logout` use the
  socket; `logout` falls back to deleting the state file.
- **App:** `LocalApiTunnel.unix()` in `apps/spvpn/lib/tunnel/local_api_tunnel.dart`
  (HttpClient `connectionFactory` to a unix socket, no token). Env
  `SPVPN_SOCKET` changes the path (smoke test).
- **Template:** `apps/spvpn/linux/` came from `flutter create --platforms=linux`
  (in CI). Changes: `BINARY_NAME spvpn-gui`, title "SnatchPark VPN",
  1100x760, background `#1E1E1D`, icon `data/snatchpark-vpn.png`.
- **Packages:** `packaging/linux-gui/` (`build.sh`, `nfpm.yaml`, AppRun,
  .desktop). CI job `linux-gui` builds, runs both Linux tests and uploads
  `pkg-linux-gui` (.deb and AppImage, amd64 only).
- Open: no arm64 GUI build (Flutter Linux host is x64 on the runner); no
  tray icon; the AppImage uses the GTK 3 of the host.

### iOS and macOS (v0.7.0)

| Path | Content |
|---|---|
| `apps/spvpn/apple/PacketTunnel/` | `PacketTunnelProvider.swift` (runs `MobileStart` with `MobileUseUTUNHeader(true)`; `Configure` sets `NEPacketTunnelNetworkSettings`, finds the utun fd with `getpeername`/`CTLIOCGINFO`, returns `dup(fd)`; answers app messages `status`, `logs`), Info and entitlements for iOS and macOS |
| `apps/spvpn/apple/Runner/TunnelChannel.swift` | `spvpn/tunnel` channel: login/logout/isEnrolled/server in the app (Go core linked in the app too); connect/disconnect with `NETunnelProviderManager`; status/logs by `sendProviderMessage` |
| `apps/spvpn/apple/Shared/SharedStore.swift` | State folder: App Group container (Info.plist `SPVPNAppGroup` = build setting `SPVPN_APP_GROUP`), else Application Support |
| `apps/spvpn/ios/`, `apps/spvpn/macos/` | Flutter projects (from `flutter create`). `AppDelegate.swift` (iOS) and `MainFlutterWindow.swift` (macOS) start `TunnelChannel`. macOS app name "SnatchPark VPN" |
| `packaging/apple/add_tunnel.rb` | Adds the `PacketTunnel` target, files, frameworks (`Spvpncore.xcframework`, NetworkExtension, `-lresolv`) and the embed phase. CI runs it and fails if the committed `project.pbxproj` differs: run it on a Mac and commit the result (CI uploads `apple-xcodeproj` on failure) |
| `packaging/apple/unsigned.xcconfig` | CI only (`XCODE_XCCONFIG_FILE`): no code signing |
| `test/apple/` | `utunpeer` (core on a real utun, darwin) and `run.sh` (6 checks with `test/echopeer`) |

- `make apple-core` builds `apps/spvpn/apple/Frameworks/Spvpncore.xcframework`
  (not in git). Swift names: `MobileStart`, `MobilePlatformProtocol`, ...
- Bundle IDs: `com.snatchpark.spvpn` and `com.snatchpark.spvpn.PacketTunnel`.
  App Group default: `group.com.snatchpark.spvpn` (iOS),
  `$(TeamIdentifierPrefix)com.snatchpark.spvpn` (macOS).
- Not tested: the extension on a device or Mac (needs signing). Only the Go
  core on a real utun, the builds, and the Flutter tests run in CI.
- macOS outside the App Store (Developer ID) needs a system extension
  (`packet-tunnel-provider-systemextension`); this build has an app extension.
- The app hostname at sign-in: the device name (iOS 16+ gives a generic
  name such as "iPhone" without a special entitlement).

### Windows (v0.6.0)

| Path | Content |
|---|---|
| `core/localapi/` | `Service` (one engine: `Login`, `Up`, `Down`, `Logout`, `Status`, `Logs`; `want_up` in `prefs.json`) and `Handler` (HTTP API, token header `X-SPVPN-Token`, refuses `Origin`). `Client` for CLIs |
| `clients/windows/cmd/spvpn/` | `spvpn.exe`: Windows service `SnatchParkVPN` (`service`), CLI, `install`/`uninstall`, `run` (console). `router_windows.go`: winipcfg address, routes, MTU 1280; fixed wintun GUID |
| `apps/spvpn/windows/` | Flutter runner (from `flutter create`). Binary `SnatchParkVPN.exe` (not `spvpn.exe`: that is the service) |
| `apps/spvpn/lib/tunnel/local_api_tunnel.dart` | `TunnelApi` over the local API; `main.dart` picks it on Windows |
| `packaging/windows/` | `spvpn.wxs` (WiX v5: `Files` harvest, ServiceInstall, firewall UDP 41641, Start menu; keep the UpgradeCode) and `build.ps1` (wintun 0.14.1 with SHA256 check, VC++ runtime DLLs next to the app, MSI and zip) |
| `test/localapi/` | `lapeer` (the same service on Linux) and `run.sh` (13 checks) |
| `test/windows/run.ps1` | CI test on `windows-latest`: MSI install, enroll, adapter, down/up across restarts, app start, uninstall |

- Data: `%ProgramData%\SnatchPark\` (`localapi.token` readable by Users,
  `prefs.json`, `spvpn.log`); `private\state.json` (SYSTEM and
  Administrators only, protected DACL).
- Local API: `127.0.0.1:41112` (`SPVPN_API` changes it; the app uses the
  default). Any local user can control the VPN (like other VPN clients).
- Not done: tray icon, site router on Windows, ARM64 MSI, code signing,
  DNS. The GUI is checked only for a clean start in CI, not by a person.
- The Linux daemon still uses its own status socket; v0.8.0 (Linux GUI) can
  move it to `core/localapi`.

### Server deploy

```bash
./scripts/deploy.sh user@server [--port N] [--local] [--public-ip IP] [--host NAME]
./scripts/reset.sh user@server            # type RESET; -y skips the question
./scripts/uninstall.sh user@server --purge   # type UNINSTALL
```

Files on the server: `/usr/local/bin/spvpn-server`,
`/etc/systemd/system/spvpn-server.service`, `/etc/spvpn/server.yaml`,
`/var/lib/spvpn-server/` (database), backups in `/var/backups/spvpn-*`.
Without Go, `deploy.sh` downloads `spvpn-server_VERSION_linux_ARCH.tar.gz`
from the GitHub release, so `VERSION` must be a released version.
The remote part (`remote.sh`) is not tested on a real server yet.

### How to test

```bash
make test
sudo apt-get install -y iproute2 nftables iputils-ping   # once
make e2e
sudo BIN=$PWD/bin ./test/linux/run.sh   # daemon socket rights (makes 2 test users)
```

UI: start a server with a fresh DB, then
`NODE_PATH=$(npm root -g) node test/ui/smoke.mjs http://127.0.0.1:18080 /tmp/shots`.

### Open items

1. Linux NAT ↔ Linux NAT (both port-restricted) can clash on simultaneous
   pings. The coordinated punch needs real latency; the netns test uses a
   cone NAT for p2 because this kernel has no `netem`. Consider a port
   prediction or birthday probe later.
2. TURN over TCP/TLS 443 for networks that block UDP (server and client).
3. Windows/Apple cannot route `240.0.0.0/4`: offer an IPv6 4via6 option or
   ask admins to split /8 LANs.
4. Peer key expiry and re-authentication; admin TOTP (planned for v1.0.0).
5. DNS names for peers (MagicDNS-like) are not done.
6. The reachability matrix ignores ports (shows "any protocol").

## Next phases (plan, changed in v0.2.2: peer apps use Flutter)

One Flutter app gives the peer screens on Android, iOS, macOS, Windows and
Linux. The VPN tunnel stays in the Go core. Each OS has a thin native part,
because Flutter cannot run inside the OS tunnel process. Every Flutter peer
app is a GUI app, also on Linux. OpenWrt stays Go + LuCI (no Flutter).

| Version | Content |
|---|---|
| v0.3.0 | Done: OpenWrt `.ipk`/`.apk` + `luci-app-snatchpark` |
| v0.5.0 | Done: Flutter GUI app + `core/mobile` + Android (`VpnService`, `.aar`, minSdk 24, phone/tablet/car layouts, per-ABI and universal APK) |
| v0.6.0 | Done: `core/localapi` + Windows service (wintun) + Flutter Windows app + MSI. Tray icon not done |
| v0.7.0 | Done: iOS + macOS (Flutter app, packet tunnel extension, Go xcframework), unsigned builds, utun test |
| v0.8.0 | Done: Flutter Linux GUI, package `spvpn-gui` (.deb, AppImage), Linux daemon on `core/localapi` with group `snatchpark` |
| v1.0.0 | Hardening, admin TOTP, key expiry, docs |

### Flutter design

```
apps/spvpn/         Flutter app: sign-in, status, peers, settings; adaptive layouts
  android/ ios/ macos/ windows/ linux/   native tunnel parts
core/mobile/        gomobile API for Android, iOS, macOS
core/localapi/      local JSON API for the Linux daemon and the Windows service
clients/windows/    Go Windows service (wintun) + MSI
clients/openwrt/    Go .ipk + LuCI (no Flutter)
```

- **Bridge:** Flutter uses MethodChannel `spvpn/tunnel`: `login(server,
  authkey)`, `connect()`, `disconnect()`, `status()` (JSON of
  `engine.Status`), and an EventChannel for status changes.
- **core/mobile:** `Login`, `Start(stateDir, tunFD, protector)`,
  `Status() string`, `Stop()`. It uses `engine.New` with `engine.Config`:
  `TUN` from the fd, `ListenPacket` calls `protector.Protect(fd)`, and
  `Router` rebuilds the OS tunnel when routes change.
- **core/localapi:** move `serveStatus`/`status` from
  `clients/linux/cmd/spvpn/main.go` into a shared package. Add
  `POST /login`, `/up`, `/down`. Linux uses the unix socket. Windows uses
  `127.0.0.1` with a token file in `%ProgramData%`.
- **Theme:** use `SpTheme.dark()` and the `Sp*` widgets. Wide screens use
  the web sidebar; phones use a bottom bar (breakpoint 720 px).
- **Logo and icon:** same as the web UI. Use `assets/brand/snatchpark-logo.png`
  in the app and run `dart run flutter_launcher_icons` for the platform icons.
  Use brand yellow `#FFD203` and the dark theme of the web UI.
- **Apple:** the Network Extension needs signing to run. The release has
  unsigned builds; the owner signs them before install.
- **CI:** `ci.yml` adds `flutter analyze` and `flutter test`
  (`subosito/flutter-action`). `release.yml` adds Android on `ubuntu-latest`
  (Java 17, Android SDK, gomobile), Windows on `windows-latest`, Apple on
  `macos-latest`.

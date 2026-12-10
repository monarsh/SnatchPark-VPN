# SnatchPark VPN — User manual

This manual tells you how to go from an empty server to two peers that
connect. Do the steps in this order.

| Step | Who | Where |
|---|---|---|
| 1. Install the server | Admin | Your computer → server (SSH) |
| 2. First sign-in | Admin | Web UI |
| 3. Make an auth key | Admin or operator | Web UI → Auth Keys |
| 4. Install and enroll each peer | Device owner | Linux, Windows, Android, iOS, macOS, OpenWrt |
| 5. Approve the peers | Admin or operator | Web UI → Peers |
| 6. Add access rules | Admin | Web UI → Access Rules |
| 7. Check the connection | Anyone | Web UI → Dashboard, peer status |
| 8. (Optional) Connect a site LAN | Admin | Web UI → Sites / Subnets |

Words in this manual:

- **Peer:** a device in the VPN (PC, phone, router).
- **Overlay IP:** the VPN address of a peer, in `100.64.0.0/16`.
- **Auth key:** a one-time or reusable key that lets a device join.
- **Direct path:** peers send traffic to each other.
- **Relay path:** traffic goes through the TURN relay on the server. The
  peers use it only when no direct path works after 6 seconds.

---

## 1. Install the server

You need a Linux server with systemd and a public IP address (or a port
forward). Run this from your own computer:

```bash
./scripts/deploy.sh user@server
```

Options:

- `--port 9443`: use another web port (default 8080).
- `--local`: the web UI listens on 127.0.0.1 only. Use this when nginx or
  Caddy on the same machine publishes it (see `deploy/nginx-snatchpark.conf`).
- `--public-ip IP`: the public IPv4 address of the TURN relay. Default: the
  address of `user@server`. A domain also works: the script looks up its IP.
- `--host NAME`: the domain that peers use for STUN and TURN, for example
  `vpn.example.com`. Use it when the server has a domain. It is set only in a
  new config; to change it later, edit `public_host` in
  `/etc/spvpn/server.yaml` and restart `spvpn-server`.
- `--download`: use the release binary, also when Go is on your computer.

Examples:

```bash
./scripts/deploy.sh user@vpn.example.com          # IP and host from the domain
./scripts/deploy.sh user@10.0.0.5 --public-ip 203.0.113.10 --host vpn.example.com
```

`user@server` is the SSH address. With a domain there, the script sets
`--public-ip` and `--host` itself. With a NAT or port forward, give the
public IP with `--public-ip`.

Open these ports in the server firewall and in your cloud firewall:

| Port | Use |
|---|---|
| TCP 8080 (or your port) | Web UI and peer API |
| UDP 3478 | STUN and TURN |
| UDP 49160–49360 | TURN relay |

Use HTTPS in production. Put Caddy or nginx in front, or set `tls_cert` and
`tls_key` in `/etc/spvpn/server.yaml`.

## 2. First sign-in

1. Open `http://SERVER:8080` (or `https://your-host`).
2. Sign in as `admin` with password `admin`.
3. The server asks for a new password. Set it.
4. Optional: open **Users** and add more people.
   - **Admin:** can do everything, also users, settings and access rules.
   - **Operator:** can approve peers, make auth keys and see status. An
     operator cannot change users, settings or access rules.

## 3. Make an auth key

1. Open **Auth Keys**, then click **Create key**.
2. Fill in the form:
   - **Description:** for example "office PCs".
   - **Tags given to new peers:** for example `car`. Rules can use tags.
   - **Expires after (hours):** 0 means never.
   - **Reusable:** on = many devices can use the key. Off = one use.
   - **Pre-approved:** on = new peers join without approval (skip step 5).
3. Click **Create key**. Copy the key (`spk_...`) now. The server shows it
   only once. **Copy commands** gives the Linux commands with the key.

Keep the key secret. Anyone with a reusable key can add devices until you
**Revoke** it.

## 4. Install and enroll each peer

You need two values: the server URL (for example `https://vpn.example.com`)
and the auth key. Get the files from the GitHub release page.

### Linux (Debian, Ubuntu, Mint)

Desktop with the app (GUI):

```bash
sudo apt install ./spvpn_VERSION_amd64.deb ./spvpn-gui_VERSION_amd64.deb
sudo systemctl enable --now spvpn
```

1. Log out and log in again. The package added your user to the group
   `snatchpark`. Members of this group can connect without `sudo`.
2. Open **SnatchPark VPN** from the menu (or run `spvpn-gui`).
3. Enter the server URL and the auth key, then click **Sign in**.
4. The tunnel starts. **Disconnect** stops it until you click **Connect**.

Another user: `sudo usermod -aG snatchpark USER`, then that user logs out
and in. Other users can see the status, but they cannot change the VPN.

Server or desktop without the app (CLI):

```bash
sudo apt install ./spvpn_VERSION_amd64.deb
sudo systemctl enable --now spvpn
sudo spvpn login --server https://vpn.example.com --authkey spk_...
spvpn status
```

Add `--hostname NAME` to `login` to choose the peer name. `spvpn down`
stops the tunnel, `spvpn up` starts it, `spvpn logout` forgets the
enrollment. Other Linux systems: use the AppImages or the `.tar.gz`.

### Android (phone, tablet, car head unit; Android 7 or later)

1. Download the APK. Most phones: `spvpn-android-VERSION-arm64-v8a.apk`.
   Old 32-bit head units: `armeabi-v7a`. If you are not sure: `universal`.
2. Open the file and install it. Allow "install unknown apps" if Android asks.
3. Open **SnatchPark VPN**. Enter the **Server** URL and the **Auth key**.
   The **Device name** is optional. Tap **Sign in**.
4. On **Status**, tap **Connect**. Android asks for VPN permission: tap **OK**.

### Windows 10 and 11 (x64)

1. Download `spvpn-windows-VERSION-x64.msi` and run it. Windows asks for
   administrator rights. SmartScreen can warn because the file is not
   signed: click **More info** → **Run anyway**.
2. Open **SnatchPark VPN** from the Start menu.
3. Enter the **Server** URL and the **Auth key**, then click **Sign in**.
   The tunnel starts at once. It starts again after a reboot.
4. **Disconnect** on the Status page stops the tunnel. It stays down after a
   reboot until you click **Connect**.

Command line (PowerShell or cmd):

```powershell
& "C:\Program Files\SnatchPark VPN\spvpn.exe" login --server https://vpn.example.com --authkey spk_...
& "C:\Program Files\SnatchPark VPN\spvpn.exe" status
```

To let other peers ping this PC, allow ICMP in Windows Defender Firewall.
Windows puts the VPN adapter in the Public profile, which blocks ping.

### iPhone, iPad and Mac (iOS 15+, macOS 12+)

The release has unsigned builds. An admin with an Apple Developer account
signs them first (see "Sign the Apple apps" below). Then:

1. Install the app (TestFlight, App Store, or your company's distribution).
2. Open **SnatchPark VPN**. Enter the **Server** URL and the **Auth key**,
   then tap **Sign in**.
3. On **Status**, tap **Connect**. iOS or macOS asks to add a VPN
   configuration: tap **Allow** (enter the passcode or password if asked).
4. The VPN also shows in **Settings** → **VPN** (iOS) or **System Settings**
   → **VPN** (macOS).

#### Sign the Apple apps (admin, once)

You need a Mac with Xcode and an Apple Developer account.

1. Build the Go core: `make apple-core` (needs Go and gomobile).
2. Open `apps/spvpn/ios/Runner.xcworkspace` (or `apps/spvpn/macos/...`).
3. For the **Runner** and **PacketTunnel** targets, choose your **Team**.
4. Change the bundle IDs if you need to. The extension ID must be the app
   ID plus `.PacketTunnel`.
5. Set the build setting `SPVPN_APP_GROUP` to your App Group ID on both
   targets (iOS: `group.your.id`; macOS: `TEAMID.your.id`). Add the App
   Group and **Network Extension → Packet Tunnel** capabilities.
6. Build and distribute (Archive → TestFlight or Developer ID). For Mac
   apps outside the App Store, Apple asks for a system extension; this
   build uses an app extension (App Store or TestFlight).

### OpenWrt router

OpenWrt 24.10 (opkg). Copy the files for your router architecture to `/tmp`.
To find the architecture, run `opkg print-architecture`.

```bash
opkg update
opkg install /tmp/snatchpark_*.ipk /tmp/luci-app-snatchpark_*_all.ipk
```

OpenWrt 25.12 (apk; the files are not signed):

```bash
apk update
apk add --allow-untrusted /tmp/snatchpark-*.apk /tmp/luci-app-snatchpark-*-noarch.apk
```

Then open LuCI → **VPN** → **SnatchPark VPN** → **Settings**. Enter the
server URL and the auth key, and enroll. The **Status** page shows the peers.

## 5. Approve the peers

Skip this step if the key was **Pre-approved**.

1. Open **Peers**. New devices show **Needs approval**.
2. Click **Approve** on each peer that you know.
3. Optional: click the peer to set its **Name** and **Tags**.

A peer that waits for approval shows "waiting for approval" in its status.
It gets an overlay IP but no other peers until you approve it.

## 6. Add access rules

The network denies all traffic by default. Each rule lets a source reach a
destination. Replies to allowed connections always come back.

1. Open **Access Rules**, then add a rule.
2. **From (source):** choose who starts the connection.
3. **To (destination):** choose what they can reach.
4. **Ports:** empty means all ports. Example: `22, 443, 8000-8100`.
5. Save.

Selectors that you can use:

| Selector | Means |
|---|---|
| everyone (`*`) | All peers and subnets |
| `group:NAME` | Members of a group (make groups on the **Groups** page) |
| `tag:NAME` | Peers with this tag |
| `peer:NAME` | One peer |
| `site:NAME` | The site routers and all subnets of a site |
| `subnet:NAME` | One subnet |

Examples:

- Test network, all peers talk to all: From `everyone` → To `everyone`.
- Admins to one site: From `group:admins` → To `site:System A`.
- Car units to one server: From `tag:car` → To `peer:office-gw`, ports `443`.

Rule changes reach the peers in a few seconds. You do not restart anything.

## 7. Check the connection

**Web UI → Dashboard:** shows online peers, direct paths, relay paths and
the reachability table (who can reach whom).

**Linux:**

```bash
spvpn status
ping 100.64.0.2          # the overlay IP of the other peer
```

**Android:** the **Status** page shows "Connected" and your overlay IP. The
**Peers** page shows each peer with **direct** or **relay** and the latency.

**iOS and macOS:** the app **Status** and **Peers** pages.

**Windows:** the app **Status** and **Peers** pages, or `spvpn.exe status`.

**OpenWrt:** LuCI → VPN → SnatchPark VPN → **Status**.

Path values:

| Path | Means | What to do |
|---|---|---|
| direct | Best path, peer to peer | Nothing |
| relay | Through the TURN relay on the server | Works, but slower. Open UDP 41641 on the peer's router if you can |
| none / offline | No path | See "Problems" below |

The first connection can take up to 6 seconds while the peers try a direct
path.

## 8. (Optional) Connect a site LAN

Use this when VPN peers must reach devices on a LAN (cameras, PLCs, PCs)
that do not run SnatchPark.

1. Install a peer on a device in that LAN. This is the **site router**
   (an OpenWrt router or a Linux PC).
2. Open **Sites / Subnets** and add a site, for example "System A".
   - Keep **SNAT** on. Then the LAN hosts need no routes back to the VPN.
3. Add a subnet to the site:
   - **Real CIDR:** the LAN range, for example `10.0.0.0/8`.
   - **Mapped CIDR:** leave empty. The server chooses a unique range.
   - **Router peer:** the peer from step 1.
4. Add a rule, for example From `group:admins` → To `site:System A`.
5. To reach a LAN host, use its **mapped** address. Use **Find address** on
   the Sites page. Example: real `10.1.2.3` → mapped `240.1.2.3`.

Two sites can use the same LAN range (for example both `10.0.0.0/8`). Each
gets its own mapped range, and they stay apart unless a rule connects them.

---

## Problems

| Problem | Check |
|---|---|
| `login` fails | Server URL and port, HTTPS certificate, key not expired or revoked, one-use key not used |
| Peer waits for approval | Approve it on **Peers** |
| Peers online, but ping fails | Add an access rule. The default is deny |
| Path is always relay | Both peers are behind strict NAT. Open UDP 41641 on one side |
| Path is none | Server UDP 3478 and 49160–49360 are open; `turn_public_ip` is the public IP |
| Windows: "service is not running" | Start "SnatchPark VPN" in Services (`services.msc`), or reinstall the MSI |
| Windows: no ping from other peers | Allow ICMPv4 in Windows Defender Firewall (the VPN adapter is a Public network) |
| Linux: "permission denied ... group snatchpark" | `sudo usermod -aG snatchpark $USER`, then log out and in |
| Linux app: "service is not running" | `sudo systemctl enable --now spvpn` |
| iOS/macOS: Connect fails at once | The app is not signed with the Network Extension capability, or the App Group differs between app and extension |
| Android: Connect does nothing | Allow the VPN request. Turn off "Always-on VPN" for other VPN apps |
| Remove a device | **Peers** → delete. On the device: `spvpn logout`, or **Settings** → **Sign out** in the app. Windows: also uninstall in **Settings** → **Apps** |

Logs:

- Server: `journalctl -u spvpn-server -f`
- Linux peer: `journalctl -u spvpn -f`
- Android, iOS, macOS: app **Settings** → **Show logs**
- macOS: Console app, subsystem `com.snatchpark.spvpn`
- Windows: app **Settings** → **Show logs**, `spvpn.exe logs`, or
  `%ProgramData%\SnatchPark\spvpn.log`
- OpenWrt: `logread -e spvpn`

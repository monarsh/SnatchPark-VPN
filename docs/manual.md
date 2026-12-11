# SnatchPark VPN — User manual

This manual tells you how to go from an empty server to peers that
connect, and how to run the system after that. Do steps 1 to 8 in order.

| Step | Who | Where |
|---|---|---|
| 1. Install the server | Admin | Your computer → server (SSH) |
| 2. First sign-in | Admin | Web UI |
| 3. Make an auth key | Admin or operator | Web UI → Auth Keys |
| 4. Install and enroll each peer | Device owner | Linux, Windows, Android, iOS, macOS, OpenWrt |
| 5. Approve the peers | Admin or operator | Web UI → Peers |
| 6. Make groups | Admin | Web UI → Groups |
| 7. Add access rules | Admin | Web UI → Access Rules |
| 8. Check the connection | Anyone | Web UI → Dashboard, peer status |
| 9. (Optional) Connect a site LAN | Admin | Web UI → Sites & Subnets |
| 10. Upgrade, back up, reset, remove | Admin | Your computer, server, peers |
| 11. Reference | Anyone | Config keys, commands, files, ports |

Words in this manual:

- **Peer:** a device in the VPN (PC, phone, router).
- **Overlay IP:** the VPN address of a peer, in `100.64.0.0/16` (you can
  change the range: see "Choose the overlay range" in section 1).
- **Auth key:** a one-time or reusable key that lets a device join.
- **Direct path:** peers send traffic to each other.
- **Relay path:** traffic goes through the TURN relay on the server. The
  peers use it only when no direct path works after 6 seconds.
- **Site router:** a peer that connects a LAN (a "site") to the VPN.
- **Mapped address:** the address that VPN peers use for a LAN host. The
  server gives each site LAN its own mapped range.

How the parts work together:

```mermaid
flowchart LR
  admin["Admin<br/>web browser"] -- "HTTPS: web UI" --> srv
  subgraph srv["SnatchPark server"]
    api["Web UI + API<br/>TCP 8080 / 443"]
    stun["STUN + TURN relay<br/>UDP 3478, 49160-49360"]
    db[("SQLite<br/>database")]
    api --- db
  end
  subgraph peers["Peers (WireGuard, overlay 100.64.0.0/16)"]
    linux["Linux PC<br/>spvpn + app"]
    win["Windows PC<br/>service + app"]
    phone["Android / iPhone<br/>app"]
    router["OpenWrt router<br/>site router"]
  end
  linux & win & phone & router -- "enroll, peer list, rules" --> api
  linux & win & phone & router -. "find public address" .-> stun
  linux <== "direct path (best)" ==> win
  phone <-. "relay path (last option)" .-> stun
  router --- lan["Site LAN<br/>cameras, PLCs, PCs"]
```

- The server never carries normal traffic on a direct path. It gives each
  peer its address, the other peers and the rules.
- Peers send traffic straight to each other (WireGuard). Only when that
  fails for 6 seconds, traffic goes through the TURN relay.

The order of the work:

```mermaid
flowchart LR
  s1["1 Install<br/>server"] --> s2["2 First<br/>sign-in"] --> s3["3 Auth<br/>key"] --> s4["4 Enroll<br/>peers"]
  s4 --> s5["5 Approve"] --> s6["6 Groups"] --> s7["7 Rules"] --> s8["8 Check"]
  s8 -.-> s9["9 Site LAN<br/>(optional)"]
```

What you need:

| Item | Needs |
|---|---|
| Server | Linux with systemd (amd64, arm64 or armv7), a user with `sudo`, a public IP or a port forward. Or Docker |
| Your computer | `bash`, `ssh` and `scp`. Go or `curl` (the script downloads the server binary when Go is not there) |
| Peers | Debian, Ubuntu or Mint (amd64, arm64); Windows 10 or 11 (x64); Android 7+; iOS 15+; macOS 12+; OpenWrt 24.10 or 25.12 |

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

Other SSH port or key: `SSH_OPTS="-p 2222 -i ~/.ssh/key" ./scripts/deploy.sh user@server`.

The script does these steps:

1. Gets `spvpn-server` for the server CPU (builds it with Go, or downloads
   the release binary).
2. Copies it to `/usr/bin/spvpn-server` with the systemd unit `spvpn-server`.
3. Makes `/etc/spvpn/server.yaml` the first time. An upgrade keeps it.
4. Opens the ports in `ufw` if `ufw` is active.
5. Starts the service and shows the web UI address.

Run the same command again to upgrade. The config and the database stay,
and the script backs up the database first (see section 10).

Open these ports in the server firewall and in your cloud firewall:

| Port | Use |
|---|---|
| TCP 8080 (or your port) | Web UI and peer API |
| UDP 3478 | STUN and TURN |
| UDP 49160–49360 | TURN relay |

Peers also use UDP 41641 (their own port). Open it on a peer's router only
if you want more direct paths. Peers need no other open port.

### HTTPS

Use HTTPS in production. Peers send the auth key to the server. Choose one way:

- **Caddy** (gets a certificate by itself). Deploy with `--local`, then add
  to `/etc/caddy/Caddyfile`:

  ```
  vpn.example.com {
      reverse_proxy 127.0.0.1:8080
  }
  ```

- **nginx:** deploy with `--local` and use `deploy/nginx-snatchpark.conf`.
  Option A uses its own host name (`https://vpn.example.com`). Option B
  uses a path on a host that other systems use (`https://www.example.com/vpn`):
  then also set `base_path: "/vpn"` in `/etc/spvpn/server.yaml`.
- **Built-in TLS:** set `tls_cert` and `tls_key` (PEM file paths) in
  `/etc/spvpn/server.yaml` and restart: `sudo systemctl restart spvpn-server`.

STUN and TURN use UDP. They do not go through Caddy or nginx.

### Share the server machine with other systems

The machine can also run other web sites and back-ends.

- Use `--local`. Then only your proxy (nginx, Caddy) can reach the web UI.
- Use `--port N` if port 8080 is in use. The script stops if another
  program uses the port.
- UDP 3478 and 49160–49360 must be free for SnatchPark.

### Choose the overlay range (before the first peer)

Peers get their VPN address from `overlay_cidr` (default `100.64.0.0/16`).
Site subnets get mapped ranges from `mapped_pools` (default `100.96.0.0/11`,
then `240.0.0.0/4`).

`100.64.0.0/16` and `100.96.0.0/11` are in `100.64.0.0/10`. This is the
shared address space for carrier-grade NAT (CGNAT, RFC 6598). It is not a
LAN range and it is not on the public internet, so it seldom clashes. It is
the same block that Tailscale uses.

The risk: some ISPs (mobile networks, some fiber providers) give their
customers a WAN address in `100.64.0.0/10`. A peer sends all of
`overlay_cidr` into the tunnel. If the ISP gateway or DNS server of that
peer is inside `overlay_cidr`, the peer cannot reach it and loses internet.

Check a device on each network that your peers use:

```bash
ip route        # Linux: look at "default via ..." and the WAN address
```

On Windows use `ipconfig`; on a phone, see the Wi-Fi or mobile network details.

If a gateway or DNS address is inside `100.64.0.0/16`, choose another range.
Do this before any peer enrolls:

1. Edit `/etc/spvpn/server.yaml`, for example `overlay_cidr: "100.88.0.0/16"`.
2. Run `sudo systemctl restart spvpn-server`.

Rules for the range:

- Use a range that no LAN of a peer or of a site uses. Do not use
  `10.255.0.0/16` if a site LAN is `10.0.0.0/8`.
- It must not overlap `mapped_pools`. The server does not start if it does.
- A `/16` gives about 65,000 peers.

Change it later only with a fresh start. Peers keep their old address, and
it is no longer inside the tunnel route. Run `./scripts/reset.sh user@server`
(section 10) and enroll every peer again.

### Docker (instead of the script)

```bash
cp deploy/config.example.yaml server.yaml   # set turn_public_ip in it
docker compose -f deploy/docker-compose.yml up -d
```

The image is `ghcr.io/monarsh/snatchpark-vpn`. It uses host networking. The
database is in the volume `spvpn-data` (`/data/spvpn.db` in the container).

## 2. First sign-in

1. Open `http://SERVER:8080` (or `https://your-host`).
2. Sign in as `admin` with password `admin`.

   ![Sign-in page](images/web/web-login.png)

3. The server asks for a new password. Set it.

   ![Change password page](images/web/web-password.png)

4. Optional: open **Users** and add more people.
   - **Admin:** can do everything, also users, settings and access rules.
   - **Operator:** can approve peers, make auth keys and see status. An
     operator cannot change users, settings or access rules.
   - The **Roles** card on the **Users** page shows what each role can do.
5. To change a password: **Users** → **Change password** on the user's row.
   Each user can change their own password with **Change password** in the
   top bar.
6. To stop a user, edit the user and turn off **Active (can log in)**.

![Users page with the Roles card](images/web/web-users.png)

The web UI signs a user out after 30 idle minutes (`idle_minutes`). Each
change is written to the **Audit Log** (time, user, action and detail).

![Audit Log page](images/web/web-audit.png)

## 3. Make an auth key

1. Open **Auth Keys**, then click **Create key**.

   ![Auth Keys page](images/web/web-authkeys.png)

2. Fill in the form:
   - **Description:** for example "office PCs".
   - **Tags given to new peers:** for example `car`. Rules can use tags.
   - **Expires after (hours):** 0 means never.
   - **Reusable:** on = many devices can use the key. Off = one use.
   - **Pre-approved:** on = new peers join without approval (skip step 5).

   ![Create key form](images/web/web-authkey-add.png)

3. Click **Create key**. Copy the key (`spk_...`) now. The server shows it
   only once. **Copy commands** gives the Linux commands with the key.

   ![Auth key created](images/web/web-authkey-created.png)

Keep the key secret. Anyone with a reusable key can add devices until you
**Revoke** it. A revoked or expired key does not remove peers that already
joined.

To approve every new peer without an admin, set `auto_approve: true` in
`/etc/spvpn/server.yaml`. Use this only on a test network.

## 4. Install and enroll each peer

You need two values: the server URL (for example `https://vpn.example.com`)
and the auth key. Get the files from the GitHub release page.

What happens when a device signs in:

```mermaid
sequenceDiagram
  participant D as Device (app or spvpn)
  participant S as Server
  participant A as Admin
  participant P as Other peers
  D->>S: Sign in: server URL + auth key + device public key
  S-->>D: Peer ID, overlay IP (100.64.x.y)
  alt key is not pre-approved
    S->>A: Peers page: "Needs approval"
    A->>S: Approve
  end
  D->>S: Ask for the peer list (long poll)
  S-->>D: Peers allowed by the rules, their keys and addresses
  S-->>P: This new peer (if the rules allow it)
  D->>P: WireGuard handshake, direct or through the relay
```

The app is the same on every platform. Phones use a bottom bar. Wide
screens (PC, Mac, tablet, car) use a side bar like the web UI.

| Sign in | Status | Peers | Settings |
|---|---|---|---|
| ![App sign-in, phone](images/app/app-phone-signin.png) | ![App status, phone](images/app/app-phone-status.png) | ![App peers, phone](images/app/app-phone-peers.png) | ![App settings, phone](images/app/app-phone-settings.png) |

- **Sign in:** server URL, auth key, optional device name.
- **Status:** **Connect** or **Disconnect**, the overlay IP, the number of
  direct and relay paths, and the traffic.
- **Peers:** each peer with its overlay IP, path (direct, relay, offline)
  and latency.
- **Settings:** server, version, **Show logs** and **Sign out**.

The pictures use demo data.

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

![Linux app: sign in](images/app/app-desktop-signin.png)

![Linux app: status](images/app/app-desktop-status.png)

How the Linux parts fit:

```mermaid
flowchart LR
  gui["spvpn-gui<br/>(app)"] -- "local API" --> sock["socket<br/>/run/spvpn/spvpn.sock"]
  cli["spvpn status / up / down"] --> sock
  sock --> d["spvpn daemon<br/>(systemd service, root)"]
  d --> tun["TUN spvpn0<br/>routes"]
  d -- "UDP 41641" --> net(("Internet"))
```

The daemon checks each caller. Reads are open. Changes need root or the
group `snatchpark`.

Server or desktop without the app (CLI):

```bash
sudo apt install ./spvpn_VERSION_amd64.deb
sudo systemctl enable --now spvpn
sudo spvpn login --server https://vpn.example.com --authkey spk_...
spvpn status
```

Add `--hostname NAME` to `login` to choose the peer name. `spvpn down`
stops the tunnel, `spvpn up` starts it, `spvpn logout` forgets the
enrollment. All commands are in section 11.

You can also enroll first and start the service after: `sudo spvpn login ...`
then `sudo systemctl enable --now spvpn`.

Other Linux systems (no `.deb`):

- `spvpn_VERSION_linux_amd64.tar.gz` (or `arm64`): copy `spvpn` to
  `/usr/local/bin`, run `sudo spvpn login ...`, then run `sudo spvpn daemon`
  (or make a systemd unit like `packaging/spvpn.service`).
- `SnatchPark-VPN-VERSION-x86_64.AppImage` is the CLI:
  `sudo ./SnatchPark-VPN-VERSION-x86_64.AppImage daemon`.
- `SnatchPark-VPN-GUI-VERSION-x86_64.AppImage` is the app. The daemon
  must run on the machine. It needs GTK 3.

The daemon needs root (it makes the TUN device `spvpn0` and sets routes).
The tunnel port is UDP 41641: `spvpn daemon --port N` changes it.

### Android (phone, tablet, car head unit; Android 7 or later)

1. Download the APK. Most phones: `spvpn-android-VERSION-arm64-v8a.apk`.
   Old 32-bit head units: `armeabi-v7a`. If you are not sure: `universal`.
2. Open the file and install it. Allow "install unknown apps" if Android asks.
3. Open **SnatchPark VPN**. Enter the **Server** URL and the **Auth key**.
   The **Device name** is optional. Tap **Sign in**.
4. On **Status**, tap **Connect**. Android asks for VPN permission: tap **OK**.

The same app works on phones, tablets and car head units (landscape, large
buttons). To start the VPN after each reboot, turn on **Always-on VPN**:
Android **Settings** → **Network** → **VPN** → gear icon of SnatchPark VPN.

Car head unit (landscape):

![App on a car head unit](images/app/app-car-status.png)

### Windows 10 and 11 (x64)

1. Download `spvpn-windows-VERSION-x64.msi` and run it. Windows asks for
   administrator rights. SmartScreen can warn because the file is not
   signed: click **More info** → **Run anyway**.
2. Open **SnatchPark VPN** from the Start menu.
3. Enter the **Server** URL and the **Auth key**, then click **Sign in**.
   The tunnel starts at once. It starts again after a reboot.
4. **Disconnect** on the Status page stops the tunnel. It stays down after a
   reboot until you click **Connect**.

The Windows, Mac and Linux app looks like this (the Peers page):

![Desktop app: peers](images/app/app-desktop-peers.png)

Command line (PowerShell or cmd):

```powershell
& "C:\Program Files\SnatchPark VPN\spvpn.exe" login --server https://vpn.example.com --authkey spk_...
& "C:\Program Files\SnatchPark VPN\spvpn.exe" status
```

To let other peers ping this PC, allow ICMP in Windows Defender Firewall.
Windows puts the VPN adapter in the Public profile, which blocks ping.

The MSI installs the service "SnatchPark VPN", which runs the tunnel. Normal
users can use the app; they do not need administrator rights. For a server
without the app, use `spvpn-windows-VERSION-x64.zip`: copy `spvpn.exe` and
`wintun.dll` to one folder, then run `spvpn.exe install` as administrator.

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

![LuCI: SnatchPark VPN settings](images/luci/luci-settings.png)

![LuCI: SnatchPark VPN status](images/luci/luci-status.png)

The package adds the firewall zone `spvpn` and allows UDP 41641 from the
WAN. It needs about 8 MB of flash. Settings are in `/etc/config/snatchpark`
(`enabled`, `server`, `port`). Command line on the router:

```bash
spvpn login --state /etc/spvpn/state.json --server https://vpn.example.com --authkey spk_...
uci set snatchpark.main.enabled=1 && uci commit snatchpark && /etc/init.d/snatchpark restart
spvpn status
```

An OpenWrt router is the best site router (section 9).

## 5. Approve the peers

Skip this step if the key was **Pre-approved**.

1. Open **Peers**. New devices show **Needs approval**.

   ![Peers page](images/web/web-peers.png)

2. Click **Approve** on each peer that you know.
3. Optional: click the peer to set its **Name** and **Tags**.

A peer that waits for approval shows "waiting for approval" in its status.
It gets an overlay IP but no other peers until you approve it.

Edit a peer (✎ on its row):

- **Name:** the name in rules and lists.
- **Tags (comma separated):** for example `field, car`. Rules can use them.
- **Site router of:** make this peer the router of a site (section 9).

![Edit peer](images/web/web-peer-edit.png)

Delete a peer (🗑): the device leaves the network at once. To join again,
it needs a new auth key. Use the search box to filter by name, IP, OS, tag
or site.

## 6. Make groups

A group is a list of peers. Rules can use it as `group:NAME`.

1. Open **Groups**, then add a group.
2. Enter a **Name**, for example `admins`.
3. Tick the **Members** (peers), then **Create group**.

![Add group](images/web/web-group-add.png)

Use groups for people's devices, and tags for device types (from the auth key).

## 7. Add access rules

The network denies all traffic by default. Each rule lets a source reach a
destination. Replies to allowed connections always come back.

1. Open **Access Rules**, then add a rule.

   ![Add rule form](images/web/web-rule-add.png)

2. **From (source):** choose who starts the connection.
3. **To (destination):** choose what they can reach.
   - The lists show the tags of peers, of auth keys and of other rules.
   - A tag that is not in the list goes in the field **Other tags** under
     the list, for example `livetest`. You can add a rule before any peer
     with that tag joins.
4. **Protocol:** `any`, `tcp`, `udp` or `icmp`.
5. **Ports (empty = all):** for tcp and udp. Example: `22, 443, 8000-8100`.
6. Optional: a **Name**, for example "Admins to all sites".
7. Save. To stop a rule for a time, set it to **Disabled**.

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
The **Reachability** table under the rules shows who can reach whom (✓ =
the row can open a connection to the column).

![Access Rules page with the reachability table](images/web/web-rules.png)

How a peer decides about a packet:

```mermaid
flowchart TD
  pkt["New connection from A to B"] --> r{"Is there an enabled rule<br/>From A → To B<br/>for this protocol and port?"}
  r -- yes --> ok["Allow. Replies come back"]
  r -- no --> deny["Drop (default deny)"]
```

## 8. Check the connection

**Web UI → Dashboard:** peers (total, online, waiting approval), site
routers, sites and subnets, direct and relay paths, TURN allocations, and
the path of each peer to the others.

![Dashboard](images/web/web-dashboard.png)

**Web UI → Settings:** the server values: release version, **Control URL
(give to peers)**, overlay range, mapped pools, STUN/TURN address, TURN
public IP and relay ports. To change them, edit `/etc/spvpn/server.yaml`
and restart the server. If **TURN public IP** shows "not set", the relay
does not work for peers.

![Settings page](images/web/web-settings.png)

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
| relay | Through the TURN relay on the server | Works, but slower. See "Get a direct path" below |
| none / offline | No path | See "Problems" below |

The first connection can take up to 6 seconds while the peers try a direct
path.

Each peer gives the server these addresses (its "endpoints"):

| Endpoint | From | Helps when |
|---|---|---|
| LAN IPv4 | The network interfaces | Both peers are on one LAN |
| Public IPv4 (STUN) | The server's STUN reply | The NAT keeps one port for all destinations |
| Port mapping | The router (PCP, NAT-PMP or UPnP) | The NAT is "hard": a new port for each destination |
| IPv6 | The network interfaces (global and unique-local) | Both peers have IPv6. IPv6 has no NAT |

### Get a direct path

A relay path works, but it adds latency. Two "hard" NATs (a new public port
for each destination) cannot punch a hole. Mobile networks and CGNAT are
often hard. The fix is on one side: give one peer a fixed public port.

1. **Port mapping (automatic):** turn on UPnP or NAT-PMP in the router of
   one peer. The peer asks for a mapping of its UDP port by itself. `spvpn
   status` shows the line `Port map:`, for example
   `Port map:   upnp 180.74.36.146:41641`.
2. **Port forward (by hand):** forward UDP 41641 on the router to the peer.
3. **IPv6:** turn on IPv6 at the router or ask the ISP for it. Two peers
   with IPv6 reach each other directly.

A port mapping does not help when the router itself is behind the ISP's
CGNAT: its WAN address is then private or in `100.64.0.0/10`. The peer
detects this and does not use the mapping (log: "the router is behind
another NAT").

### Check the network (`spvpn netcheck`)

`spvpn netcheck` shows what the network of a peer allows, like
`tailscale netcheck`. It takes about 5 seconds and needs no root.

- **Linux, OpenWrt, Windows:** `spvpn netcheck` (Windows: `spvpn.exe
  netcheck`).
- **Apps (Android, iOS, macOS, Windows, Linux):** **Settings** → **Check
  network**.

Example (a hard NAT, like a phone on mobile data or many home routers):

```text
Report:
	* UDP: true
	* IPv4: yes, 180.74.36.146:58443
	* IPv6: no, but OS has support
	* MappingVariesByDestIP: true
	* NAT: hard (a new public port for each destination)
	* PortMapping:
	* STUN latency:
		- lprvpn.snatchpark.com:3478 (SnatchPark server): 10.8ms, sees 180.74.36.146:58443
		- stun.cloudflare.com:3478: 12.1ms, sees 180.74.36.146:61022
	* Advice:
		- Hard NAT, no usable port mapping and no IPv6: ...
```

| Line | Means |
|---|---|
| UDP | A STUN server answered over UDP. `false`: only the relay can work |
| IPv4 | Your public IPv4 address and port, as the SnatchPark server sees it |
| IPv6 | A public IPv6 path. "no, but OS has support": the network has no IPv6 |
| MappingVariesByDestIP | `true`: hard NAT. Two STUN servers on different IPs saw different ports |
| NAT | Short verdict: none, easy, hard, UDP blocked or unknown |
| PortMapping | Router protocols that answered: UPnP, NAT-PMP, PCP. "router WAN" not public: the router is behind another NAT |
| STUN latency | Each STUN server, its latency and the address it saw |
| Advice | What to change to get direct paths |

The check also uses two public STUN servers (`stun.l.google.com:19302`,
`stun.cloudflare.com:3478`): a second IP address is needed to see the NAT
type. `--no-public-stun` uses only the SnatchPark server; the NAT type is
then "unknown". Other flags: `--json` (machine-readable), `--server URL`
(when the daemon is not running).

How peers choose the path:

```mermaid
sequenceDiagram
  participant A as Peer A
  participant S as Server STUN
  participant B as Peer B
  A->>S: STUN: what is my public address?
  B->>S: STUN: what is my public address?
  S-->>A: Public address of A
  S-->>B: Public address of B
  Note over A,B: Both get the other's addresses from the server
  A->>B: Probe packets (hole punch)
  B->>A: Probe packets (hole punch)
  alt a probe gets through
    A->>B: WireGuard traffic: path "direct"
  else no answer after 6 s
    A->>S: WireGuard traffic through the TURN relay: path "relay"
    S->>B: Relayed traffic
  end
```

## 9. (Optional) Connect a site LAN

Use this when VPN peers must reach devices on a LAN (cameras, PLCs, PCs)
that do not run SnatchPark.

1. Install a peer on a device in that LAN. This is the **site router**
   (an OpenWrt router or a Linux PC).
2. Open **Sites & Subnets** and add a site, for example "System A".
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

```mermaid
flowchart LR
  p["Peer<br/>100.64.0.2"]
  subgraph A["Site System A"]
    ra["Site router A"] --- ha["Host 10.1.1.1"]
  end
  subgraph B["Site System B"]
    rb["Site router B"] --- hb["Host 10.1.1.1"]
  end
  p -- "to 240.1.1.1" --> ra
  p -- "to 241.1.1.1" --> rb
  ra -. "maps 240.1.1.1 → 10.1.1.1" .- ha
  rb -. "maps 241.1.1.1 → 10.1.1.1" .- hb
```

Both LANs use `10.0.0.0/8`. Peers use `240.x.y.z` for System A and
`241.x.y.z` for System B. Each site router changes the address back.

![Sites & Subnets page](images/web/web-sites.png)

**Find address** shows the mapped address of a LAN host:

![Find address](images/web/web-find-address.png)

Limits:

- Windows, iPhone, iPad and Mac peers cannot reach `240.0.0.0/4`. A `/8`
  LAN gets a mapped range there. For sites that these devices must reach,
  use smaller LAN ranges (they fit in `100.96.0.0/11`), or set the **Mapped
  CIDR** by hand.
- A Windows, Android or Apple peer cannot be a site router. Use OpenWrt or Linux.
- With **SNAT to LAN** off, the LAN hosts need a route to the VPN through
  the site router.

## 10. Upgrade, back up, reset, remove

### Upgrade

- **Server:** run `./scripts/deploy.sh user@server` again from the new
  version. Docker: `docker compose -f deploy/docker-compose.yml pull`, then `up -d`.
- **Linux peer:** `sudo apt install ./spvpn_NEW_amd64.deb` (and `spvpn-gui`).
  The service restarts by itself.
- **Windows:** run the new MSI. **Android:** install the new APK over the old one.
- **OpenWrt:** `opkg install` (or `apk add`) the new files.

Peers keep their enrollment. Upgrade the server first, then the peers.

### Back up and restore the server

All data is in one SQLite file: `/var/lib/spvpn-server/spvpn.db`. The config
is `/etc/spvpn/server.yaml`. Back up both:

```bash
sudo systemctl stop spvpn-server
sudo cp /var/lib/spvpn-server/spvpn.db /etc/spvpn/server.yaml /root/
sudo systemctl start spvpn-server
```

To restore, stop the service, copy the files back, run
`sudo chown spvpn:spvpn /var/lib/spvpn-server/spvpn.db`, and start it.
The scripts also save the database in `/var/backups/spvpn-TIME/` before an
upgrade, a reset or a purge.

### Reset the server (start again empty)

```bash
./scripts/reset.sh user@server
```

Type `RESET` to confirm. All peers, sites, rules, auth keys and users go
away, and the sign-in is `admin` / `admin` again. The config stays. Every
peer must enroll again (sign out on the device, then sign in with a new key).

### Remove the server

```bash
./scripts/uninstall.sh user@server            # config and database stay
./scripts/uninstall.sh user@server --purge    # also config, database, user, firewall rules
```

Type `UNINSTALL` to confirm. Add `-y` to skip the question.

### Remove a peer

1. Web UI → **Peers** → delete the peer.
2. On the device:
   - Linux: `sudo spvpn logout`, then `sudo apt remove spvpn-gui spvpn`.
   - Windows: app **Settings** → **Sign out**, then **Settings** → **Apps** →
     SnatchPark VPN → **Uninstall**.
   - Android, iOS, macOS: app **Settings** → **Sign out**, then remove the app.
   - OpenWrt: LuCI → **Log out**, then `opkg remove luci-app-snatchpark snatchpark`.

## 11. Reference

### Server config (`/etc/spvpn/server.yaml`)

Restart after a change: `sudo systemctl restart spvpn-server`.

| Key | Default | Means |
|---|---|---|
| `listen` | `:8080` | Web UI and API address. `127.0.0.1:PORT` behind a proxy on the same machine |
| `tls_cert`, `tls_key` | empty | PEM files for built-in HTTPS |
| `base_path` | empty | Path prefix when a proxy serves the UI under a path, for example `/vpn` |
| `db_path` | `/var/lib/spvpn-server/spvpn.db` | The database file |
| `overlay_cidr` | `100.64.0.0/16` | Peer VPN addresses (CGNAT block; see "Choose the overlay range"). Change only before peers enroll |
| `mapped_pools` | `100.96.0.0/11`, `240.0.0.0/4` | Ranges for mapped site subnets, in order |
| `stun_listen` | `:3478` | STUN and TURN (UDP) |
| `turn_enabled` | `true` | Turn the relay on or off |
| `turn_public_ip` | set by the script | Public IPv4 of the relay. Must be an IP, not a name |
| `public_host` | set by `--host` | Name or IP peers use for STUN/TURN |
| `turn_realm` | `snatchpark` | TURN realm |
| `turn_secret` | empty | Empty = a random secret in the database |
| `turn_min_port`, `turn_max_port` | `49160`, `49360` | Relay ports (UDP) |
| `idle_minutes` | `30` | Web UI sign-out after idle minutes (0 = off) |
| `auto_approve` | `false` | Approve all new peers without an admin |

Environment variables override four keys: `SPVPN_LISTEN`, `SPVPN_DB_PATH`,
`SPVPN_TURN_PUBLIC_IP`, `SPVPN_PUBLIC_HOST`.

### Peer commands (Linux, OpenWrt, Windows)

On Windows, use `spvpn.exe` in `C:\Program Files\SnatchPark VPN`.

| Command | Does |
|---|---|
| `spvpn login --server URL --authkey KEY [--hostname NAME]` | Enroll this device |
| `spvpn up` | Start the tunnel |
| `spvpn down` | Stop the tunnel. It stays down after a restart, until `up` |
| `spvpn status` | This peer, routes, traffic, and each peer with its path and latency |
| `spvpn status --json` | The same as JSON. It fails when the tunnel is down |
| `spvpn logs` | The last log lines of the daemon or service |
| `spvpn netcheck [--json] [--no-public-stun] [--server URL]` | Check UDP, NAT type, port mapping and IPv6 (section 8) |
| `spvpn logout` | Stop the tunnel and forget the enrollment |
| `spvpn version` | Show the version |
| `spvpn daemon [--tun spvpn0] [--port 41641]` | Linux: run the tunnel (the systemd service does this) |
| `spvpn install`, `uninstall`, `run` | Windows: add, remove or run the service |

Linux: `login`, `up`, `down` and `logout` need root or the group
`snatchpark`. `status`, `logs` and `netcheck` work for all users.

### Files

| Where | File |
|---|---|
| Server | `/usr/bin/spvpn-server`, `/etc/spvpn/server.yaml`, `/var/lib/spvpn-server/spvpn.db` |
| Linux peer | `/usr/bin/spvpn`, `/var/lib/spvpn/state.json` (device key), socket `/run/spvpn/spvpn.sock` |
| Linux app | `/opt/snatchpark-vpn/`, `/usr/bin/spvpn-gui` |
| Windows | `C:\Program Files\SnatchPark VPN\`, `%ProgramData%\SnatchPark\` (key, log, local API token) |
| OpenWrt | `/usr/sbin/spvpn`, `/etc/spvpn/state.json`, `/etc/config/snatchpark` |

Keep `state.json` and the Windows `private` folder secret: they hold the
device key.

### Ports

| Port | Where | Use |
|---|---|---|
| TCP 8080 (`listen`) | Server | Web UI and peer API (or 443 through a proxy) |
| UDP 3478 | Server | STUN and TURN |
| UDP 49160–49360 | Server | TURN relay |
| UDP 41641 | Peer | WireGuard and NAT traversal. Optional on the peer's router |
| UDP 5351, 1900 (LAN only) | Peer to its router | Port mapping: PCP and NAT-PMP (5351), UPnP discovery (1900) |
| TCP 127.0.0.1:41112 | Windows peer | Local API for the app |

---

## Problems

| Problem | Check |
|---|---|
| `login` fails | Server URL and port, HTTPS certificate, key not expired or revoked, one-use key not used |
| Peer waits for approval | Approve it on **Peers** |
| Peers online, but ping fails | Add an access rule. The default is deny |
| Path is always relay | Run `spvpn netcheck` on both peers. Both behind hard NAT: turn on UPnP or NAT-PMP, forward UDP 41641, or use IPv6 on one side. See "Get a direct path" in section 8 |
| Peer loses internet when the VPN is on | Its ISP gateway or DNS is inside `overlay_cidr` (CGNAT, `100.64.0.0/10`). See "Choose the overlay range" in section 1 |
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

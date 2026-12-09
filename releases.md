# Release notes

Versions follow [semantic versioning](https://semver.org): `MAJOR.MINOR.PATCH`.

- **MAJOR:** a change that needs action on the server or on the peers
  (protocol, config or database changes that are not backward compatible).
- **MINOR:** a new feature or a new client platform that works with the
  current server and peers.
- **PATCH:** a fix or a docs change with no new feature.

Each release: bump `VERSION`, add a section here, update `handover.md`, run the
tests, commit and push to `main`, then push tag `vX.Y.Z`. The tag starts
`.github/workflows/release.yml`, which builds the files and publishes the
GitHub release with this section as its notes.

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

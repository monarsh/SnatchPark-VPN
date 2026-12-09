// Package proto holds the JSON types shared by the control server and peers.
package proto

// RegisterRequest enrolls a new peer with a pre-auth key.
type RegisterRequest struct {
	AuthKey  string `json:"auth_key"`
	NodeKey  string `json:"node_key"`  // WireGuard public key, base64
	DiscoKey string `json:"disco_key"` // NaCl box public key, base64
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Version  string `json:"version"`
}

// RegisterResponse gives the peer its secret node token.
type RegisterResponse struct {
	PeerID    int64  `json:"peer_id"`
	NodeToken string `json:"node_token"`
	Approved  bool   `json:"approved"`
}

// PathStat is the path a peer uses to reach another peer.
type PathStat struct {
	PeerID    int64  `json:"peer_id"`
	Path      string `json:"path"` // "direct", "relay" or "none"
	Addr      string `json:"addr,omitempty"`
	LatencyMS int    `json:"latency_ms,omitempty"`
}

// PollRequest is sent by a peer on every long-poll.
type PollRequest struct {
	Version   uint64     `json:"version"`    // last netmap version the peer has
	Endpoints []string   `json:"endpoints"`  // ip:port candidates (local + STUN)
	RelayAddr string     `json:"relay_addr"` // TURN relayed ip:port, if any
	DiscoKey  string     `json:"disco_key"`
	NodeKey   string     `json:"node_key"`
	Hostname  string     `json:"hostname"`
	OS        string     `json:"os"`
	ClientVer string     `json:"client_version"`
	Paths     []PathStat `json:"paths,omitempty"`
	LANAddrs  []string   `json:"lan_addrs,omitempty"`
}

// Netmap is everything a peer needs to configure itself.
type Netmap struct {
	Version     uint64       `json:"version"`
	Self        PeerInfo     `json:"self"`
	OverlayCIDR string       `json:"overlay_cidr"`
	Peers       []PeerInfo   `json:"peers"`
	Routes      []string     `json:"routes"`   // CIDRs to route into the tunnel
	Filter      []FilterRule `json:"filter"`   // inbound permit rules
	SiteNAT     []NATMapping `json:"site_nat"` // only for site routers
	SNAT        bool         `json:"snat"`     // masquerade to LAN on site routers
	STUN        []string     `json:"stun"`
	TURN        *TURNInfo    `json:"turn,omitempty"`
	Punch       []int64      `json:"punch,omitempty"` // peers that asked us to ping them now
	Approved    bool         `json:"approved"`
	Message     string       `json:"message,omitempty"`
}

// PeerInfo describes one peer in a netmap.
type PeerInfo struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	NodeKey    string   `json:"node_key"`
	DiscoKey   string   `json:"disco_key"`
	OverlayIP  string   `json:"overlay_ip"`
	AllowedIPs []string `json:"allowed_ips"`
	Endpoints  []string `json:"endpoints"`
	RelayAddr  string   `json:"relay_addr"`
	Online     bool     `json:"online"`
	Site       string   `json:"site,omitempty"`
}

// FilterRule permits inbound packets from Src to Dst.
type FilterRule struct {
	Src   []string    `json:"src"`
	Dst   []string    `json:"dst"`
	Proto string      `json:"proto"` // "any", "tcp", "udp", "icmp"
	Ports []PortRange `json:"ports,omitempty"`
}

// PortRange is an inclusive range of destination ports.
type PortRange struct {
	First uint16 `json:"first"`
	Last  uint16 `json:"last"`
}

// NATMapping maps a mapped CIDR (seen by peers) to the real LAN CIDR.
type NATMapping struct {
	Mapped string `json:"mapped"`
	Real   string `json:"real"`
}

// TURNInfo holds the relay address and short-lived credentials.
type TURNInfo struct {
	Addr     string `json:"addr"` // host:port (UDP)
	Username string `json:"username"`
	Password string `json:"password"`
	Realm    string `json:"realm"`
}

// CallMeMaybe asks the server to make another peer ping us now.
type CallMeMaybe struct {
	PeerID int64 `json:"peer_id"`
}

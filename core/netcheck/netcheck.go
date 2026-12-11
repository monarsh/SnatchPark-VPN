// Package netcheck reports what the local network allows for peer-to-peer
// paths, like "tailscale netcheck": UDP, the public IPv4 and IPv6 address,
// whether the NAT changes its port for each destination (a "hard" NAT), the
// router's port mapping protocols, and the latency to each STUN server.
package netcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pion/stun/v3"

	"github.com/monarsh/snatchpark-vpn/core/portmap"
)

// PublicSTUN are third-party STUN servers. A second server with another IP
// address is needed to see if the NAT changes its port per destination.
var PublicSTUN = []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478"}

// Config for Run.
type Config struct {
	// ServerSTUN are the STUN servers of the SnatchPark server (host:port).
	ServerSTUN []string
	// NoPublicSTUN skips PublicSTUN.
	NoPublicSTUN bool
	// PortMap probes the router; nil: a default portmap.Client.
	PortMap *portmap.Client
	// NoPortMap skips the router probe.
	NoPortMap bool
	// Timeout for all checks (default 5 s).
	Timeout time.Duration
}

// STUNResult is the answer of one STUN server.
type STUNResult struct {
	Server    string  `json:"server"`
	IP        string  `json:"ip,omitempty"`
	Public    string  `json:"public,omitempty"` // our address as the server saw it
	LatencyMS float64 `json:"latency_ms,omitempty"`
	Error     string  `json:"error,omitempty"`
	Own       bool    `json:"own"` // a STUN server of the SnatchPark server
}

// Report is the result of Run.
type Report struct {
	Time                  time.Time    `json:"time"`
	UDP                   bool         `json:"udp"`
	IPv4                  string       `json:"ipv4,omitempty"` // public ip:port
	IPv6                  string       `json:"ipv6,omitempty"`
	OSHasIPv6             bool         `json:"os_has_ipv6"`
	MappingVariesByDestIP *bool        `json:"mapping_varies_by_dest_ip,omitempty"`
	BehindNAT             *bool        `json:"behind_nat,omitempty"`
	PortMapping           []string     `json:"port_mapping"`
	PortMapExternal       string       `json:"port_map_external,omitempty"`
	NAT                   string       `json:"nat"` // short verdict
	STUN                  []STUNResult `json:"stun"`
	Advice                []string     `json:"advice,omitempty"`
}

// Run makes all checks at the same time and returns the report.
func Run(ctx context.Context, cfg Config) Report {
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	rep := Report{Time: time.Now(), PortMapping: []string{}}

	var servers []STUNResult
	for _, s := range cfg.ServerSTUN {
		servers = append(servers, STUNResult{Server: s, Own: true})
	}
	if !cfg.NoPublicSTUN {
		for _, s := range PublicSTUN {
			servers = append(servers, STUNResult{Server: s})
		}
	}

	var wg sync.WaitGroup
	var v4, v6 []STUNResult
	var probe portmap.ProbeResult
	wg.Add(2)
	go func() { defer wg.Done(); v4 = stunAll(ctx, "udp4", servers) }()
	go func() { defer wg.Done(); v6 = stunAll(ctx, "udp6", servers) }()
	if !cfg.NoPortMap {
		pm := cfg.PortMap
		if pm == nil {
			pm = &portmap.Client{}
		}
		wg.Add(1)
		go func() { defer wg.Done(); probe = pm.Probe(ctx) }()
	}
	wg.Wait()

	rep.OSHasIPv6 = osHasIPv6()
	rep.STUN = v4
	for _, r := range v6 {
		if r.Public != "" {
			rep.STUN = append(rep.STUN, r)
		}
	}

	// IPv4: the public address and whether it depends on the destination.
	byIP := map[string]string{} // server IP -> our public ip:port
	for _, r := range v4 {
		if r.Public == "" {
			continue
		}
		rep.UDP = true
		if rep.IPv4 == "" || r.Own {
			rep.IPv4 = r.Public
		}
		if _, ok := byIP[r.IP]; !ok {
			byIP[r.IP] = r.Public
		}
	}
	if len(byIP) >= 2 {
		varies := false
		first := ""
		for _, pub := range byIP {
			if first == "" {
				first = pub
			} else if pub != first {
				varies = true
			}
		}
		rep.MappingVariesByDestIP = &varies
	}
	for _, r := range v6 {
		if r.Public != "" {
			rep.UDP = true
			if rep.IPv6 == "" || r.Own {
				rep.IPv6 = r.Public
			}
		}
	}
	if rep.IPv4 != "" {
		if ap, err := netip.ParseAddrPort(rep.IPv4); err == nil {
			nat := !isLocalAddr(ap.Addr())
			rep.BehindNAT = &nat
		}
	}

	rep.PortMapping = append(rep.PortMapping, probe.Methods()...)
	if probe.External.IsValid() {
		rep.PortMapExternal = probe.External.String()
	}
	rep.NAT, rep.Advice = verdict(rep, cfg)
	return rep
}

func verdict(r Report, cfg Config) (string, []string) {
	var adv []string
	pmUsable := len(r.PortMapping) > 0 && (r.PortMapExternal == "" || portmap.Public(netip.MustParseAddr(r.PortMapExternal)))
	nat := "unknown"
	switch {
	case !r.UDP:
		nat = "UDP blocked"
		adv = append(adv, "No STUN server answered over UDP. Peers can only use the relay, if UDP to the server works at all. Check the firewall for outgoing UDP.")
	case r.BehindNAT != nil && !*r.BehindNAT:
		nat = "none (public IPv4 on this machine)"
	case r.MappingVariesByDestIP != nil && *r.MappingVariesByDestIP:
		nat = "hard (a new public port for each destination)"
	case r.MappingVariesByDestIP != nil:
		nat = "easy (one public port for all destinations)"
	}
	if r.MappingVariesByDestIP == nil && r.UDP {
		if cfg.NoPublicSTUN {
			adv = append(adv, "Only one STUN server: the NAT type is unknown. Run without --no-public-stun to check it.")
		} else {
			adv = append(adv, "Fewer than two STUN servers answered: the NAT type is unknown.")
		}
	}
	if r.MappingVariesByDestIP != nil && *r.MappingVariesByDestIP && !pmUsable && r.IPv6 == "" {
		adv = append(adv, "Hard NAT, no usable port mapping and no IPv6: a peer behind another hard NAT (for example a phone on mobile data) uses the relay. Turn on UPnP or NAT-PMP on the router, forward UDP 41641 to this machine, or turn on IPv6.")
	}
	if len(r.PortMapping) > 0 && !pmUsable {
		adv = append(adv, fmt.Sprintf("The router offers %s, but its WAN address %s is not public: the router is behind another NAT (ISP CGNAT). Port mapping does not help.", strings.Join(r.PortMapping, ", "), r.PortMapExternal))
	}
	if r.IPv6 == "" && r.OSHasIPv6 && r.UDP {
		adv = append(adv, "This OS supports IPv6, but the network gives no public IPv6 path. With IPv6 on both peers, the path is direct without NAT.")
	}
	return nat, adv
}

// stunAll sends a binding request to each server over network (udp4 or udp6)
// from one socket, and returns one result per server.
func stunAll(ctx context.Context, network string, servers []STUNResult) []STUNResult {
	out := append([]STUNResult(nil), servers...)
	conn, err := net.ListenUDP(network, nil)
	if err != nil {
		for i := range out {
			out[i].Error = "no " + network + " socket"
		}
		return out
	}
	defer conn.Close()

	type pending struct {
		idx  int
		addr *net.UDPAddr
		msg  *stun.Message
		sent time.Time
	}
	byTx := map[[stun.TransactionIDSize]byte]*pending{}
	var reqs []*pending
	for i, s := range out {
		ua, err := net.ResolveUDPAddr(network, s.Server)
		if err != nil {
			out[i].Error = "no " + map[string]string{"udp4": "IPv4", "udp6": "IPv6"}[network] + " address"
			continue
		}
		out[i].IP = ua.IP.String()
		p := &pending{idx: i, addr: ua, msg: stun.MustBuild(stun.TransactionID, stun.BindingRequest)}
		byTx[p.msg.TransactionID] = p
		reqs = append(reqs, p)
	}
	if len(reqs) == 0 {
		return out
	}
	send := func() {
		for _, p := range reqs {
			if out[p.idx].Public == "" {
				p.sent = time.Now()
				_, _ = conn.WriteToUDP(p.msg.Raw, p.addr)
			}
		}
	}
	done := func() bool {
		for _, p := range reqs {
			if out[p.idx].Public == "" {
				return false
			}
		}
		return true
	}
	send()
	end, _ := ctx.Deadline()
	resend := []time.Duration{300 * time.Millisecond, 900 * time.Millisecond, 2 * time.Second}
	start := time.Now()
	buf := make([]byte, 1500)
	for !done() && time.Now().Before(end) {
		next := end
		if len(resend) > 0 && start.Add(resend[0]).Before(next) {
			next = start.Add(resend[0])
		}
		_ = conn.SetReadDeadline(next)
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if len(resend) > 0 && !time.Now().Before(start.Add(resend[0])) {
				resend = resend[1:]
				send()
			}
			continue
		}
		var m stun.Message
		m.Raw = append([]byte(nil), buf[:n]...)
		if m.Decode() != nil || m.Type != stun.BindingSuccess {
			continue
		}
		p := byTx[m.TransactionID]
		if p == nil || out[p.idx].Public != "" {
			continue
		}
		var xor stun.XORMappedAddress
		if xor.GetFrom(&m) != nil {
			continue
		}
		ip, _ := netip.AddrFromSlice(xor.IP)
		out[p.idx].Public = netip.AddrPortFrom(ip.Unmap(), uint16(xor.Port)).String()
		out[p.idx].LatencyMS = float64(time.Since(p.sent).Microseconds()) / 1000
	}
	for _, p := range reqs {
		if out[p.idx].Public == "" && out[p.idx].Error == "" {
			out[p.idx].Error = "no answer"
		}
	}
	return out
}

func osHasIPv6() bool {
	c, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func isLocalAddr(a netip.Addr) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, x := range addrs {
		if ipn, ok := x.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(ipn.IP); ok && ip.Unmap() == a {
				return true
			}
		}
	}
	return false
}

// JSON returns the report as indented JSON.
func (r Report) JSON() string {
	b, _ := json.MarshalIndent(r, "", "  ")
	return string(b)
}

// Text returns the report in the layout of "tailscale netcheck".
func (r Report) Text() string {
	var b strings.Builder
	yn := func(v bool) string {
		if v {
			return "true"
		}
		return "false"
	}
	b.WriteString("\nReport:\n")
	fmt.Fprintf(&b, "\t* Time: %s\n", r.Time.Format(time.RFC3339Nano))
	fmt.Fprintf(&b, "\t* UDP: %s\n", yn(r.UDP))
	if r.IPv4 != "" {
		fmt.Fprintf(&b, "\t* IPv4: yes, %s\n", r.IPv4)
	} else {
		b.WriteString("\t* IPv4: (no addr found)\n")
	}
	switch {
	case r.IPv6 != "":
		fmt.Fprintf(&b, "\t* IPv6: yes, %s\n", r.IPv6)
	case r.OSHasIPv6:
		b.WriteString("\t* IPv6: no, but OS has support\n")
	default:
		b.WriteString("\t* IPv6: no, unavailable in OS\n")
	}
	if r.MappingVariesByDestIP != nil {
		fmt.Fprintf(&b, "\t* MappingVariesByDestIP: %s\n", yn(*r.MappingVariesByDestIP))
	} else {
		b.WriteString("\t* MappingVariesByDestIP: unknown\n")
	}
	fmt.Fprintf(&b, "\t* NAT: %s\n", r.NAT)
	pm := strings.Join(r.PortMapping, ", ")
	if pm != "" && r.PortMapExternal != "" {
		pm += " (router WAN " + r.PortMapExternal + ")"
	}
	fmt.Fprintf(&b, "\t* PortMapping: %s\n", pm)
	b.WriteString("\t* STUN latency:\n")
	res := append([]STUNResult(nil), r.STUN...)
	sort.SliceStable(res, func(i, j int) bool {
		if (res[i].Public != "") != (res[j].Public != "") {
			return res[i].Public != ""
		}
		return res[i].LatencyMS < res[j].LatencyMS
	})
	for _, s := range res {
		name := s.Server
		if s.Own {
			name += " (SnatchPark server)"
		}
		if strings.Contains(s.IP, ":") {
			name += " [IPv6]"
		}
		if s.Public != "" {
			fmt.Fprintf(&b, "\t\t- %s: %.1fms, sees %s\n", name, s.LatencyMS, s.Public)
		} else {
			fmt.Fprintf(&b, "\t\t- %s: %s\n", name, s.Error)
		}
	}
	if len(r.Advice) > 0 {
		b.WriteString("\t* Advice:\n")
		for _, a := range r.Advice {
			fmt.Fprintf(&b, "\t\t- %s\n", a)
		}
	}
	return b.String()
}

// STUNFromURL returns host:3478 (the server's STUN) for a server URL, or nil.
func STUNFromURL(server string) []string {
	u, err := url.Parse(server)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	return []string{net.JoinHostPort(u.Hostname(), "3478")}
}

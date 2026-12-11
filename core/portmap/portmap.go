// Package portmap asks the local router to forward one UDP port to this
// machine, with PCP (RFC 6887), NAT-PMP (RFC 6886) or UPnP IGD. Peers can then
// send straight to the public address of the mapping, also when the NAT
// changes its port for each destination (a "hard" NAT).
package portmap

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"time"
)

// Requested lifetimes. The caller renews at half the granted lifetime.
const (
	pmpLifetime  = 2 * time.Hour
	upnpLifetime = time.Hour
)

// Client makes mappings. The zero value is ready to use.
type Client struct {
	Logf func(format string, args ...any)

	// Test hooks.
	Gateway  netip.Addr // router address; default: route table, then x.y.z.1
	PMPPort  uint16     // PCP and NAT-PMP port; default 5351
	SSDPAddr string     // UPnP discovery; default 239.255.255.250:1900
	SSDPPort uint16     // UPnP discovery port at the gateway (unicast); default 1900
	// AllowPrivate accepts a mapping with a non-public external address.
	AllowPrivate bool
}

// Mapping is one port mapping on the router.
type Mapping struct {
	Method   string         // "pcp", "nat-pmp" or "upnp"
	External netip.AddrPort // public address peers send to
	Lifetime time.Duration  // renew before this runs out
	Internal uint16

	gw    netip.Addr
	local netip.Addr
	nonce [12]byte
	upnp  *upnpService
}

func (m *Mapping) String() string {
	if m == nil {
		return ""
	}
	return m.Method + " " + m.External.String()
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

func (c *Client) pmpPort() uint16 {
	if c.PMPPort != 0 {
		return c.PMPPort
	}
	return 5351
}

// Map makes (or renews, when prev is the mapping of the same port) a mapping
// of UDP port on this machine. It tries PCP, then NAT-PMP, then UPnP.
func (c *Client) Map(ctx context.Context, port uint16, prev *Mapping) (*Mapping, error) {
	if prev != nil && prev.Internal == port {
		var m *Mapping
		var err error
		switch prev.Method {
		case "pcp":
			m, err = c.pcpMap(ctx, prev.gw, port, prev.nonce, pmpLifetime)
		case "nat-pmp":
			m, err = c.pmpMap(ctx, prev.gw, port, pmpLifetime)
		case "upnp":
			m, err = c.upnpMap(ctx, prev.upnp, port, prev.External.Port())
		}
		if err == nil {
			return c.check(m)
		}
		c.logf("portmap: renew %s: %v", prev, err)
	}
	var errs []string
	for _, gw := range c.gateways() {
		var nonce [12]byte
		_, _ = rand.Read(nonce[:])
		m, err := c.pcpMap(ctx, gw, port, nonce, pmpLifetime)
		if errors.Is(err, errUseNATPMP) {
			m, err = c.pmpMap(ctx, gw, port, pmpLifetime)
		}
		if err == nil {
			return c.check(m)
		}
		errs = append(errs, fmt.Sprintf("PCP/NAT-PMP at %s: %v", gw, err))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	m, err := c.upnpDiscoverAndMap(ctx, port)
	if err == nil {
		return c.check(m)
	}
	errs = append(errs, "UPnP: "+err.Error())
	return nil, errors.New(strings.Join(errs, "; "))
}

// check refuses a mapping that peers cannot reach: the router itself is
// behind another NAT (for example the CGNAT of the ISP).
func (c *Client) check(m *Mapping) (*Mapping, error) {
	if !c.AllowPrivate && !Public(m.External.Addr()) {
		// Remove it again: it is of no use.
		go c.Unmap(context.Background(), m)
		return nil, fmt.Errorf("%s gave %s, which is not public: the router is behind another NAT", m.Method, m.External.Addr())
	}
	return m, nil
}

// Unmap removes a mapping.
func (c *Client) Unmap(ctx context.Context, m *Mapping) {
	if m == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var err error
	switch m.Method {
	case "pcp":
		_, err = c.pcpMap(ctx, m.gw, m.Internal, m.nonce, 0)
	case "nat-pmp":
		_, err = c.pmpMap(ctx, m.gw, m.Internal, 0)
	case "upnp":
		err = c.upnpUnmap(ctx, m)
	}
	if err != nil {
		c.logf("portmap: remove %s: %v", m, err)
	}
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Public reports whether a is a public IPv4 address.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	return a.Is4() && a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}

// gateways returns router addresses to try: the default gateway from the
// route table (Linux, Android), else x.y.z.1 of each private LAN address.
func (c *Client) gateways() []netip.Addr {
	if c.Gateway.IsValid() {
		return []netip.Addr{c.Gateway}
	}
	var out []netip.Addr
	seen := map[netip.Addr]bool{}
	add := func(a netip.Addr) {
		if a.IsValid() && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	if runtime.GOOS == "linux" || runtime.GOOS == "android" {
		if f, err := os.Open("/proc/net/route"); err == nil {
			for _, g := range parseProcRoute(f) {
				add(g)
			}
			f.Close()
		}
	}
	for _, a := range privateAddrs() {
		b := a.As4()
		b[3] = 1
		add(netip.AddrFrom4(b))
	}
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// parseProcRoute reads the default gateways from /proc/net/route.
func parseProcRoute(r interface{ Read([]byte) (int, error) }) []netip.Addr {
	var out []netip.Addr
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || f[1] != "00000000" || f[2] == "00000000" {
			continue
		}
		b, err := hex.DecodeString(f[2])
		if err != nil || len(b) != 4 {
			continue
		}
		// Little-endian on all Linux targets we build for.
		a := netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]})
		if a.IsPrivate() {
			out = append(out, a)
		}
	}
	return out
}

// privateAddrs lists the private IPv4 addresses of interfaces that are up.
func privateAddrs() []netip.Addr {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(ipn.IP); ok && ip.Unmap().Is4() && ip.Unmap().IsPrivate() {
					out = append(out, ip.Unmap())
				}
			}
		}
	}
	return out
}

// localAddrFor returns our address on the route to dst.
func localAddrFor(dst netip.AddrPort) (netip.Addr, error) {
	c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(dst))
	if err != nil {
		return netip.Addr{}, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap(), nil
}

// exchange sends req to dst and returns the first answer that ok accepts. It
// sends again after 250 ms, 500 ms, 1 s (RFC 6886 retry timing, shortened).
func exchange(ctx context.Context, dst netip.AddrPort, req []byte, ok func([]byte) bool) ([]byte, error) {
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(dst))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	buf := make([]byte, 1500)
	wait := 250 * time.Millisecond
	for try := 0; try < 3; try++ {
		if _, err := conn.Write(req); err != nil {
			return nil, err
		}
		end := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(end) {
			end = d
		}
		_ = conn.SetReadDeadline(end)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				break // timeout or ICMP "port unreachable": send again
			}
			if ok(buf[:n]) {
				return append([]byte(nil), buf[:n]...), nil
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		wait *= 2
	}
	return nil, errors.New("no answer")
}

func be16(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

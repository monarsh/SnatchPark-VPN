// Package magicsock is the UDP transport under WireGuard. One socket carries
// WireGuard packets, disco pings and pongs (hole punching) and STUN. A second
// socket talks to the TURN relay. For each peer it picks the best path:
// a direct address that answered a ping, else the relay, else every known
// address of the peer.
package magicsock

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/stun/v3"
	"golang.zx2c4.com/wireguard/conn"

	"github.com/monarsh/snatchpark-vpn/core/disco"
	"github.com/monarsh/snatchpark-vpn/core/portmap"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// Timing.
const (
	directTrust = 12 * time.Second // a direct path is used this long after its last pong
	// The TURN relay is the last option. A peer without a direct path first
	// tries the direct addresses (pings and WireGuard packets) this long; only
	// then does traffic go through the relay.
	directGrace  = 6 * time.Second
	pingInterval = 4 * time.Second
	stunInterval = 23 * time.Second
	// A coordinated punch (call-me-maybe) is tried this often while there is no
	// direct path. It must be longer than the UDP conntrack timeout of Linux NATs
	// (30 s) so stale entries from a failed try are gone before the next one.
	cmmInterval = 40 * time.Second
	maxMisses   = 2 // unanswered pings before an address is only tried in a punch
	pingTimeout = 8 * time.Second
	relayRetry  = 20 * time.Second
	// Port mapping on the router: try again this long after a failure.
	portmapRetry  = 5 * time.Minute
	relayQueueLen = 256
)

// PeerConfig describes a remote peer.
type PeerConfig struct {
	ID        int64
	Name      string
	DiscoKey  disco.Key
	Endpoints []netip.AddrPort
	RelayAddr netip.AddrPort
}

// Options for a new Conn.
type Options struct {
	// SelfID is our peer ID. Of two peers, the lower ID starts coordinated punches.
	SelfID    int64
	DiscoPriv disco.Key
	NodeKey   disco.Key // our WireGuard public key (sent in pings)
	Logf      func(format string, args ...any)
	// OnEndpointsChange is called when our candidate addresses change.
	OnEndpointsChange func()
	// CallMeMaybe asks the control server to make a peer ping us now.
	CallMeMaybe func(peerID int64)
	// ListenPacket opens UDP sockets. Mobile platforms use it to protect the
	// socket from the VPN. Default: net.ListenUDP.
	ListenPacket func(network, addr string) (net.PacketConn, error)
	// NoPortMap turns off port mapping (PCP, NAT-PMP, UPnP) on the router.
	NoPortMap bool
	// PortMap is the port mapping client; default: a portmap.Client.
	PortMap *portmap.Client
}

type pingInfo struct {
	addr  netip.AddrPort
	relay bool
	sent  time.Time
}

type peer struct {
	cfg         PeerConfig
	ep          *Endpoint
	best        netip.AddrPort
	bestLatency time.Duration
	bestAt      time.Time
	relayOK     time.Time
	relayRTT    time.Duration
	pings       map[[12]byte]pingInfo
	learned     map[netip.AddrPort]time.Time
	misses      map[netip.AddrPort]int
	searchFrom  time.Time // start of the current search for a direct path
	lastPing    time.Time
	lastCMM     time.Time
	lastSend    time.Time
}

type rxPacket struct {
	b  []byte
	ep conn.Endpoint
}

// Conn implements conn.Bind for wireguard-go.
type Conn struct {
	opt       Options
	discoPub  disco.Key
	discoPriv disco.Key

	mu        sync.Mutex
	pc        *net.UDPConn // IPv4 socket
	pc6       *net.UDPConn // IPv6 socket on the same port, nil without IPv6
	closed    chan struct{}
	peers     map[int64]*peer
	byDisco   map[disco.Key]*peer
	byAddr    map[netip.AddrPort]*peer
	byRelay   map[netip.AddrPort]*peer
	unknownEP *Endpoint

	stunServers []string
	stunTx      map[[12]byte]time.Time
	srflx       netip.AddrPort
	observed    map[netip.AddrPort]time.Time
	exclude     []netip.Prefix
	lastEPs     string

	pm      *portmap.Client
	pmMap   *portmap.Mapping
	pmNext  time.Time // next try or renewal
	pmBusy  bool
	pmError string

	relay       *relayState
	turnInfo    *proto.TURNInfo
	turnTried   time.Time
	relayRecv   chan rxPacket
	shutdown    chan struct{}
	shutdownOne sync.Once
}

// New returns a Conn. Call Shutdown to stop it.
func New(opt Options) *Conn {
	if opt.Logf == nil {
		opt.Logf = func(string, ...any) {}
	}
	if opt.ListenPacket == nil {
		opt.ListenPacket = func(network, addr string) (net.PacketConn, error) {
			ua, err := net.ResolveUDPAddr(network, addr)
			if err != nil {
				return nil, err
			}
			return net.ListenUDP(network, ua)
		}
	}
	c := &Conn{
		opt:       opt,
		discoPriv: opt.DiscoPriv,
		discoPub:  disco.Public(opt.DiscoPriv),
		peers:     map[int64]*peer{},
		byDisco:   map[disco.Key]*peer{},
		byAddr:    map[netip.AddrPort]*peer{},
		byRelay:   map[netip.AddrPort]*peer{},
		stunTx:    map[[12]byte]time.Time{},
		observed:  map[netip.AddrPort]time.Time{},
		relayRecv: make(chan rxPacket, relayQueueLen),
		shutdown:  make(chan struct{}),
	}
	c.unknownEP = &Endpoint{c: c, id: 0}
	if !opt.NoPortMap {
		c.pm = opt.PortMap
		if c.pm == nil {
			c.pm = &portmap.Client{}
		}
		if c.pm.Logf == nil {
			c.pm.Logf = opt.Logf
		}
	}
	go c.maintain()
	return c
}

// DiscoPublic returns our disco public key.
func (c *Conn) DiscoPublic() disco.Key { return c.discoPub }

// ---------- conn.Bind ----------

// Open opens the UDP socket.
func (c *Conn) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pc != nil {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	pc, err := c.opt.ListenPacket("udp4", ":"+strconv.Itoa(int(port)))
	if err != nil && port != 0 {
		pc, err = c.opt.ListenPacket("udp4", ":0")
	}
	if err != nil {
		return nil, 0, err
	}
	udp, ok := pc.(*net.UDPConn)
	if !ok {
		pc.Close()
		return nil, 0, errors.New("magicsock: ListenPacket must return *net.UDPConn")
	}
	c.pc = udp
	c.closed = make(chan struct{})
	actual := uint16(udp.LocalAddr().(*net.UDPAddr).Port)
	fns := []conn.ReceiveFunc{c.receiveUDP(udp), c.receiveRelay(c.closed)}
	// IPv6 on the same port. Many mobile networks give a public IPv6 address
	// without NAT, so two such peers get a direct path. No IPv6: IPv4 only.
	if pc6, err := c.opt.ListenPacket("udp6", "[::]:"+strconv.Itoa(int(actual))); err == nil {
		if u6, ok := pc6.(*net.UDPConn); ok {
			c.pc6 = u6
			fns = append(fns, c.receiveUDP(u6))
		} else {
			pc6.Close()
		}
	} else {
		c.opt.Logf("magicsock: no IPv6 socket: %v", err)
	}
	c.opt.Logf("magicsock: listening on UDP %d (IPv6: %v)", actual, c.pc6 != nil)
	go c.sendSTUN()
	return fns, actual, nil
}

// Close closes the UDP socket. The relay stays (it belongs to the Conn).
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pc == nil {
		return nil
	}
	err := c.pc.Close()
	if c.pc6 != nil {
		c.pc6.Close()
		c.pc6 = nil
	}
	close(c.closed)
	c.pc = nil
	return err
}

// SetMark is not used.
func (c *Conn) SetMark(uint32) error { return nil }

// BatchSize is one packet per call.
func (c *Conn) BatchSize() int { return 1 }

// ParseEndpoint reads "peer-<id>".
func (c *Conn) ParseEndpoint(s string) (conn.Endpoint, error) {
	idStr, ok := strings.CutPrefix(s, "peer-")
	if !ok {
		return nil, fmt.Errorf("magicsock: bad endpoint %q", s)
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if p := c.peers[id]; p != nil {
		return p.ep, nil
	}
	return &Endpoint{c: c, id: id}, nil
}

// Send sends WireGuard packets to a peer on its best path.
func (c *Conn) Send(bufs [][]byte, ep conn.Endpoint) error {
	e, ok := ep.(*Endpoint)
	if !ok {
		return errors.New("magicsock: foreign endpoint")
	}
	for _, b := range bufs {
		c.sendToPeer(e.id, b)
	}
	return nil
}

func (c *Conn) receiveUDP(pc *net.UDPConn) conn.ReceiveFunc {
	return func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		for {
			n, addr, err := pc.ReadFromUDPAddrPort(packets[0])
			if err != nil {
				return 0, err
			}
			addr = netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())
			b := packets[0][:n]
			if isSTUN(b) {
				c.handleSTUN(b)
				continue
			}
			if disco.IsDisco(b) {
				c.handleDisco(b, addr, false)
				continue
			}
			sizes[0] = n
			eps[0] = c.endpointFor(addr, false)
			return 1, nil
		}
	}
}

func (c *Conn) receiveRelay(closed chan struct{}) conn.ReceiveFunc {
	return func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		select {
		case p := <-c.relayRecv:
			sizes[0] = copy(packets[0], p.b)
			eps[0] = p.ep
			return 1, nil
		case <-closed:
			return 0, net.ErrClosed
		}
	}
}

func (c *Conn) endpointFor(addr netip.AddrPort, relay bool) conn.Endpoint {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.byAddr
	if relay {
		m = c.byRelay
	}
	if p := m[addr]; p != nil {
		return p.ep
	}
	return c.unknownEP
}

// socks is a copy of the open sockets; take it under c.mu.
type socks struct{ v4, v6 *net.UDPConn }

func (c *Conn) socksLocked() socks { return socks{c.pc, c.pc6} }

func (s socks) ok() bool { return s.v4 != nil }

// write sends b to a on the socket of the address family of a.
func (s socks) write(b []byte, a netip.AddrPort) {
	if a.Addr().Is4() {
		if s.v4 != nil {
			_, _ = s.v4.WriteToUDPAddrPort(b, a)
		}
	} else if s.v6 != nil {
		_, _ = s.v6.WriteToUDPAddrPort(b, a)
	}
}

// ---------- peers ----------

// SetPeers replaces the peer list.
func (c *Conn) SetPeers(list []PeerConfig) {
	c.mu.Lock()
	keep := map[int64]bool{}
	for _, pc := range list {
		keep[pc.ID] = true
		p := c.peers[pc.ID]
		if p == nil {
			p = &peer{ep: &Endpoint{c: c, id: pc.ID}, pings: map[[12]byte]pingInfo{}, learned: map[netip.AddrPort]time.Time{}, misses: map[netip.AddrPort]int{}, searchFrom: time.Now()}
			c.peers[pc.ID] = p
		} else if !sameAddrs(p.cfg.Endpoints, pc.Endpoints) && !p.directOK(time.Now()) {
			// New addresses: try them directly before the relay again.
			p.searchFrom = time.Now()
			clear(p.misses)
		}
		if p.cfg.DiscoKey != pc.DiscoKey {
			delete(c.byDisco, p.cfg.DiscoKey)
			p.best = netip.AddrPort{}
		}
		p.cfg = pc
	}
	for id, p := range c.peers {
		if !keep[id] {
			delete(c.peers, id)
			delete(c.byDisco, p.cfg.DiscoKey)
		}
	}
	// Rebuild address indexes.
	c.byAddr = map[netip.AddrPort]*peer{}
	c.byRelay = map[netip.AddrPort]*peer{}
	for _, p := range c.peers {
		c.byDisco[p.cfg.DiscoKey] = p
		for _, a := range p.cfg.Endpoints {
			c.byAddr[a] = p
		}
		for a := range p.learned {
			c.byAddr[a] = p
		}
		if p.best.IsValid() {
			c.byAddr[p.best] = p
		}
		if p.cfg.RelayAddr.IsValid() {
			c.byRelay[p.cfg.RelayAddr] = p
		}
	}
	c.mu.Unlock()
	// New endpoints: try them now.
	for _, pc := range list {
		c.pingPeer(pc.ID, false)
	}
}

// Punch pings a peer at once (the peer asked through the control server).
func (c *Conn) Punch(peerID int64) { c.pingPeer(peerID, true) }

func sameAddrs(a, b []netip.AddrPort) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// directOK reports whether the peer has a working direct path.
func (p *peer) directOK(now time.Time) bool {
	return p.best.IsValid() && now.Sub(p.bestAt) < directTrust
}

// relayAllowed reports whether the direct search has run long enough without
// success, so the relay may carry traffic. A peer without any direct address
// goes to the relay at once.
func (p *peer) relayAllowed(now time.Time) bool {
	if len(p.cfg.Endpoints) == 0 && len(p.learned) == 0 {
		return true
	}
	from := p.searchFrom
	if p.best.IsValid() {
		if lost := p.bestAt.Add(directTrust); lost.After(from) {
			from = lost // the direct path was lost: search again first
		}
	}
	return now.Sub(from) >= directGrace
}

func (c *Conn) sendToPeer(id int64, b []byte) {
	now := time.Now()
	c.mu.Lock()
	p := c.peers[id]
	if p == nil {
		c.mu.Unlock()
		return
	}
	p.lastSend = now
	pc := c.socksLocked()
	if p.directOK(now) {
		dst := p.best
		c.mu.Unlock()
		pc.write(b, dst)
		return
	}
	needCMM := c.opt.SelfID != 0 && c.opt.SelfID < id && now.Sub(p.lastCMM) > cmmInterval
	if needCMM {
		p.lastCMM = now
	}
	relay := c.relay
	relayDst := p.cfg.RelayAddr
	useRelay := relay != nil && relayDst.IsValid() && p.relayAllowed(now)
	cands := append([]netip.AddrPort(nil), p.cfg.Endpoints...)
	for a := range p.learned {
		cands = append(cands, a)
	}
	c.mu.Unlock()

	if needCMM && c.opt.CallMeMaybe != nil {
		// Coordinated punch: when the server has passed the request on, the peer
		// pings us; we ping it now, so both NATs open at about the same time.
		go func() {
			c.opt.CallMeMaybe(id)
			c.pingPeer(id, true)
		}()
	} else {
		go c.pingPeer(id, false)
	}
	if useRelay {
		relay.write(b, relayDst)
		return
	}
	// Direct first: send to every known address of the peer.
	for _, a := range cands {
		pc.write(b, a)
	}
}

// pingPeer sends a disco ping to every address of a peer and to its relay.
func (c *Conn) pingPeer(id int64, force bool) {
	now := time.Now()
	c.mu.Lock()
	p := c.peers[id]
	if p == nil || (!force && now.Sub(p.lastPing) < time.Second) {
		c.mu.Unlock()
		return
	}
	p.lastPing = now
	type target struct {
		addr  netip.AddrPort
		relay bool
		txid  [12]byte
	}
	var targets []target
	seen := map[netip.AddrPort]bool{}
	for tx, pi := range p.pings {
		if now.Sub(pi.sent) > pingTimeout {
			delete(p.pings, tx)
			if !pi.relay {
				p.misses[pi.addr]++
			}
		}
	}
	add := func(a netip.AddrPort, relay bool) {
		if !a.IsValid() || (!relay && seen[a]) {
			return
		}
		if !relay && !force && a != p.best && p.misses[a] >= maxMisses {
			return // only tried in a coordinated punch
		}
		seen[a] = true
		var tx [12]byte
		_, _ = rand.Read(tx[:])
		p.pings[tx] = pingInfo{addr: a, relay: relay, sent: now}
		targets = append(targets, target{a, relay, tx})
	}
	for _, a := range p.cfg.Endpoints {
		add(a, false)
	}
	for a := range p.learned {
		add(a, false)
	}
	relay := c.relay
	if relay != nil {
		add(p.cfg.RelayAddr, true)
	}
	dk := p.cfg.DiscoKey
	pc := c.socksLocked()
	c.mu.Unlock()

	for _, t := range targets {
		pkt := disco.Seal(disco.Message{Type: disco.TypePing, TxID: t.txid, NodeKey: c.opt.NodeKey}, c.discoPub, c.discoPriv, dk)
		if t.relay {
			if relay != nil {
				relay.write(pkt, t.addr)
			}
		} else {
			pc.write(pkt, t.addr)
		}
	}
}

func (c *Conn) handleDisco(b []byte, src netip.AddrPort, viaRelay bool) {
	sender := disco.Sender(b)
	c.mu.Lock()
	p := c.byDisco[sender]
	c.mu.Unlock()
	if p == nil {
		return // not a peer we know
	}
	m, err := disco.Open(b, sender, c.discoPriv)
	if err != nil {
		return
	}
	now := time.Now()
	switch m.Type {
	case disco.TypePing:
		pong := disco.Seal(disco.Message{Type: disco.TypePong, TxID: m.TxID, Observed: src}, c.discoPub, c.discoPriv, sender)
		c.mu.Lock()
		pc, relay := c.socksLocked(), c.relay
		newAddr := false
		if !viaRelay {
			if _, ok := p.learned[src]; !ok {
				newAddr = true
			}
			p.learned[src] = now
			c.byAddr[src] = p
		}
		id := p.cfg.ID
		c.mu.Unlock()
		if viaRelay {
			if relay != nil {
				relay.write(pong, src)
			}
		} else {
			pc.write(pong, src)
		}
		if newAddr {
			c.pingPeer(id, true) // punch back to the address the ping came from
		}
	case disco.TypePong:
		c.mu.Lock()
		pi, ok := p.pings[m.TxID]
		if ok {
			delete(p.pings, m.TxID)
			if !pi.relay {
				p.misses[pi.addr] = 0
			}
			rtt := now.Sub(pi.sent)
			if pi.relay {
				p.relayOK, p.relayRTT = now, rtt
			} else {
				stale := !p.best.IsValid() || now.Sub(p.bestAt) > directTrust
				switch {
				case pi.addr == p.best:
					p.bestAt, p.bestLatency = now, rtt
				case stale || rtt < p.bestLatency*8/10:
					if p.best != pi.addr {
						c.opt.Logf("magicsock: peer %s direct path %s (%v)", p.cfg.Name, pi.addr, rtt.Round(time.Millisecond))
					}
					p.best, p.bestAt, p.bestLatency = pi.addr, now, rtt
				}
				c.byAddr[pi.addr] = p
			}
			if m.Observed.IsValid() && !viaRelay {
				c.observed[m.Observed] = now
			}
		}
		c.mu.Unlock()
	}
}

// ---------- STUN ----------

const stunMagic = 0x2112A442

func isSTUN(b []byte) bool {
	return len(b) >= 20 && b[0]&0xc0 == 0 && binary.BigEndian.Uint32(b[4:8]) == stunMagic
}

// SetSTUN sets the STUN servers (host:port).
func (c *Conn) SetSTUN(servers []string) {
	c.mu.Lock()
	changed := strings.Join(servers, ",") != strings.Join(c.stunServers, ",")
	c.stunServers = servers
	c.mu.Unlock()
	if changed {
		go c.sendSTUN()
	}
}

func (c *Conn) sendSTUN() {
	c.mu.Lock()
	servers := append([]string(nil), c.stunServers...)
	pc := c.pc
	c.mu.Unlock()
	if pc == nil {
		return
	}
	for _, s := range servers {
		ua, err := net.ResolveUDPAddr("udp4", s)
		if err != nil {
			c.opt.Logf("magicsock: STUN %s: %v", s, err)
			continue
		}
		msg := stun.MustBuild(stun.TransactionID, stun.BindingRequest)
		c.mu.Lock()
		c.stunTx[msg.TransactionID] = time.Now()
		c.mu.Unlock()
		_, _ = pc.WriteToUDP(msg.Raw, ua)
	}
}

func (c *Conn) handleSTUN(b []byte) {
	var msg stun.Message
	msg.Raw = append([]byte(nil), b...)
	if err := msg.Decode(); err != nil || msg.Type != stun.BindingSuccess {
		return
	}
	c.mu.Lock()
	_, ok := c.stunTx[msg.TransactionID]
	delete(c.stunTx, msg.TransactionID)
	c.mu.Unlock()
	if !ok {
		return
	}
	var xor stun.XORMappedAddress
	if err := xor.GetFrom(&msg); err != nil {
		return
	}
	ip, okIP := netip.AddrFromSlice(xor.IP)
	if !okIP {
		return
	}
	ap := netip.AddrPortFrom(ip.Unmap(), uint16(xor.Port))
	c.mu.Lock()
	changed := c.srflx != ap
	c.srflx = ap
	c.mu.Unlock()
	if changed {
		c.opt.Logf("magicsock: STUN says our public address is %s", ap)
		c.endpointsMaybeChanged()
	}
}

// ---------- endpoints ----------

// SetExclude sets ranges that are never reported as our addresses (the overlay).
func (c *Conn) SetExclude(p []netip.Prefix) {
	c.mu.Lock()
	c.exclude = p
	c.mu.Unlock()
}

// LocalPort returns the UDP port, or 0.
func (c *Conn) LocalPort() uint16 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pc == nil {
		return 0
	}
	return uint16(c.pc.LocalAddr().(*net.UDPAddr).Port)
}

// Endpoints returns our candidate addresses: LAN addresses, the STUN address
// and addresses peers saw us at.
func (c *Conn) Endpoints() []string {
	port := c.LocalPort()
	if port == 0 {
		return nil
	}
	c.mu.Lock()
	exclude := c.exclude
	srflx := c.srflx
	has6 := c.pc6 != nil
	var mapped netip.AddrPort
	if c.pmMap != nil && c.pmMap.Internal == port {
		mapped = c.pmMap.External
	}
	var obs []netip.AddrPort
	for a, t := range c.observed {
		if time.Since(t) < 2*time.Minute {
			obs = append(obs, a)
		} else {
			delete(c.observed, a)
		}
	}
	c.mu.Unlock()

	set := map[string]bool{}
	for _, a := range LocalAddrs(exclude) {
		set[netip.AddrPortFrom(a, port).String()] = true
	}
	if has6 {
		for _, a := range LocalAddrs6() {
			set[netip.AddrPortFrom(a, port).String()] = true
		}
	}
	if srflx.IsValid() {
		set[srflx.String()] = true
	}
	if mapped.IsValid() {
		set[mapped.String()] = true
	}
	for _, a := range obs {
		set[a.String()] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// LocalAddrs lists the IPv4 addresses of interfaces that are up, without
// loopback and without the excluded ranges.
func LocalAddrs(exclude []netip.Prefix) []netip.Addr {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if !ok {
				continue
			}
			ip = ip.Unmap()
			if !ip.Is4() || ip.IsLinkLocalUnicast() {
				continue
			}
			skip := false
			for _, p := range exclude {
				if p.Contains(ip) {
					skip = true
				}
			}
			if !skip {
				out = append(out, ip)
			}
		}
	}
	return out
}

// LocalAddrs6 lists the global and unique-local IPv6 addresses of interfaces
// that are up. A global IPv6 address usually has no NAT: peers reach it
// directly when the firewall lets the reply in.
func LocalAddrs6() []netip.Addr {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if ok && usable6(ip) {
				out = append(out, ip)
			}
		}
	}
	return out
}

// usable6 reports whether ip is an IPv6 address worth giving to peers.
func usable6(ip netip.Addr) bool {
	return ip.Is6() && !ip.Is4In6() && ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast()
}

func (c *Conn) endpointsMaybeChanged() {
	eps := strings.Join(c.Endpoints(), ",") + "|" + c.RelayAddr()
	c.mu.Lock()
	changed := eps != c.lastEPs
	c.lastEPs = eps
	c.mu.Unlock()
	if changed && c.opt.OnEndpointsChange != nil {
		c.opt.OnEndpointsChange()
	}
}

// Paths returns the path in use to each peer.
func (c *Conn) Paths() []proto.PathStat {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []proto.PathStat{}
	for id, p := range c.peers {
		ps := proto.PathStat{PeerID: id, Path: "none"}
		switch {
		case p.directOK(now):
			ps.Path, ps.Addr, ps.LatencyMS = "direct", p.best.String(), int(p.bestLatency.Milliseconds())
		case c.relay != nil && now.Sub(p.relayOK) < directTrust && p.relayAllowed(now):
			ps.Path, ps.Addr, ps.LatencyMS = "relay", p.cfg.RelayAddr.String(), int(p.relayRTT.Milliseconds())
		}
		out = append(out, ps)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PeerID < out[j].PeerID })
	return out
}

// ---------- port mapping ----------

// updatePortMap makes or renews the mapping of our UDP port on the router.
func (c *Conn) updatePortMap() {
	port := c.LocalPort()
	c.mu.Lock()
	prev := c.pmMap
	c.mu.Unlock()
	var m *portmap.Mapping
	var err error
	if port != 0 {
		if prev != nil && prev.Internal != port {
			c.pm.Unmap(context.Background(), prev) // the socket moved to a new port
			prev = nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		m, err = c.pm.Map(ctx, port, prev)
		cancel()
	}
	now := time.Now()
	c.mu.Lock()
	c.pmBusy = false
	select {
	case <-c.shutdown:
		c.mu.Unlock()
		if m != nil {
			c.pm.Unmap(context.Background(), m)
		}
		return
	default:
	}
	old := c.pmMap.String()
	c.pmMap = m
	if m != nil {
		renew := m.Lifetime / 2
		if renew < time.Minute {
			renew = time.Minute
		}
		c.pmNext, c.pmError = now.Add(renew), ""
	} else {
		c.pmNext = now.Add(portmapRetry)
		msg := "no port"
		if err != nil {
			msg = err.Error()
		}
		if msg != c.pmError {
			c.opt.Logf("magicsock: no port mapping on the router: %s", msg)
		}
		c.pmError = msg
	}
	c.mu.Unlock()
	if m.String() != old {
		if m != nil {
			c.opt.Logf("magicsock: router port mapping %s", m)
		}
		c.endpointsMaybeChanged()
	}
}

// PortMapping describes the router port mapping, for example
// "nat-pmp 198.51.100.7:41641", or "" when there is none.
func (c *Conn) PortMapping() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pmMap.String()
}

// ---------- background ----------

func (c *Conn) maintain() {
	ping := time.NewTicker(pingInterval)
	stunT := time.NewTicker(stunInterval)
	defer ping.Stop()
	defer stunT.Stop()
	for {
		select {
		case <-c.shutdown:
			return
		case <-ping.C:
			c.mu.Lock()
			ids := make([]int64, 0, len(c.peers))
			for id := range c.peers {
				ids = append(ids, id)
			}
			retryRelay := c.relay == nil && c.turnInfo != nil && time.Since(c.turnTried) > relayRetry
			doMap := c.pm != nil && c.pc != nil && !c.pmBusy && !time.Now().Before(c.pmNext)
			if doMap {
				c.pmBusy = true
			}
			c.mu.Unlock()
			if doMap {
				go c.updatePortMap()
			}
			for _, id := range ids {
				c.pingPeer(id, false)
			}
			if retryRelay {
				c.startRelay()
			}
			c.endpointsMaybeChanged()
		case <-stunT.C:
			c.sendSTUN()
		}
	}
}

// Shutdown stops the Conn and its relay.
func (c *Conn) Shutdown() {
	c.shutdownOne.Do(func() {
		close(c.shutdown)
		_ = c.Close()
		c.mu.Lock()
		r := c.relay
		c.relay = nil
		m := c.pmMap
		c.pmMap = nil
		c.mu.Unlock()
		if m != nil {
			c.pm.Unmap(context.Background(), m)
		}
		if r != nil {
			r.close()
		}
	})
}

// Endpoint is a peer as wireguard-go sees it.
type Endpoint struct {
	c  *Conn
	id int64
}

// ClearSrc is a no-op.
func (e *Endpoint) ClearSrc() {}

// SrcToString is empty.
func (e *Endpoint) SrcToString() string { return "" }

// DstToString names the peer.
func (e *Endpoint) DstToString() string { return "peer-" + strconv.FormatInt(e.id, 10) }

// DstToBytes is used by WireGuard cookies.
func (e *Endpoint) DstToBytes() []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, uint64(e.id))
	return b
}

// DstIP is not known (the path changes).
func (e *Endpoint) DstIP() netip.Addr { return netip.Addr{} }

// SrcIP is not known.
func (e *Endpoint) SrcIP() netip.Addr { return netip.Addr{} }

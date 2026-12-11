// Package engine runs a peer: WireGuard over magicsock, the packet filter,
// the site NAT and the long-poll to the control server. Platforms give it a
// TUN device and a Router that sets addresses and routes.
package engine

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/control"
	"github.com/monarsh/snatchpark-vpn/core/disco"
	"github.com/monarsh/snatchpark-vpn/core/filter"
	"github.com/monarsh/snatchpark-vpn/core/magicsock"
	"github.com/monarsh/snatchpark-vpn/core/sitenat"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// RouterConfig is the OS network setup for the tunnel.
type RouterConfig struct {
	LocalAddr   netip.Prefix   // our overlay address, /32
	OverlayCIDR netip.Prefix   // the whole overlay range
	Routes      []netip.Prefix // mapped site ranges to send into the tunnel
	SiteRouter  bool           // forward to the LAN
	SNAT        bool           // masquerade tunnel traffic to the LAN
	RealSubnets []netip.Prefix // LAN ranges this router serves
}

// Equal compares two configs.
func (a RouterConfig) Equal(b RouterConfig) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

// Router applies a RouterConfig to the OS.
type Router interface {
	Set(RouterConfig) error
	Close() error
}

// Config for a new Engine.
type Config struct {
	State        *State
	TUN          tun.Device
	Router       Router
	ListenPort   uint16
	Hostname     string
	OS           string
	Version      string
	Logf         func(format string, args ...any)
	ListenPacket func(network, addr string) (net.PacketConn, error)
	// OnNetmap is called after each new netmap (optional).
	OnNetmap func(*proto.Netmap)
}

// Engine is a running peer.
type Engine struct {
	cfg    Config
	ctl    *control.Client
	magic  *magicsock.Conn
	dev    *device.Device
	wrap   *wrapTUN
	filter *filter.Filter
	nat    *sitenat.NAT

	kick chan struct{}

	mu        sync.Mutex
	netmap    *proto.Netmap
	wgPeers   map[string]bool // hex public keys configured
	routerCfg *RouterConfig
	lastErr   string
	lastPoll  time.Time
}

// New starts WireGuard on the TUN device.
func New(cfg Config) (*Engine, error) {
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	st := cfg.State
	if st.NodeToken == "" || st.Server == "" {
		return nil, errors.New("not enrolled: run login first")
	}
	pubB64, err := PublicKey(st.PrivateKey)
	if err != nil {
		return nil, err
	}
	nodePub, _ := disco.ParseKey(pubB64)
	discoPriv, err := disco.ParseKey(st.DiscoPrivate)
	if err != nil {
		return nil, fmt.Errorf("disco key: %w", err)
	}
	e := &Engine{
		cfg:     cfg,
		ctl:     control.New(st.Server),
		filter:  filter.New(),
		nat:     sitenat.New(),
		kick:    make(chan struct{}, 1),
		wgPeers: map[string]bool{},
	}
	e.magic = magicsock.New(magicsock.Options{
		SelfID:            st.PeerID,
		DiscoPriv:         discoPriv,
		NodeKey:           nodePub,
		Logf:              cfg.Logf,
		OnEndpointsChange: e.Kick,
		CallMeMaybe: func(id int64) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = e.ctl.CallMeMaybe(ctx, st.NodeToken, id)
		},
		ListenPacket: cfg.ListenPacket,
	})
	e.wrap = &wrapTUN{inner: cfg.TUN, filter: e.filter, nat: e.nat}
	logger := &device.Logger{
		Verbosef: func(string, ...any) {},
		Errorf:   func(f string, a ...any) { cfg.Logf("wireguard: "+f, a...) },
	}
	e.dev = device.NewDevice(e.wrap, e.magic, logger)
	// Keep our own endpoints: wireguard-go must not roam to a packet source.
	e.dev.DisableSomeRoamingForBrokenMobileSemantics()
	privHex, _ := B64ToHex(st.PrivateKey)
	if err := e.dev.IpcSet(fmt.Sprintf("private_key=%s\nlisten_port=%d\n", privHex, cfg.ListenPort)); err != nil {
		e.dev.Close()
		return nil, err
	}
	if err := e.dev.Up(); err != nil {
		e.dev.Close()
		return nil, err
	}
	return e, nil
}

// Kick makes the poll loop send our state now.
func (e *Engine) Kick() {
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

// Run polls the control server until ctx ends or the token is refused.
func (e *Engine) Run(ctx context.Context) error {
	backoff := time.Second
	var version uint64
	for ctx.Err() == nil {
		pctx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			select {
			case <-e.kick:
				// Send new endpoints: start a fresh poll (after a short pause to batch changes).
				time.Sleep(300 * time.Millisecond)
				cancel()
			case <-done:
			}
		}()
		nm, err := e.ctl.Poll(pctx, e.cfg.State.NodeToken, e.pollRequest(version))
		close(done)
		kicked := pctx.Err() != nil && ctx.Err() == nil
		cancel()
		if err != nil {
			if errors.Is(err, control.ErrUnauthorized) {
				e.setErr(err.Error())
				return err
			}
			if kicked {
				version = 0 // ask for a full netmap with the new endpoints
				continue
			}
			e.setErr(err.Error())
			e.cfg.Logf("control: %v (retry in %v)", err, backoff)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		e.setErr("")
		if nm.Version != version || len(nm.Punch) > 0 {
			if err := e.apply(nm); err != nil {
				e.cfg.Logf("apply netmap: %v", err)
				e.setErr(err.Error())
			}
		} else {
			// Same netmap: refresh the TURN credentials only.
			e.magic.SetTURN(nm.TURN)
		}
		version = nm.Version
	}
	return ctx.Err()
}

func (e *Engine) setErr(s string) {
	e.mu.Lock()
	e.lastErr = s
	if s == "" {
		e.lastPoll = time.Now()
	}
	e.mu.Unlock()
}

func (e *Engine) pollRequest(version uint64) proto.PollRequest {
	pub, _ := PublicKey(e.cfg.State.PrivateKey)
	var lans []string
	for _, a := range magicsock.LocalAddrs(nil) {
		lans = append(lans, a.String())
	}
	return proto.PollRequest{
		Version:   version,
		Endpoints: e.magic.Endpoints(),
		RelayAddr: e.magic.RelayAddr(),
		DiscoKey:  e.magic.DiscoPublic().String(),
		NodeKey:   pub,
		Hostname:  e.cfg.Hostname,
		OS:        e.cfg.OS,
		ClientVer: e.cfg.Version,
		Paths:     e.magic.Paths(),
		LANAddrs:  lans,
	}
}

func parsePrefixes(in []string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range in {
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
		}
	}
	return out
}

func (e *Engine) apply(nm *proto.Netmap) error {
	overlay, _ := netip.ParsePrefix(nm.OverlayCIDR)
	routes := parsePrefixes(nm.Routes)
	var reals, mapped []netip.Prefix
	for _, m := range nm.SiteNAT {
		if p, err := netip.ParsePrefix(m.Real); err == nil {
			reals = append(reals, p)
		}
		if p, err := netip.ParsePrefix(m.Mapped); err == nil {
			mapped = append(mapped, p)
		}
	}
	// Never offer tunnel addresses as UDP endpoints.
	e.magic.SetExclude(append(append([]netip.Prefix{overlay}, routes...), mapped...))
	e.magic.SetSTUN(nm.STUN)
	e.magic.SetTURN(nm.TURN)

	var mp []magicsock.PeerConfig
	for _, p := range nm.Peers {
		dk, err := disco.ParseKey(p.DiscoKey)
		if err != nil {
			continue
		}
		pc := magicsock.PeerConfig{ID: p.ID, Name: p.Name, DiscoKey: dk}
		for _, ep := range p.Endpoints {
			if ap, err := netip.ParseAddrPort(ep); err == nil {
				pc.Endpoints = append(pc.Endpoints, ap)
			}
		}
		if ap, err := netip.ParseAddrPort(p.RelayAddr); err == nil {
			pc.RelayAddr = ap
		}
		mp = append(mp, pc)
	}
	e.magic.SetPeers(mp)

	// WireGuard peers: update in place so sessions survive.
	var b strings.Builder
	keep := map[string]bool{}
	for _, p := range nm.Peers {
		hx, err := B64ToHex(p.NodeKey)
		if err != nil {
			continue
		}
		keep[hx] = true
		fmt.Fprintf(&b, "public_key=%s\nendpoint=peer-%d\npersistent_keepalive_interval=25\nreplace_allowed_ips=true\n", hx, p.ID)
		for _, a := range p.AllowedIPs {
			fmt.Fprintf(&b, "allowed_ip=%s\n", a)
		}
	}
	e.mu.Lock()
	for hx := range e.wgPeers {
		if !keep[hx] {
			fmt.Fprintf(&b, "public_key=%s\nremove=true\n", hx)
		}
	}
	e.wgPeers = keep
	e.mu.Unlock()
	if b.Len() > 0 {
		if err := e.dev.IpcSet(b.String()); err != nil {
			return fmt.Errorf("wireguard config: %w", err)
		}
	}

	e.filter.Set(nm.Filter)
	e.nat.Set(nm.SiteNAT)

	rc := RouterConfig{OverlayCIDR: overlay, Routes: routes, SiteRouter: len(nm.SiteNAT) > 0, SNAT: nm.SNAT, RealSubnets: reals}
	if a, err := netip.ParseAddr(nm.Self.OverlayIP); err == nil {
		rc.LocalAddr = netip.PrefixFrom(a, 32)
	}
	sort.Slice(rc.Routes, func(i, j int) bool { return rc.Routes[i].String() < rc.Routes[j].String() })
	e.mu.Lock()
	same := e.routerCfg != nil && e.routerCfg.Equal(rc)
	e.netmap = nm
	e.mu.Unlock()
	if !same && rc.LocalAddr.IsValid() && e.cfg.Router != nil {
		if err := e.cfg.Router.Set(rc); err != nil {
			return fmt.Errorf("router: %w", err)
		}
		e.mu.Lock()
		e.routerCfg = &rc
		e.mu.Unlock()
		e.cfg.Logf("network: address %s, %d route(s), site router=%v", rc.LocalAddr, len(rc.Routes), rc.SiteRouter)
	}
	for _, id := range nm.Punch {
		e.magic.Punch(id)
	}
	if e.cfg.OnNetmap != nil {
		e.cfg.OnNetmap(nm)
	}
	return nil
}

// Status is a summary for the CLI and apps.
type Status struct {
	Server     string             `json:"server"`
	Approved   bool               `json:"approved"`
	Message    string             `json:"message,omitempty"`
	Name       string             `json:"name"`
	OverlayIP  string             `json:"overlay_ip"`
	Endpoints  []string           `json:"endpoints"`
	RelayAddr  string             `json:"relay_addr"`
	PortMap    string             `json:"port_map,omitempty"` // router port mapping, e.g. "upnp 198.51.100.7:41641"
	STUN       []string           `json:"stun,omitempty"`     // STUN servers of the control server
	Routes     []string           `json:"routes"`
	SiteNAT    []proto.NATMapping `json:"site_nat"`
	Peers      []PeerStatus       `json:"peers"`
	LastError  string             `json:"last_error,omitempty"`
	LastPoll   time.Time          `json:"last_poll"`
	RxBytes    uint64             `json:"rx_bytes"`
	TxBytes    uint64             `json:"tx_bytes"`
	Dropped    uint64             `json:"dropped"`
	ListenPort uint16             `json:"listen_port"`
}

// PeerStatus is one peer in Status.
type PeerStatus struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	OverlayIP  string   `json:"overlay_ip"`
	AllowedIPs []string `json:"allowed_ips"`
	Online     bool     `json:"online"`
	Path       string   `json:"path"`
	Addr       string   `json:"addr,omitempty"`
	LatencyMS  int      `json:"latency_ms,omitempty"`
}

// Status returns the current state.
func (e *Engine) Status() Status {
	e.mu.Lock()
	nm := e.netmap
	s := Status{Server: e.cfg.State.Server, LastError: e.lastErr, LastPoll: e.lastPoll}
	e.mu.Unlock()
	s.Endpoints = e.magic.Endpoints()
	s.RelayAddr = e.magic.RelayAddr()
	s.PortMap = e.magic.PortMapping()
	s.RxBytes, s.TxBytes, s.Dropped = e.wrap.rx.Load(), e.wrap.tx.Load(), e.wrap.dropped.Load()
	s.ListenPort = e.magic.LocalPort()
	if nm == nil {
		return s
	}
	s.Approved, s.Message = nm.Approved, nm.Message
	s.Name, s.OverlayIP = nm.Self.Name, nm.Self.OverlayIP
	s.Routes, s.SiteNAT = nm.Routes, nm.SiteNAT
	s.STUN = nm.STUN
	paths := map[int64]proto.PathStat{}
	for _, p := range e.magic.Paths() {
		paths[p.PeerID] = p
	}
	for _, p := range nm.Peers {
		ps := paths[p.ID]
		s.Peers = append(s.Peers, PeerStatus{ID: p.ID, Name: p.Name, OverlayIP: p.OverlayIP, AllowedIPs: p.AllowedIPs, Online: p.Online, Path: ps.Path, Addr: ps.Addr, LatencyMS: ps.LatencyMS})
	}
	return s
}

// Close stops WireGuard and the transport, and resets the OS network.
func (e *Engine) Close() {
	e.dev.Close()
	e.magic.Shutdown()
	if e.cfg.Router != nil {
		_ = e.cfg.Router.Close()
	}
}

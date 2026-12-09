// Package filter decides which packets from the tunnel reach this host.
// Rules come from the control server; everything else is dropped, except
// replies to connections this host opened (tracked here).
package filter

import (
	"net/netip"
	"sync"
	"time"

	"github.com/monarsh/snatchpark-vpn/core/packet"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

type rule struct {
	src, dst []netip.Prefix
	proto    uint8 // 0 = any
	ports    []proto.PortRange
}

type flowKey struct {
	proto            uint8
	src, dst         netip.Addr
	srcPort, dstPort uint16
}

// Filter is safe for use by many goroutines.
type Filter struct {
	mu    sync.RWMutex
	rules []rule

	ctMu  sync.Mutex
	flows map[flowKey]time.Time // reply keys that are allowed until the time
	last  time.Time
}

// New returns a filter that drops everything.
func New() *Filter {
	return &Filter{flows: map[flowKey]time.Time{}}
}

// Set replaces the rules.
func (f *Filter) Set(rules []proto.FilterRule) {
	var out []rule
	for _, r := range rules {
		var x rule
		for _, s := range r.Src {
			if p, err := netip.ParsePrefix(s); err == nil {
				x.src = append(x.src, p)
			}
		}
		for _, s := range r.Dst {
			if p, err := netip.ParsePrefix(s); err == nil {
				x.dst = append(x.dst, p)
			}
		}
		switch r.Proto {
		case "tcp":
			x.proto = packet.TCP
		case "udp":
			x.proto = packet.UDP
		case "icmp":
			x.proto = packet.ICMP
		}
		x.ports = r.Ports
		out = append(out, x)
	}
	f.mu.Lock()
	f.rules = out
	f.mu.Unlock()
}

const flowTTL = 3 * time.Minute

// Track records an outgoing packet so its replies are let in.
func (f *Filter) Track(b []byte) {
	p, ok := packet.Parse(b)
	if !ok || p.Fragment {
		return
	}
	k := flowKey{proto: p.Proto, src: p.Dst, dst: p.Src, srcPort: p.DstPort, dstPort: p.SrcPort}
	if p.Proto == packet.ICMP {
		if p.ICMPType != 8 { // only echo requests start a flow
			return
		}
		k = flowKey{proto: packet.ICMP, src: p.Dst, dst: p.Src, srcPort: p.SrcPort, dstPort: 0}
	}
	now := time.Now()
	f.ctMu.Lock()
	f.flows[k] = now.Add(flowTTL)
	if now.Sub(f.last) > time.Minute {
		for key, exp := range f.flows {
			if now.After(exp) {
				delete(f.flows, key)
			}
		}
		f.last = now
	}
	f.ctMu.Unlock()
}

// Allow reports whether an incoming packet may reach this host.
func (f *Filter) Allow(b []byte) bool {
	p, ok := packet.Parse(b)
	if !ok {
		return false // IPv6 and broken packets are not used in the overlay
	}
	// A reply to a flow this host opened.
	k := flowKey{proto: p.Proto, src: p.Src, dst: p.Dst, srcPort: p.SrcPort, dstPort: p.DstPort}
	if p.Proto == packet.ICMP && p.ICMPType == 0 {
		k = flowKey{proto: packet.ICMP, src: p.Src, dst: p.Dst, srcPort: p.SrcPort}
	}
	if !p.Fragment {
		f.ctMu.Lock()
		exp, found := f.flows[k]
		f.ctMu.Unlock()
		if found && time.Now().Before(exp) {
			return true
		}
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, r := range f.rules {
		if r.proto != 0 && r.proto != p.Proto {
			continue
		}
		if !contains(r.src, p.Src) || !contains(r.dst, p.Dst) {
			continue
		}
		// ICMP errors (unreachable, time exceeded) between allowed hosts pass.
		if len(r.ports) > 0 && (p.Proto == packet.TCP || p.Proto == packet.UDP) && !p.Fragment {
			match := false
			for _, pr := range r.ports {
				if p.DstPort >= pr.First && p.DstPort <= pr.Last {
					match = true
					break
				}
			}
			if !match {
				continue
			}
		}
		return true
	}
	// ICMP errors about flows this host opened (path MTU, unreachable).
	if p.Proto == packet.ICMP && (p.ICMPType == 3 || p.ICMPType == 11) {
		return f.knownPeer(p.Src)
	}
	return false
}

func (f *Filter) knownPeer(a netip.Addr) bool {
	f.ctMu.Lock()
	defer f.ctMu.Unlock()
	for k := range f.flows {
		if k.src == a {
			return true
		}
	}
	return false
}

func contains(list []netip.Prefix, a netip.Addr) bool {
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

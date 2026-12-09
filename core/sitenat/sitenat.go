// Package sitenat translates between mapped and real addresses on a site
// router. Peers use the mapped range (unique in the network); the LAN uses the
// real range (which may repeat in other sites). The mapping is 1:1 and
// stateless: the host bits stay the same.
package sitenat

import (
	"net/netip"
	"sync"

	"github.com/monarsh/snatchpark-vpn/core/packet"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

type mapping struct {
	mapped, real netip.Prefix
}

// NAT is safe for use by many goroutines.
type NAT struct {
	mu sync.RWMutex
	m  []mapping
}

// New returns an empty NAT (no translation).
func New() *NAT { return &NAT{} }

// Set replaces the mappings.
func (n *NAT) Set(list []proto.NATMapping) {
	var out []mapping
	for _, x := range list {
		mp, err1 := netip.ParsePrefix(x.Mapped)
		rp, err2 := netip.ParsePrefix(x.Real)
		if err1 != nil || err2 != nil || mp.Bits() != rp.Bits() {
			continue
		}
		out = append(out, mapping{mp.Masked(), rp.Masked()})
	}
	n.mu.Lock()
	n.m = out
	n.mu.Unlock()
}

// Active reports whether any mapping is set.
func (n *NAT) Active() bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return len(n.m) > 0
}

// Inbound rewrites a packet from the tunnel: a mapped destination becomes real.
func (n *NAT) Inbound(b []byte) {
	p, ok := packet.Parse(b)
	if !ok {
		return
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, m := range n.m {
		if m.mapped.Contains(p.Dst) {
			packet.SetDst(b, Translate(p.Dst, m.mapped, m.real))
			return
		}
	}
}

// Outbound rewrites a packet going into the tunnel: a real source becomes mapped.
func (n *NAT) Outbound(b []byte) {
	p, ok := packet.Parse(b)
	if !ok {
		return
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, m := range n.m {
		if m.real.Contains(p.Src) {
			packet.SetSrc(b, Translate(p.Src, m.real, m.mapped))
			return
		}
	}
}

// Translate moves addr from prefix from into prefix to, keeping the host bits.
func Translate(addr netip.Addr, from, to netip.Prefix) netip.Addr {
	a := addr.As4()
	t := to.Masked().Addr().As4()
	bits := from.Bits()
	var out [4]byte
	for i := 0; i < 4; i++ {
		var mask byte
		for b := 0; b < 8; b++ {
			if i*8+b < bits {
				mask |= 0x80 >> b
			}
		}
		out[i] = (t[i] & mask) | (a[i] &^ mask)
	}
	return netip.AddrFrom4(out)
}

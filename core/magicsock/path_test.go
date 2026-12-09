package magicsock

import (
	"net/netip"
	"testing"
	"time"
)

// The relay is the last option: it is allowed only after a direct search
// without success, and again only after a lost direct path is searched again.
func TestRelayIsLastOption(t *testing.T) {
	now := time.Now()
	addr := netip.MustParseAddrPort("203.0.113.11:41641")
	p := &peer{cfg: PeerConfig{Endpoints: []netip.AddrPort{addr}}, learned: map[netip.AddrPort]time.Time{}, searchFrom: now}

	if p.relayAllowed(now.Add(2 * time.Second)) {
		t.Fatal("relay allowed during the direct search")
	}
	if !p.relayAllowed(now.Add(directGrace)) {
		t.Fatal("relay not allowed after the direct search failed")
	}

	// A direct path works: no relay.
	p.best, p.bestAt = addr, now.Add(10*time.Second)
	if !p.directOK(now.Add(11 * time.Second)) {
		t.Fatal("direct path not used")
	}
	// The direct path is lost: search directly again before the relay.
	lost := p.bestAt.Add(directTrust)
	if p.directOK(lost) {
		t.Fatal("stale direct path used")
	}
	if p.relayAllowed(lost.Add(time.Second)) {
		t.Fatal("relay allowed right after the direct path was lost")
	}
	if !p.relayAllowed(lost.Add(directGrace)) {
		t.Fatal("relay not allowed after the second search failed")
	}

	// No direct address at all: relay at once.
	q := &peer{learned: map[netip.AddrPort]time.Time{}, searchFrom: now}
	if !q.relayAllowed(now) {
		t.Fatal("peer without addresses must use the relay")
	}
}

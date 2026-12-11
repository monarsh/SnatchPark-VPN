package magicsock

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/monarsh/snatchpark-vpn/core/disco"
)

// Two peers that know only each other's IPv6 address find a direct path.
func TestDirectPathOverIPv6(t *testing.T) {
	_, privA := disco.NewKeyPair()
	_, privB := disco.NewKeyPair()
	a := New(Options{SelfID: 1, DiscoPriv: privA})
	b := New(Options{SelfID: 2, DiscoPriv: privB})
	defer a.Shutdown()
	defer b.Shutdown()
	if _, _, err := a.Open(0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Open(0); err != nil {
		t.Fatal(err)
	}
	if a.pc6 == nil || b.pc6 == nil {
		if os.Getenv("SPVPN_REQUIRE_IPV6") != "" {
			t.Fatal("no IPv6 socket, and SPVPN_REQUIRE_IPV6 is set")
		}
		t.Skip("no IPv6 on this machine")
	}
	v6 := func(c *Conn) netip.AddrPort { return netip.AddrPortFrom(netip.IPv6Loopback(), c.LocalPort()) }
	a.SetPeers([]PeerConfig{{ID: 2, Name: "b", DiscoKey: b.DiscoPublic(), Endpoints: []netip.AddrPort{v6(b)}}})
	b.SetPeers([]PeerConfig{{ID: 1, Name: "a", DiscoKey: a.DiscoPublic(), Endpoints: []netip.AddrPort{v6(a)}}})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.pingPeer(2, true)
		if ps := a.Paths(); len(ps) == 1 && ps[0].Path == "direct" {
			if ps[0].Addr != v6(b).String() {
				t.Fatalf("direct path on %s, want %s", ps[0].Addr, v6(b))
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no direct IPv6 path: %+v", a.Paths())
}

func TestUsable6(t *testing.T) {
	for s, want := range map[string]bool{
		"2001:db8::1": true, "fd00::1": true, "fe80::1": false, "::1": false,
		"::ffff:192.0.2.1": false, "192.0.2.1": false,
	} {
		if got := usable6(netip.MustParseAddr(s)); got != want {
			t.Errorf("usable6(%s) = %v, want %v", s, got, want)
		}
	}
}

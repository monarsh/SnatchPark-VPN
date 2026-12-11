package magicsock

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/monarsh/snatchpark-vpn/core/disco"
	"golang.zx2c4.com/wireguard/conn"
)

// openConn opens c and reads its sockets, as wireguard-go does with the
// receive functions of a Bind.
func openConn(t *testing.T, c *Conn) {
	t.Helper()
	fns, _, err := c.Open(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range fns {
		go func(fn conn.ReceiveFunc) {
			bufs := [][]byte{make([]byte, 2048)}
			sizes := make([]int, 1)
			eps := make([]conn.Endpoint, 1)
			for {
				if _, err := fn(bufs, sizes, eps); err != nil {
					return
				}
			}
		}(fn)
	}
}

// directPath makes two peers that know only each other's address on ip (a
// loopback address) and waits for a direct path between them.
func directPath(t *testing.T, ip netip.Addr) {
	_, privA := disco.NewKeyPair()
	_, privB := disco.NewKeyPair()
	a := New(Options{SelfID: 1, DiscoPriv: privA, NoPortMap: true})
	b := New(Options{SelfID: 2, DiscoPriv: privB, NoPortMap: true})
	defer a.Shutdown()
	defer b.Shutdown()
	openConn(t, a)
	openConn(t, b)
	if ip.Is6() && (a.pc6 == nil || b.pc6 == nil) {
		if os.Getenv("SPVPN_REQUIRE_IPV6") != "" {
			t.Fatal("no IPv6 socket, and SPVPN_REQUIRE_IPV6 is set")
		}
		t.Skip("no IPv6 on this machine")
	}
	at := func(c *Conn) netip.AddrPort { return netip.AddrPortFrom(ip, c.LocalPort()) }
	a.SetPeers([]PeerConfig{{ID: 2, Name: "b", DiscoKey: b.DiscoPublic(), Endpoints: []netip.AddrPort{at(b)}}})
	b.SetPeers([]PeerConfig{{ID: 1, Name: "a", DiscoKey: a.DiscoPublic(), Endpoints: []netip.AddrPort{at(a)}}})

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.pingPeer(2, true)
		if ps := a.Paths(); len(ps) == 1 && ps[0].Path == "direct" {
			if ps[0].Addr != at(b).String() {
				t.Fatalf("direct path on %s, want %s", ps[0].Addr, at(b))
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no direct path on %s: %+v", ip, a.Paths())
}

// The same test on IPv4 checks the test itself where there is no IPv6.
func TestDirectPathOverIPv4(t *testing.T) { directPath(t, netip.MustParseAddr("127.0.0.1")) }

// Two peers that know only each other's IPv6 address find a direct path.
func TestDirectPathOverIPv6(t *testing.T) { directPath(t, netip.IPv6Loopback()) }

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

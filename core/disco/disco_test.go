package disco

import (
	"net/netip"
	"testing"
)

func TestSealOpen(t *testing.T) {
	aPub, aPriv := NewKeyPair()
	bPub, bPriv := NewKeyPair()
	if Public(aPriv) != aPub {
		t.Fatal("Public() mismatch")
	}
	m := Message{Type: TypePong, TxID: [12]byte{1, 2, 3}, Observed: netip.MustParseAddrPort("203.0.113.7:41641")}
	pkt := Seal(m, aPub, aPriv, bPub)
	if !IsDisco(pkt) || Sender(pkt) != aPub {
		t.Fatal("header")
	}
	got, err := Open(pkt, aPub, bPriv)
	if err != nil || got.TxID != m.TxID || got.Observed != m.Observed {
		t.Fatalf("open: %+v %v", got, err)
	}
	// A third party cannot open it, and a forged sender fails.
	_, cPriv := NewKeyPair()
	if _, err := Open(pkt, aPub, cPriv); err == nil {
		t.Fatal("wrong receiver opened the packet")
	}
	pkt[len(pkt)-1] ^= 1
	if _, err := Open(pkt, aPub, bPriv); err == nil {
		t.Fatal("tampered packet opened")
	}
}

// A pong carries an IPv4 or an IPv6 observed address.
func TestPongObservedIPv4AndIPv6(t *testing.T) {
	aPub, aPriv := NewKeyPair()
	bPub, bPriv := NewKeyPair()
	for _, s := range []string{"203.0.113.7:41641", "[2001:db8::7]:41641", "[::1]:9"} {
		m := Message{Type: TypePong, TxID: [12]byte{9}, Observed: netip.MustParseAddrPort(s)}
		got, err := Open(Seal(m, aPub, aPriv, bPub), aPub, bPriv)
		if err != nil || got.Observed != m.Observed {
			t.Fatalf("%s: got %v %v", s, got.Observed, err)
		}
	}
}

func TestWireGuardNotDisco(t *testing.T) {
	wg := make([]byte, 148)
	wg[0] = 1
	if IsDisco(wg) {
		t.Fatal("wireguard packet seen as disco")
	}
}

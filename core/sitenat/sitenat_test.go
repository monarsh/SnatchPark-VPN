package sitenat

import (
	"encoding/binary"
	"net/netip"
	"testing"

	"github.com/monarsh/snatchpark-vpn/core/filter"
	"github.com/monarsh/snatchpark-vpn/core/packet"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// udpPacket builds an IPv4/UDP packet with valid checksums.
func udpPacket(src, dst string, sport, dport uint16) []byte {
	payload := []byte("hello")
	b := make([]byte, 20+8+len(payload))
	b[0] = 0x45
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	b[8] = 64
	b[9] = packet.UDP
	s, d := netip.MustParseAddr(src).As4(), netip.MustParseAddr(dst).As4()
	copy(b[12:], s[:])
	copy(b[16:], d[:])
	binary.BigEndian.PutUint16(b[10:], packet.Checksum(b[:20], 0))
	u := b[20:]
	binary.BigEndian.PutUint16(u[0:], sport)
	binary.BigEndian.PutUint16(u[2:], dport)
	binary.BigEndian.PutUint16(u[4:], uint16(8+len(payload)))
	copy(u[8:], payload)
	binary.BigEndian.PutUint16(u[6:], udpChecksum(b))
	return b
}

func udpChecksum(b []byte) uint16 {
	u := b[20:]
	pseudo := make([]byte, 12)
	copy(pseudo[0:], b[12:20])
	pseudo[9] = packet.UDP
	binary.BigEndian.PutUint16(pseudo[10:], uint16(len(u)))
	saved := [2]byte{u[6], u[7]}
	u[6], u[7] = 0, 0
	var sum uint32
	for i := 0; i < len(pseudo); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(pseudo[i:]))
	}
	c := packet.Checksum(u, sum)
	u[6], u[7] = saved[0], saved[1]
	if c == 0 {
		c = 0xffff
	}
	return c
}

func checksumsOK(t *testing.T, b []byte) {
	t.Helper()
	if packet.Checksum(b[:20], 0) != 0 {
		t.Fatal("bad IP checksum")
	}
	if got, want := binary.BigEndian.Uint16(b[26:]), udpChecksum(b); got != want {
		t.Fatalf("bad UDP checksum %x want %x", got, want)
	}
}

func TestTranslateBothWays(t *testing.T) {
	n := New()
	n.Set([]proto.NATMapping{{Mapped: "240.0.0.0/8", Real: "10.0.0.0/8"}})

	in := udpPacket("100.64.0.2", "240.1.1.1", 5000, 53)
	n.Inbound(in)
	p, _ := packet.Parse(in)
	if p.Dst.String() != "10.1.1.1" || p.Src.String() != "100.64.0.2" {
		t.Fatalf("inbound: %v -> %v", p.Src, p.Dst)
	}
	checksumsOK(t, in)

	out := udpPacket("10.1.1.1", "100.64.0.2", 53, 5000)
	n.Outbound(out)
	p, _ = packet.Parse(out)
	if p.Src.String() != "240.1.1.1" {
		t.Fatalf("outbound src %v", p.Src)
	}
	checksumsOK(t, out)

	// Not in any mapping: unchanged.
	other := udpPacket("100.64.0.2", "100.64.0.3", 1, 2)
	n.Inbound(other)
	if p, _ := packet.Parse(other); p.Dst.String() != "100.64.0.3" {
		t.Fatal("unmapped packet changed")
	}
}

func TestFilterRulesAndReplies(t *testing.T) {
	f := filter.New()
	f.Set([]proto.FilterRule{{Src: []string{"100.64.0.2/32"}, Dst: []string{"240.0.0.0/8"}, Proto: "udp", Ports: []proto.PortRange{{First: 53, Last: 53}}}})

	if !f.Allow(udpPacket("100.64.0.2", "240.1.1.1", 5000, 53)) {
		t.Fatal("allowed packet dropped")
	}
	if f.Allow(udpPacket("100.64.0.2", "240.1.1.1", 5000, 54)) {
		t.Fatal("wrong port allowed")
	}
	if f.Allow(udpPacket("100.64.0.9", "240.1.1.1", 5000, 53)) {
		t.Fatal("wrong source allowed")
	}
	// A reply to a flow we opened is allowed; the same packet unsolicited is not.
	reply := udpPacket("100.64.0.5", "100.64.0.2", 8080, 40000)
	if f.Allow(reply) {
		t.Fatal("unsolicited packet allowed")
	}
	f.Track(udpPacket("100.64.0.2", "100.64.0.5", 40000, 8080))
	if !f.Allow(reply) {
		t.Fatal("reply dropped")
	}
}

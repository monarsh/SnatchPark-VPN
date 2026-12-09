// Package packet reads and rewrites IPv4 packet headers.
package packet

import (
	"encoding/binary"
	"net/netip"
)

// Protocol numbers.
const (
	ICMP = 1
	TCP  = 6
	UDP  = 17
)

// Info is the parsed header of an IPv4 packet.
type Info struct {
	Proto    uint8
	Src, Dst netip.Addr
	SrcPort  uint16 // for ICMP echo: the identifier
	DstPort  uint16 // for ICMP: type<<8 | code
	IHL      int    // header length in bytes
	Fragment bool   // a non-first fragment: no transport header
	ICMPType uint8
}

// Parse reads an IPv4 header. ok is false for anything else.
func Parse(b []byte) (Info, bool) {
	var p Info
	if len(b) < 20 || b[0]>>4 != 4 {
		return p, false
	}
	p.IHL = int(b[0]&0x0f) * 4
	if p.IHL < 20 || len(b) < p.IHL {
		return p, false
	}
	p.Proto = b[9]
	p.Src = netip.AddrFrom4([4]byte(b[12:16]))
	p.Dst = netip.AddrFrom4([4]byte(b[16:20]))
	fragOff := binary.BigEndian.Uint16(b[6:8]) & 0x1fff
	if fragOff != 0 {
		p.Fragment = true
		return p, true
	}
	t := b[p.IHL:]
	switch p.Proto {
	case TCP, UDP:
		if len(t) >= 4 {
			p.SrcPort = binary.BigEndian.Uint16(t[0:2])
			p.DstPort = binary.BigEndian.Uint16(t[2:4])
		}
	case ICMP:
		if len(t) >= 8 {
			p.ICMPType = t[0]
			p.DstPort = uint16(t[0])<<8 | uint16(t[1])
			if t[0] == 0 || t[0] == 8 { // echo reply / request
				p.SrcPort = binary.BigEndian.Uint16(t[4:6])
			}
		}
	}
	return p, true
}

// SetSrc rewrites the source address and fixes the checksums.
func SetSrc(b []byte, a netip.Addr) { setAddr(b, 12, a) }

// SetDst rewrites the destination address and fixes the checksums.
func SetDst(b []byte, a netip.Addr) { setAddr(b, 16, a) }

func setAddr(b []byte, off int, a netip.Addr) {
	ihl := int(b[0]&0x0f) * 4
	old := [4]byte(b[off : off+4])
	nw := a.As4()
	if old == nw {
		return
	}
	copy(b[off:off+4], nw[:])
	// IPv4 header checksum.
	updateChecksum(b[10:12], old[:], nw[:])
	fragOff := binary.BigEndian.Uint16(b[6:8]) & 0x1fff
	if fragOff != 0 {
		return
	}
	t := b[ihl:]
	switch b[9] {
	case TCP:
		if len(t) >= 18 {
			updateChecksum(t[16:18], old[:], nw[:])
		}
	case UDP:
		// A zero UDP checksum means "no checksum": keep it.
		if len(t) >= 8 && (t[6] != 0 || t[7] != 0) {
			updateChecksum(t[6:8], old[:], nw[:])
			if t[6] == 0 && t[7] == 0 {
				t[6], t[7] = 0xff, 0xff
			}
		}
	}
}

// updateChecksum applies RFC 1624 incremental update for a changed 4-byte field.
func updateChecksum(sum []byte, old, nw []byte) {
	c := uint32(^binary.BigEndian.Uint16(sum))
	for i := 0; i < len(old); i += 2 {
		c += uint32(^binary.BigEndian.Uint16(old[i:]) & 0xffff)
		c += uint32(binary.BigEndian.Uint16(nw[i:]))
	}
	for c>>16 != 0 {
		c = (c & 0xffff) + (c >> 16)
	}
	binary.BigEndian.PutUint16(sum, ^uint16(c))
}

// Checksum computes the Internet checksum of b (for tests and new packets).
func Checksum(b []byte, initial uint32) uint16 {
	c := initial
	for i := 0; i+1 < len(b); i += 2 {
		c += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		c += uint32(b[len(b)-1]) << 8
	}
	for c>>16 != 0 {
		c = (c & 0xffff) + (c >> 16)
	}
	return ^uint16(c)
}

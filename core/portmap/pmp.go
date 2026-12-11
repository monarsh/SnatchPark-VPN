package portmap

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"time"
)

var errUseNATPMP = errors.New("router speaks NAT-PMP, not PCP")

// pcpMap sends a PCP MAP request for UDP port (lifetime 0 removes it).
func (c *Client) pcpMap(ctx context.Context, gw netip.Addr, port uint16, nonce [12]byte, life time.Duration) (*Mapping, error) {
	dst := netip.AddrPortFrom(gw, c.pmpPort())
	local, err := localAddrFor(dst)
	if err != nil {
		return nil, err
	}
	req := make([]byte, 60)
	req[0] = 2 // version
	req[1] = 1 // MAP request
	binary.BigEndian.PutUint32(req[4:8], uint32(life/time.Second))
	l16 := netip.AddrFrom16(local.As16()).As16() // IPv4-mapped
	copy(req[8:24], l16[:])
	copy(req[24:36], nonce[:])
	req[36] = 17 // UDP
	binary.BigEndian.PutUint16(req[40:42], port)
	binary.BigEndian.PutUint16(req[42:44], port) // suggested external port
	any4 := netip.AddrFrom16(netip.IPv4Unspecified().As16()).As16()
	copy(req[44:60], any4[:])

	resp, err := exchange(ctx, dst, req, func(b []byte) bool {
		if len(b) >= 4 && b[0] == 0 {
			return true // NAT-PMP answer: "unsupported version"
		}
		return len(b) >= 60 && b[0] == 2 && b[1] == 0x81 && bytes.Equal(b[24:36], nonce[:])
	})
	if err != nil {
		return nil, err
	}
	if resp[0] == 0 {
		return nil, errUseNATPMP
	}
	if code := resp[3]; code != 0 {
		return nil, fmt.Errorf("PCP result code %d", code)
	}
	ext := netip.AddrFrom16([16]byte(resp[44:60])).Unmap()
	return &Mapping{
		Method:   "pcp",
		External: netip.AddrPortFrom(ext, be16(resp[42:44])),
		Lifetime: time.Duration(be32(resp[4:8])) * time.Second,
		Internal: port,
		gw:       gw,
		local:    local,
		nonce:    nonce,
	}, nil
}

// pmpMap asks a NAT-PMP router for its public address and a UDP mapping
// (lifetime 0 removes it).
func (c *Client) pmpMap(ctx context.Context, gw netip.Addr, port uint16, life time.Duration) (*Mapping, error) {
	dst := netip.AddrPortFrom(gw, c.pmpPort())
	var ext netip.Addr
	if life > 0 {
		resp, err := exchange(ctx, dst, []byte{0, 0}, func(b []byte) bool { return len(b) >= 12 && b[0] == 0 && b[1] == 128 })
		if err != nil {
			return nil, err
		}
		if code := be16(resp[2:4]); code != 0 {
			return nil, fmt.Errorf("NAT-PMP result code %d", code)
		}
		ext = netip.AddrFrom4([4]byte(resp[8:12]))
	}
	req := make([]byte, 12)
	req[1] = 1 // map UDP
	binary.BigEndian.PutUint16(req[4:6], port)
	if life > 0 {
		binary.BigEndian.PutUint16(req[6:8], port)
	}
	binary.BigEndian.PutUint32(req[8:12], uint32(life/time.Second))
	resp, err := exchange(ctx, dst, req, func(b []byte) bool {
		return len(b) >= 16 && b[0] == 0 && b[1] == 129 && be16(b[8:10]) == port
	})
	if err != nil {
		return nil, err
	}
	if code := be16(resp[2:4]); code != 0 {
		return nil, fmt.Errorf("NAT-PMP result code %d", code)
	}
	return &Mapping{
		Method:   "nat-pmp",
		External: netip.AddrPortFrom(ext, be16(resp[10:12])),
		Lifetime: time.Duration(be32(resp[12:16])) * time.Second,
		Internal: port,
		gw:       gw,
	}, nil
}

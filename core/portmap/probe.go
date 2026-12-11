package portmap

import (
	"context"
	"encoding/binary"
	"net/netip"
	"sync"
)

// ProbeResult says which port mapping protocols the router answers.
type ProbeResult struct {
	UPnP, PMP, PCP bool
	External       netip.Addr // router WAN address, if a protocol told it
}

// Methods lists the protocols that answered, like "UPnP, NAT-PMP".
func (r ProbeResult) Methods() []string {
	var out []string
	if r.UPnP {
		out = append(out, "UPnP")
	}
	if r.PMP {
		out = append(out, "NAT-PMP")
	}
	if r.PCP {
		out = append(out, "PCP")
	}
	return out
}

// Probe asks the router for each protocol without making a mapping.
func (c *Client) Probe(ctx context.Context) ProbeResult {
	var (
		mu  sync.Mutex
		res ProbeResult
		wg  sync.WaitGroup
	)
	setExt := func(a netip.Addr) {
		if a.IsValid() && !a.IsUnspecified() && !res.External.IsValid() {
			res.External = a
		}
	}
	for _, gw := range c.gateways() {
		dst := netip.AddrPortFrom(gw, c.pmpPort())
		wg.Add(2)
		go func() { // NAT-PMP: external address request
			defer wg.Done()
			resp, err := exchange(ctx, dst, []byte{0, 0}, func(b []byte) bool { return len(b) >= 12 && b[0] == 0 && b[1] == 128 })
			if err == nil && be16(resp[2:4]) == 0 {
				mu.Lock()
				res.PMP = true
				setExt(netip.AddrFrom4([4]byte(resp[8:12])))
				mu.Unlock()
			}
		}()
		go func() { // PCP: ANNOUNCE
			defer wg.Done()
			local, err := localAddrFor(dst)
			if err != nil {
				return
			}
			req := make([]byte, 24)
			req[0] = 2
			l16 := local.As16()
			if local.Is4() {
				l16 = netip.AddrFrom16(local.As16()).As16()
			}
			copy(req[8:24], l16[:])
			binary.BigEndian.PutUint32(req[4:8], 0)
			resp, err := exchange(ctx, dst, req, func(b []byte) bool { return len(b) >= 24 && b[0] == 2 && b[1] == 0x80 })
			if err == nil && resp[3] == 0 {
				mu.Lock()
				res.PCP = true
				mu.Unlock()
			}
		}()
	}
	wg.Add(1)
	go func() { // UPnP
		defer wg.Done()
		locs, err := c.ssdpSearch(ctx)
		if err != nil {
			return
		}
		for _, loc := range locs {
			svc, err := upnpFindService(ctx, loc)
			if err != nil {
				continue
			}
			ext, _ := c.upnpExternalIP(ctx, svc)
			mu.Lock()
			res.UPnP = true
			setExt(ext)
			mu.Unlock()
			return
		}
	}()
	wg.Wait()
	return res
}

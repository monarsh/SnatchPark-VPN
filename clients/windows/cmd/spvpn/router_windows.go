package main

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

// tunName is the Windows adapter name.
const tunName = "SnatchPark"

func init() {
	// A fixed adapter GUID: Windows keeps one network profile for it.
	tun.WintunStaticRequestedGUID = &windows.GUID{
		Data1: 0x5d9e2c4a, Data2: 0x7b31, Data3: 0x4f0e,
		Data4: [8]byte{0x9a, 0x51, 0x53, 0x50, 0x56, 0x50, 0x4e, 0x01},
	}
}

// openTUN creates the wintun adapter (wintun.dll next to spvpn.exe) and its router.
func openTUN(logf func(string, ...any)) (tun.Device, engine.Router, error) {
	dev, err := tun.CreateTUN(tunName, 1280)
	if err != nil {
		return nil, nil, fmt.Errorf("create wintun adapter (run as administrator or service; wintun.dll next to spvpn.exe): %w", err)
	}
	nt, ok := dev.(*tun.NativeTun)
	if !ok {
		dev.Close()
		return nil, nil, fmt.Errorf("unexpected TUN type %T", dev)
	}
	luid := winipcfg.LUID(nt.LUID())
	if row, err := luid.IPInterface(windows.AF_INET); err == nil {
		row.NLMTU = 1280
		row.UseAutomaticMetric = false
		row.Metric = 5
		if err := row.Set(); err != nil {
			logf("router: set MTU: %v", err)
		}
	}
	return dev, &winRouter{luid: luid, logf: logf}, nil
}

// winRouter sets the adapter address and routes with the IP Helper API.
type winRouter struct {
	luid winipcfg.LUID
	logf func(string, ...any)

	mu       sync.Mutex
	addr     netip.Prefix
	routes   string
	siteWarn bool
}

func (r *winRouter) Set(c engine.RouterConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.SiteRouter && !r.siteWarn {
		r.logf("router: this peer is a site router, but Windows peers cannot route a LAN; use Linux or OpenWrt")
		r.siteWarn = true
	}
	if c.LocalAddr != r.addr {
		if err := r.luid.SetIPAddressesForFamily(windows.AF_INET, []netip.Prefix{c.LocalAddr}); err != nil {
			return fmt.Errorf("set address %s: %w", c.LocalAddr, err)
		}
		r.addr = c.LocalAddr
		r.routes = "" // set the routes again
	}
	seen := map[netip.Prefix]bool{}
	var list []netip.Prefix
	for _, p := range append([]netip.Prefix{c.OverlayCIDR}, c.Routes...) {
		if !p.IsValid() || !p.Addr().Is4() {
			continue
		}
		p = p.Masked()
		if !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].String() < list[j].String() })
	var key []string
	rd := make([]*winipcfg.RouteData, 0, len(list))
	for _, p := range list {
		key = append(key, p.String())
		rd = append(rd, &winipcfg.RouteData{Destination: p, NextHop: netip.IPv4Unspecified(), Metric: 0})
	}
	if k := strings.Join(key, ","); k != r.routes {
		if err := r.luid.SetRoutesForFamily(windows.AF_INET, rd); err != nil {
			return fmt.Errorf("set routes: %w", err)
		}
		r.routes = k
		r.logf("router: address %s, routes %s", c.LocalAddr, k)
	}
	return nil
}

func (r *winRouter) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.luid.FlushRoutes(windows.AF_INET)
	_ = r.luid.FlushIPAddresses(windows.AF_INET)
	r.addr, r.routes = netip.Prefix{}, ""
	return nil
}

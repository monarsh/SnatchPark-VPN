// Package router sets the Linux address, routes, forwarding and NAT for the
// tunnel with the ip and nft commands.
package router

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

const nftTable = "spvpn"

// Linux implements engine.Router.
type Linux struct {
	Dev  string
	Logf func(string, ...any)

	mu     sync.Mutex
	routes map[netip.Prefix]bool
	addr   netip.Prefix
	nat    bool
}

// New returns a router for the TUN device dev.
func New(dev string, logf func(string, ...any)) *Linux {
	return &Linux{Dev: dev, Logf: logf, routes: map[netip.Prefix]bool{}}
}

func run(args ...string) error {
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Set applies the config.
func (l *Linux) Set(c engine.RouterConfig) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := run("ip", "link", "set", "dev", l.Dev, "up"); err != nil {
		return err
	}
	if l.addr != c.LocalAddr {
		if l.addr.IsValid() {
			_ = run("ip", "addr", "del", l.addr.String(), "dev", l.Dev)
		}
		if err := run("ip", "addr", "replace", c.LocalAddr.String(), "dev", l.Dev); err != nil {
			return err
		}
		l.addr = c.LocalAddr
	}
	want := map[netip.Prefix]bool{}
	if c.OverlayCIDR.IsValid() {
		want[c.OverlayCIDR] = true
	}
	for _, r := range c.Routes {
		want[r] = true
	}
	for r := range l.routes {
		if !want[r] {
			_ = run("ip", "route", "del", r.String(), "dev", l.Dev)
			delete(l.routes, r)
		}
	}
	for r := range want {
		if err := run("ip", "route", "replace", r.String(), "dev", l.Dev, "src", c.LocalAddr.Addr().String()); err != nil {
			return err
		}
		l.routes[r] = true
	}
	return l.setSiteRouter(c)
}

func (l *Linux) setSiteRouter(c engine.RouterConfig) error {
	if !c.SiteRouter {
		if l.nat {
			_ = run("nft", "delete", "table", "ip", nftTable)
			l.nat = false
		}
		return nil
	}
	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1"), 0o644); err != nil {
		l.Logf("router: enable ip_forward: %v", err)
	}
	// Loose reverse-path check: replies from the LAN come back on another interface.
	_ = os.WriteFile("/proc/sys/net/ipv4/conf/"+l.Dev+"/rp_filter", []byte("2"), 0o644)
	var b strings.Builder
	fmt.Fprintf(&b, "table ip %s {\n", nftTable)
	fmt.Fprintf(&b, " chain forward {\n  type filter hook forward priority 0; policy accept;\n  iifname %q accept\n  oifname %q ct state established,related accept\n }\n", l.Dev, l.Dev)
	if c.SNAT {
		var reals []string
		for _, p := range c.RealSubnets {
			reals = append(reals, p.String())
		}
		fmt.Fprintf(&b, " chain postrouting {\n  type nat hook postrouting priority 100; policy accept;\n")
		if len(reals) > 0 {
			fmt.Fprintf(&b, "  iifname %q ip daddr { %s } masquerade\n", l.Dev, strings.Join(reals, ", "))
		}
		fmt.Fprintf(&b, " }\n")
	}
	fmt.Fprintf(&b, "}\n")
	_ = run("nft", "delete", "table", "ip", nftTable)
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(b.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("nft: %v: %s", err, strings.TrimSpace(string(out)))
	}
	l.nat = true
	return nil
}

// Close removes what Set added. The TUN device goes away with the process.
func (l *Linux) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.nat {
		_ = run("nft", "delete", "table", "ip", nftTable)
		l.nat = false
	}
	for r := range l.routes {
		_ = run("ip", "route", "del", r.String(), "dev", l.Dev)
	}
	l.routes = map[netip.Prefix]bool{}
	return nil
}

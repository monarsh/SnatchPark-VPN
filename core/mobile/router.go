package mobile

import (
	"encoding/json"
	"fmt"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

// TunnelConfig is what the OS tunnel needs (sent as JSON to Platform.Configure).
type tunnelConfig struct {
	Address string   `json:"address"` // overlay address, for example 100.64.0.3/32
	Routes  []string `json:"routes"`  // overlay range and mapped site ranges
	MTU     int      `json:"mtu"`
}

// router applies engine.RouterConfig by asking the OS for a new tunnel
// descriptor. Mobile peers are never site routers.
type router struct {
	p    Platform
	tun  *fdTUN
	last string
}

func configJSON(c engine.RouterConfig) string {
	tc := tunnelConfig{Address: c.LocalAddr.String(), MTU: tunMTU}
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			tc.Routes = append(tc.Routes, s)
		}
	}
	if c.OverlayCIDR.IsValid() {
		add(c.OverlayCIDR.Masked().String())
	}
	for _, r := range c.Routes {
		add(r.Masked().String())
	}
	b, _ := json.Marshal(tc)
	return string(b)
}

func (r *router) Set(c engine.RouterConfig) error {
	if !c.LocalAddr.IsValid() {
		return nil
	}
	js := configJSON(c)
	if js == r.last {
		return nil
	}
	fd := r.p.Configure(js)
	if fd < 0 {
		return fmt.Errorf("the OS refused the tunnel (%s)", js)
	}
	if err := r.tun.Set(int(fd)); err != nil {
		return err
	}
	r.last = js
	return nil
}

func (r *router) Close() error { return nil }

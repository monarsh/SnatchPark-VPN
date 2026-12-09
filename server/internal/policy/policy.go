// Package policy turns access rules into a per-peer view: which peers it
// knows, which routes it installs, and which inbound packets it accepts.
// Everything is deny by default.
package policy

import (
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// Peer is a node in the network.
type Peer struct {
	ID        int64
	Name      string
	OverlayIP netip.Addr
	Tags      []string
	SiteID    int64 // >0 when the peer is a site router of this site
	Approved  bool
}

// Site is a group of local subnets, such as "System A".
type Site struct {
	ID        int64
	Name      string
	IntraSite bool // subnets of this site may talk to each other over the VPN
	SNAT      bool
}

// Subnet is a LAN behind a site router.
type Subnet struct {
	ID       int64
	SiteID   int64
	Real     netip.Prefix
	Mapped   netip.Prefix
	RouterID int64
}

// Group is a named set of peers.
type Group struct {
	ID      int64
	Name    string
	Members []int64
}

// Rule permits traffic from Src to Dst.
type Rule struct {
	ID      int64
	Src     []string
	Dst     []string
	Proto   string
	Ports   []proto.PortRange
	Enabled bool
}

// Model is a snapshot of the configuration.
type Model struct {
	Peers   []Peer
	Sites   []Site
	Subnets []Subnet
	Groups  []Group
	Rules   []Rule
}

// View is the computed result for one peer.
type View struct {
	Peers  map[int64]bool
	Routes map[netip.Prefix]bool
	Filter []proto.FilterRule
	NAT    []proto.NATMapping
	SNAT   bool
}

type owned struct {
	peer   int64
	prefix netip.Prefix
}

// ValidateSelector checks a selector string.
func ValidateSelector(s string) error {
	if s == "*" {
		return nil
	}
	kind, val, ok := strings.Cut(s, ":")
	if !ok || val == "" {
		return fmt.Errorf("bad selector %q: use *, peer:ID, group:ID, site:ID, subnet:ID or tag:NAME", s)
	}
	switch kind {
	case "peer", "group", "site", "subnet":
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			return fmt.Errorf("bad selector %q: ID must be a number", s)
		}
	case "tag":
	default:
		return fmt.Errorf("bad selector %q: unknown kind %q", s, kind)
	}
	return nil
}

type index struct {
	m       *Model
	peers   map[int64]*Peer
	subnets map[int64]*Subnet
	groups  map[int64]*Group
	sites   map[int64]*Site
}

func newIndex(m *Model) *index {
	ix := &index{m: m, peers: map[int64]*Peer{}, subnets: map[int64]*Subnet{}, groups: map[int64]*Group{}, sites: map[int64]*Site{}}
	for i := range m.Peers {
		ix.peers[m.Peers[i].ID] = &m.Peers[i]
	}
	for i := range m.Subnets {
		ix.subnets[m.Subnets[i].ID] = &m.Subnets[i]
	}
	for i := range m.Groups {
		ix.groups[m.Groups[i].ID] = &m.Groups[i]
	}
	for i := range m.Sites {
		ix.sites[m.Sites[i].ID] = &m.Sites[i]
	}
	return ix
}

func (ix *index) peerAddr(id int64) []owned {
	p := ix.peers[id]
	if p == nil || !p.Approved || !p.OverlayIP.IsValid() {
		return nil
	}
	return []owned{{p.ID, netip.PrefixFrom(p.OverlayIP, 32)}}
}

func (ix *index) subnetAddr(s *Subnet) []owned {
	if s == nil || s.RouterID == 0 {
		return nil
	}
	r := ix.peers[s.RouterID]
	if r == nil || !r.Approved || r.SiteID != s.SiteID {
		return nil
	}
	return []owned{{r.ID, s.Mapped}}
}

func (ix *index) expand(sel string) []owned {
	if sel == "*" {
		var out []owned
		for _, p := range ix.m.Peers {
			out = append(out, ix.peerAddr(p.ID)...)
		}
		for i := range ix.m.Subnets {
			out = append(out, ix.subnetAddr(&ix.m.Subnets[i])...)
		}
		return out
	}
	kind, val, _ := strings.Cut(sel, ":")
	id, _ := strconv.ParseInt(val, 10, 64)
	var out []owned
	switch kind {
	case "peer":
		out = ix.peerAddr(id)
	case "group":
		if g := ix.groups[id]; g != nil {
			for _, m := range g.Members {
				out = append(out, ix.peerAddr(m)...)
			}
		}
	case "tag":
		for _, p := range ix.m.Peers {
			for _, t := range p.Tags {
				if t == val {
					out = append(out, ix.peerAddr(p.ID)...)
					break
				}
			}
		}
	case "subnet":
		out = ix.subnetAddr(ix.subnets[id])
	case "site":
		for _, p := range ix.m.Peers {
			if p.SiteID == id {
				out = append(out, ix.peerAddr(p.ID)...)
			}
		}
		for i := range ix.m.Subnets {
			if ix.m.Subnets[i].SiteID == id {
				out = append(out, ix.subnetAddr(&ix.m.Subnets[i])...)
			}
		}
	}
	return out
}

// Compute returns the view of every peer.
func Compute(m *Model) map[int64]*View {
	ix := newIndex(m)
	views := map[int64]*View{}
	get := func(id int64) *View {
		v := views[id]
		if v == nil {
			v = &View{Peers: map[int64]bool{}, Routes: map[netip.Prefix]bool{}}
			views[id] = v
		}
		return v
	}
	for _, p := range m.Peers {
		if p.Approved {
			get(p.ID)
		}
	}

	rules := make([]Rule, 0, len(m.Rules)+len(m.Sites))
	for _, r := range m.Rules {
		if r.Enabled {
			rules = append(rules, r)
		}
	}
	for _, s := range m.Sites {
		if s.IntraSite {
			sel := fmt.Sprintf("site:%d", s.ID)
			rules = append(rules, Rule{Src: []string{sel}, Dst: []string{sel}, Proto: "any", Enabled: true})
		}
	}

	for _, r := range rules {
		var src, dst []owned
		for _, s := range r.Src {
			src = append(src, ix.expand(s)...)
		}
		for _, d := range r.Dst {
			dst = append(dst, ix.expand(d)...)
		}
		if len(src) == 0 || len(dst) == 0 {
			continue
		}
		srcPrefixes := uniqPrefixes(src)
		byOwner := map[int64][]netip.Prefix{}
		for _, d := range dst {
			byOwner[d.peer] = append(byOwner[d.peer], d.prefix)
		}
		protoName := r.Proto
		if protoName == "" {
			protoName = "any"
		}
		for owner, prefixes := range byOwner {
			prefixes = dedup(prefixes)
			v := get(owner)
			v.Filter = append(v.Filter, proto.FilterRule{
				Src: strs(srcPrefixes), Dst: strs(prefixes), Proto: protoName, Ports: r.Ports,
			})
			for _, s := range src {
				if s.peer == owner {
					continue
				}
				q := get(s.peer)
				q.Peers[owner] = true
				v.Peers[s.peer] = true
				for _, p := range prefixes {
					if p.Bits() < 32 { // mapped subnet
						q.Routes[p] = true
					}
				}
				if s.prefix.Bits() < 32 { // replies to a mapped source
					v.Routes[s.prefix] = true
				}
			}
		}
	}

	// Site routers translate their own subnets.
	for _, s := range m.Subnets {
		if len(ix.subnetAddr(&s)) == 0 {
			continue
		}
		v := get(s.RouterID)
		v.NAT = append(v.NAT, proto.NATMapping{Mapped: s.Mapped.String(), Real: s.Real.String()})
		if site := ix.sites[s.SiteID]; site != nil && site.SNAT {
			v.SNAT = true
		}
	}
	for _, v := range views {
		sort.Slice(v.NAT, func(i, j int) bool { return v.NAT[i].Mapped < v.NAT[j].Mapped })
	}
	return views
}

// AllowedIPs returns the addresses a peer owns: its overlay IP and the mapped
// ranges it routes.
func AllowedIPs(m *Model, peerID int64) []string {
	ix := newIndex(m)
	var out []string
	for _, o := range ix.peerAddr(peerID) {
		out = append(out, o.prefix.String())
	}
	for i := range m.Subnets {
		for _, o := range ix.subnetAddr(&m.Subnets[i]) {
			if o.peer == peerID {
				out = append(out, o.prefix.String())
			}
		}
	}
	return out
}

// Allowed reports whether a packet from src to dst (proto, port) is permitted
// by any rule in the filter. Used by the server-side reachability check.
func Allowed(filter []proto.FilterRule, src, dst netip.Addr, protoName string, port uint16) bool {
	for _, r := range filter {
		if r.Proto != "any" && protoName != "any" && r.Proto != protoName {
			continue
		}
		if !containsAny(r.Src, src) || !containsAny(r.Dst, dst) {
			continue
		}
		if len(r.Ports) > 0 && protoName != "icmp" {
			ok := false
			for _, pr := range r.Ports {
				if port >= pr.First && port <= pr.Last {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		return true
	}
	return false
}

func containsAny(list []string, a netip.Addr) bool {
	for _, s := range list {
		if p, err := netip.ParsePrefix(s); err == nil && p.Contains(a) {
			return true
		}
	}
	return false
}

func uniqPrefixes(o []owned) []netip.Prefix {
	var out []netip.Prefix
	for _, x := range o {
		out = append(out, x.prefix)
	}
	return dedup(out)
}

func dedup(in []netip.Prefix) []netip.Prefix {
	seen := map[netip.Prefix]bool{}
	var out []netip.Prefix
	for _, p := range in {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func strs(in []netip.Prefix) []string {
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = p.String()
	}
	return out
}

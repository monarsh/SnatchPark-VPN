package policy

import (
	"net/netip"
	"testing"
)

// Two sites with the same real LAN (10.0.0.0/8), each with a unique mapped range.
func abModel() *Model {
	return &Model{
		Peers: []Peer{
			{ID: 1, Name: "admin-laptop", OverlayIP: netip.MustParseAddr("100.64.0.2"), Approved: true},
			{ID: 2, Name: "phone", OverlayIP: netip.MustParseAddr("100.64.0.3"), Approved: true, Tags: []string{"field"}},
			{ID: 3, Name: "router-a", OverlayIP: netip.MustParseAddr("100.64.0.4"), Approved: true, SiteID: 10},
			{ID: 4, Name: "router-b", OverlayIP: netip.MustParseAddr("100.64.0.5"), Approved: true, SiteID: 20},
			{ID: 5, Name: "router-a2", OverlayIP: netip.MustParseAddr("100.64.0.6"), Approved: true, SiteID: 10},
			{ID: 6, Name: "stranger", OverlayIP: netip.MustParseAddr("100.64.0.7"), Approved: true},
			{ID: 7, Name: "unapproved", OverlayIP: netip.MustParseAddr("100.64.0.8"), Approved: false},
		},
		Sites: []Site{
			{ID: 10, Name: "System A", IntraSite: true, SNAT: true},
			{ID: 20, Name: "System B", IntraSite: true, SNAT: true},
		},
		Subnets: []Subnet{
			{ID: 100, SiteID: 10, Real: netip.MustParsePrefix("10.0.0.0/8"), Mapped: netip.MustParsePrefix("240.0.0.0/8"), RouterID: 3},
			{ID: 101, SiteID: 10, Real: netip.MustParsePrefix("192.168.1.0/24"), Mapped: netip.MustParsePrefix("100.96.0.0/24"), RouterID: 5},
			{ID: 200, SiteID: 20, Real: netip.MustParsePrefix("10.0.0.0/8"), Mapped: netip.MustParsePrefix("241.0.0.0/8"), RouterID: 4},
		},
		Groups: []Group{{ID: 1, Name: "admins", Members: []int64{1}}},
		Rules: []Rule{
			{ID: 1, Src: []string{"group:1", "tag:field"}, Dst: []string{"site:10", "site:20"}, Proto: "any", Enabled: true},
			{ID: 2, Src: []string{"peer:2"}, Dst: []string{"peer:1"}, Proto: "any", Enabled: true},
			{ID: 3, Src: []string{"peer:6"}, Dst: []string{"site:20"}, Proto: "any", Enabled: false},
		},
	}
}

func allowed(views map[int64]*View, owner int64, src, dst string) bool {
	v := views[owner]
	if v == nil {
		return false
	}
	return Allowed(v.Filter, netip.MustParseAddr(src), netip.MustParseAddr(dst), "tcp", 22)
}

func TestSystemAandBIsolation(t *testing.T) {
	v := Compute(abModel())

	// Admin and field peer reach both sites (host 10.1.1.1 in each).
	cases := []struct {
		name     string
		owner    int64
		src, dst string
		want     bool
	}{
		{"admin to A host", 3, "100.64.0.2", "240.1.1.1", true},
		{"admin to B host", 4, "100.64.0.2", "241.1.1.1", true},
		{"phone to A host", 3, "100.64.0.3", "240.1.1.1", true},
		{"phone to B host", 4, "100.64.0.3", "241.1.1.1", true},
		{"A host to B host", 4, "240.1.1.1", "241.1.1.1", false},
		{"B host to A host", 3, "241.1.1.1", "240.1.1.1", false},
		{"A router to B host", 4, "100.64.0.4", "241.1.1.1", false},
		{"A subnet 1 to A subnet 2", 5, "240.1.1.1", "100.96.0.9", true},
		{"A subnet 2 to A subnet 1", 3, "100.96.0.9", "240.1.1.1", true},
		{"stranger to A (no rule)", 3, "100.64.0.7", "240.1.1.1", false},
		{"stranger to B (disabled rule)", 4, "100.64.0.7", "241.1.1.1", false},
		{"phone to admin", 1, "100.64.0.3", "100.64.0.2", true},
		{"admin to phone (one way)", 2, "100.64.0.2", "100.64.0.3", false},
		{"unapproved to A", 3, "100.64.0.8", "240.1.1.1", false},
	}
	for _, c := range cases {
		if got := allowed(v, c.owner, c.src, c.dst); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	// Router A must not know router B, and has no route to B's mapped range.
	if v[3].Peers[4] {
		t.Error("router A knows router B")
	}
	if v[3].Routes[netip.MustParsePrefix("241.0.0.0/8")] {
		t.Error("router A has a route to System B")
	}
	if v[4].Peers[3] || v[4].Peers[5] {
		t.Error("router B knows a System A router")
	}
	// Admin routes to both mapped ranges.
	for _, p := range []string{"240.0.0.0/8", "241.0.0.0/8", "100.96.0.0/24"} {
		if !v[1].Routes[netip.MustParsePrefix(p)] {
			t.Errorf("admin has no route to %s", p)
		}
	}
	// Stranger has no peers at all.
	if len(v[6].Peers) != 0 {
		t.Errorf("stranger has peers: %v", v[6].Peers)
	}
	// Router A translates only its own subnet.
	if len(v[3].NAT) != 1 || v[3].NAT[0].Real != "10.0.0.0/8" || v[3].NAT[0].Mapped != "240.0.0.0/8" {
		t.Errorf("router A NAT = %+v", v[3].NAT)
	}
	if !v[3].SNAT {
		t.Error("router A SNAT off")
	}
	// Routers reply to admin through the overlay; router A routes the second A subnet.
	if !v[3].Routes[netip.MustParsePrefix("100.96.0.0/24")] {
		t.Error("router A has no route to the second A subnet")
	}
}

func TestAllowedIPs(t *testing.T) {
	m := abModel()
	got := AllowedIPs(m, 3)
	if len(got) != 2 || got[0] != "100.64.0.4/32" || got[1] != "240.0.0.0/8" {
		t.Errorf("AllowedIPs(router A) = %v", got)
	}
	if got := AllowedIPs(m, 7); len(got) != 0 {
		t.Errorf("unapproved peer has allowed IPs %v", got)
	}
}

func TestValidateSelector(t *testing.T) {
	for _, s := range []string{"*", "peer:1", "group:2", "site:3", "subnet:4", "tag:x"} {
		if err := ValidateSelector(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	for _, s := range []string{"", "peer:", "peer:x", "foo:1", "site"} {
		if ValidateSelector(s) == nil {
			t.Errorf("%s accepted", s)
		}
	}
}

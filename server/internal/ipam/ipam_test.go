package ipam

import (
	"net/netip"
	"testing"
)

func TestAllocMapped(t *testing.T) {
	pools := []netip.Prefix{netip.MustParsePrefix("100.96.0.0/11"), netip.MustParsePrefix("240.0.0.0/4")}
	real := netip.MustParsePrefix("10.0.0.0/8")
	a, err := AllocMapped(real, pools, nil)
	if err != nil || a.String() != "240.0.0.0/8" {
		t.Fatalf("first /8 = %v %v", a, err)
	}
	b, err := AllocMapped(real, pools, []netip.Prefix{a})
	if err != nil || b.String() != "241.0.0.0/8" {
		t.Fatalf("second /8 = %v %v", b, err)
	}
	c, err := AllocMapped(netip.MustParsePrefix("192.168.1.0/24"), pools, []netip.Prefix{a, b})
	if err != nil || c.String() != "100.96.0.0/24" {
		t.Fatalf("/24 = %v %v", c, err)
	}
	if _, err := AllocMapped(netip.MustParsePrefix("0.0.0.0/2"), pools, nil); err == nil {
		t.Fatal("/2 allocated")
	}
}

func TestValidateMapped(t *testing.T) {
	used := []netip.Prefix{netip.MustParsePrefix("240.0.0.0/8")}
	real := netip.MustParsePrefix("10.0.0.0/8")
	if err := ValidateMapped(real, netip.MustParsePrefix("241.0.0.0/8"), used); err != nil {
		t.Fatal(err)
	}
	if ValidateMapped(real, netip.MustParsePrefix("240.0.0.0/8"), used) == nil {
		t.Fatal("overlap accepted")
	}
	if ValidateMapped(real, netip.MustParsePrefix("242.0.0.0/9"), used) == nil {
		t.Fatal("size mismatch accepted")
	}
}

func TestAllocOverlay(t *testing.T) {
	cidr := netip.MustParsePrefix("100.64.0.0/30")
	a, err := AllocOverlay(cidr, nil)
	if err != nil || a.String() != "100.64.0.2" {
		t.Fatalf("got %v %v", a, err)
	}
	if _, err := AllocOverlay(cidr, map[netip.Addr]bool{a: true}); err == nil {
		t.Fatal("full range allocated")
	}
}

func TestTranslate(t *testing.T) {
	got := Translate(netip.MustParseAddr("10.1.2.3"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("240.0.0.0/8"))
	if got.String() != "240.1.2.3" {
		t.Fatal(got)
	}
	got = Translate(netip.MustParseAddr("192.168.1.77"), netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("100.96.4.0/24"))
	if got.String() != "100.96.4.77" {
		t.Fatal(got)
	}
}

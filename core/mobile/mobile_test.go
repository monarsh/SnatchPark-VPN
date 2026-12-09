package mobile

import (
	"encoding/json"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

// pair returns two connected datagram sockets: one plays the OS tunnel fd.
func pair(t *testing.T) (int, int) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fds[0], fds[1]
}

func TestFDTUNReadWriteAndSwap(t *testing.T) {
	tn := newFDTUN(0)
	got := make(chan string, 4)
	go func() {
		buf := [][]byte{make([]byte, 2000)}
		sizes := []int{0}
		for {
			n, err := tn.Read(buf, sizes, 16)
			if err != nil {
				close(got)
				return
			}
			if n == 1 {
				got <- string(buf[0][16 : 16+sizes[0]])
			}
		}
	}()

	// Read waits for the first descriptor.
	time.Sleep(50 * time.Millisecond)
	a, osA := pair(t)
	if err := tn.Set(a); err != nil {
		t.Fatal(err)
	}
	if ev := <-tn.Events(); ev != 1 { // tun.EventUp
		t.Fatalf("event %v", ev)
	}
	unix.Write(osA, []byte("one"))
	expect(t, got, "one")

	// Write goes to the OS side.
	pkt := append(make([]byte, 16), []byte("out")...)
	if n, err := tn.Write([][]byte{pkt}, 16); n != 1 || err != nil {
		t.Fatalf("write %d %v", n, err)
	}
	b := make([]byte, 100)
	n, _ := unix.Read(osA, b)
	if string(b[:n]) != "out" {
		t.Fatalf("os got %q", b[:n])
	}

	// Swap while Read waits on the old descriptor.
	c, osC := pair(t)
	if err := tn.Set(c); err != nil {
		t.Fatal(err)
	}
	unix.Write(osC, []byte("two"))
	expect(t, got, "two")

	tn.Close()
	select {
	case _, ok := <-got:
		if ok {
			t.Fatal("read after close")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Read did not return after Close")
	}
}

func expect(t *testing.T, ch chan string, want string) {
	t.Helper()
	select {
	case s := <-ch:
		if s != want {
			t.Fatalf("got %q, want %q", s, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout waiting for %q", want)
	}
}

func TestConfigJSON(t *testing.T) {
	js := configJSON(engine.RouterConfig{
		LocalAddr:   netip.MustParsePrefix("100.64.0.3/32"),
		OverlayCIDR: netip.MustParsePrefix("100.64.0.0/16"),
		Routes:      []netip.Prefix{netip.MustParsePrefix("100.96.0.0/24"), netip.MustParsePrefix("100.64.0.0/16")},
	})
	var c tunnelConfig
	if err := json.Unmarshal([]byte(js), &c); err != nil {
		t.Fatal(err)
	}
	if c.Address != "100.64.0.3/32" || c.MTU != 1280 || len(c.Routes) != 2 ||
		c.Routes[0] != "100.64.0.0/16" || c.Routes[1] != "100.96.0.0/24" {
		t.Fatalf("bad config %s", js)
	}
}

type fakePlatform struct{ fds []int }

func (f *fakePlatform) Protect(int32) bool { return true }
func (f *fakePlatform) Log(string)         {}
func (f *fakePlatform) Configure(string) int32 {
	fds, _ := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	a, b := fds[0], fds[1]
	f.fds = append(f.fds, b)
	return int32(a)
}

func TestRouterAsksOnlyOnChange(t *testing.T) {
	p := &fakePlatform{}
	r := &router{p: p, tun: newFDTUN(0)}
	c := engine.RouterConfig{LocalAddr: netip.MustParsePrefix("100.64.0.3/32"), OverlayCIDR: netip.MustParsePrefix("100.64.0.0/16")}
	for i := 0; i < 3; i++ {
		if err := r.Set(c); err != nil {
			t.Fatal(err)
		}
	}
	c.Routes = []netip.Prefix{netip.MustParsePrefix("100.96.0.0/24")}
	if err := r.Set(c); err != nil {
		t.Fatal(err)
	}
	if len(p.fds) != 2 {
		t.Fatalf("Configure called %d times, want 2", len(p.fds))
	}
	r.tun.Close()
}

func TestStatusWhenStopped(t *testing.T) {
	var s map[string]any
	if err := json.Unmarshal([]byte(Status()), &s); err != nil || s["running"] != false {
		t.Fatalf("status %v %v", s, err)
	}
	if IsEnrolled(t.TempDir()) {
		t.Fatal("empty dir enrolled")
	}
}

func TestUTUNHeader(t *testing.T) {
	tn := newFDTUN(4)
	defer tn.Close()
	a, osA := pair(t)
	if err := tn.Set(a); err != nil {
		t.Fatal(err)
	}
	<-tn.Events()

	// From the OS: the 4-byte family header is removed.
	unix.Write(osA, append([]byte{0, 0, 0, afInet}, 0x45, 1, 2))
	buf := [][]byte{make([]byte, 100)}
	sizes := []int{0}
	if n, err := tn.Read(buf, sizes, 16); n != 1 || err != nil {
		t.Fatalf("read %d %v", n, err)
	}
	if got := buf[0][16 : 16+sizes[0]]; string(got) != "\x45\x01\x02" {
		t.Fatalf("read %x", got)
	}

	// To the OS: the header is added, with the family from the IP version.
	for _, c := range []struct {
		first byte
		af    byte
	}{{0x45, afInet}, {0x60, afInet6}} {
		pkt := append(make([]byte, 16), c.first, 9)
		if n, err := tn.Write([][]byte{pkt}, 16); n != 1 || err != nil {
			t.Fatalf("write %d %v", n, err)
		}
		b := make([]byte, 100)
		n, _ := unix.Read(osA, b)
		if want := []byte{0, 0, 0, c.af, c.first, 9}; string(b[:n]) != string(want) {
			t.Fatalf("os got %x, want %x", b[:n], want)
		}
	}
}

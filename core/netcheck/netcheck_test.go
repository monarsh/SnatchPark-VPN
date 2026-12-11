package netcheck

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pion/stun/v3"
)

// fakeSTUN answers binding requests on ip. It reports the sender's address,
// with addPort added to the port (a hard NAT shows another port to each
// server).
func fakeSTUN(t *testing.T, ip string, addPort int) string {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip)})
	if err != nil {
		t.Skipf("cannot listen on %s: %v", ip, err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, src, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			var req stun.Message
			req.Raw = append([]byte(nil), buf[:n]...)
			if req.Decode() != nil {
				continue
			}
			resp, _ := stun.Build(stun.NewTransactionIDSetter(req.TransactionID), stun.BindingSuccess,
				&stun.XORMappedAddress{IP: src.IP, Port: src.Port + addPort})
			_, _ = conn.WriteToUDP(resp.Raw, src)
		}
	}()
	return conn.LocalAddr().String()
}

func run(t *testing.T, servers ...string) Report {
	t.Helper()
	return Run(context.Background(), Config{ServerSTUN: servers, NoPublicSTUN: true, NoPortMap: true, Timeout: 3 * time.Second})
}

func TestEasyNAT(t *testing.T) {
	r := run(t, fakeSTUN(t, "127.0.0.1", 0), fakeSTUN(t, "127.0.0.2", 0))
	if !r.UDP || r.IPv4 == "" {
		t.Fatalf("no UDP result: %+v", r)
	}
	if r.MappingVariesByDestIP == nil || *r.MappingVariesByDestIP {
		t.Fatalf("want one port for all destinations: %+v", r)
	}
	if !strings.HasPrefix(r.NAT, "easy") && !strings.HasPrefix(r.NAT, "none") {
		t.Fatalf("verdict %q", r.NAT)
	}
}

func TestHardNAT(t *testing.T) {
	r := run(t, fakeSTUN(t, "127.0.0.1", 0), fakeSTUN(t, "127.0.0.2", 7))
	if r.MappingVariesByDestIP == nil || !*r.MappingVariesByDestIP {
		t.Fatalf("want a port per destination: %+v", r)
	}
	if !strings.HasPrefix(r.NAT, "hard") && !strings.HasPrefix(r.NAT, "none") {
		t.Fatalf("verdict %q", r.NAT)
	}
	txt := r.Text()
	for _, want := range []string{"* UDP: true", "* MappingVariesByDestIP: true", "* STUN latency:", "(SnatchPark server)"} {
		if !strings.Contains(txt, want) {
			t.Errorf("text has no %q:\n%s", want, txt)
		}
	}
}

func TestNoAnswer(t *testing.T) {
	r := run(t, "127.0.0.1:9")
	if r.UDP || r.NAT != "UDP blocked" || len(r.Advice) == 0 {
		t.Fatalf("report %+v", r)
	}
	if r.STUN[0].Error == "" {
		t.Fatal("no error for the dead server")
	}
}

package portmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

var loopback = netip.MustParseAddr("127.0.0.1")

// fakePMP answers like a router on 127.0.0.1. pcp=false answers PCP with
// "unsupported version", like a NAT-PMP-only router.
type fakePMP struct {
	pcp  bool
	ext  [4]byte
	conn *net.UDPConn
	mu   sync.Mutex
	maps map[uint16]uint32 // internal port -> lifetime
}

func startPMP(t *testing.T, pcp bool, ext string) *fakePMP {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakePMP{pcp: pcp, ext: netip.MustParseAddr(ext).As4(), conn: conn, maps: map[uint16]uint32{}}
	t.Cleanup(func() { conn.Close() })
	go f.serve()
	return f
}

func (f *fakePMP) port() uint16 { return uint16(f.conn.LocalAddr().(*net.UDPAddr).Port) }

func (f *fakePMP) serve() {
	buf := make([]byte, 1500)
	for {
		n, src, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		b := buf[:n]
		var out []byte
		switch {
		case b[0] == 2 && !f.pcp:
			out = []byte{0, 128 + b[1], 0, 1, 0, 0, 0, 0} // NAT-PMP: unsupported version
		case b[0] == 2 && n >= 60:
			out = make([]byte, 60)
			copy(out, b[:60])
			out[1] = 0x81
			out[3] = 0
			life := binary.BigEndian.Uint32(b[4:8])
			in := binary.BigEndian.Uint16(b[40:42])
			binary.BigEndian.PutUint16(out[42:44], in)
			e := netip.AddrFrom4(f.ext).As16()
			copy(out[44:60], e[:])
			f.set(in, life)
		case b[0] == 0 && b[1] == 0:
			out = make([]byte, 12)
			out[1] = 128
			copy(out[8:12], f.ext[:])
		case b[0] == 0 && b[1] == 1 && n >= 12:
			in := binary.BigEndian.Uint16(b[4:6])
			life := binary.BigEndian.Uint32(b[8:12])
			out = make([]byte, 16)
			out[1] = 129
			binary.BigEndian.PutUint16(out[8:10], in)
			binary.BigEndian.PutUint16(out[10:12], in)
			binary.BigEndian.PutUint32(out[12:16], life)
			f.set(in, life)
		}
		if out != nil {
			_, _ = f.conn.WriteToUDP(out, src)
		}
	}
}

func (f *fakePMP) set(port uint16, life uint32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if life == 0 {
		delete(f.maps, port)
	} else {
		f.maps[port] = life
	}
}

func (f *fakePMP) has(port uint16) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.maps[port]
	return ok
}

func TestPCP(t *testing.T) {
	f := startPMP(t, true, "198.51.100.7")
	c := &Client{Gateway: loopback, PMPPort: f.port(), SSDPAddr: "127.0.0.1:9"}
	m, err := c.Map(context.Background(), 41641, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "pcp" || m.External.String() != "198.51.100.7:41641" || m.Lifetime != pmpLifetime {
		t.Fatalf("mapping %+v", m)
	}
	m2, err := c.Map(context.Background(), 41641, m) // renew with the same nonce
	if err != nil || m2.nonce != m.nonce {
		t.Fatalf("renew: %v %+v", err, m2)
	}
	c.Unmap(context.Background(), m2)
	if f.has(41641) {
		t.Fatal("PCP mapping not removed")
	}
}

func TestNATPMPFallback(t *testing.T) {
	f := startPMP(t, false, "198.51.100.8")
	c := &Client{Gateway: loopback, PMPPort: f.port(), SSDPAddr: "127.0.0.1:9"}
	m, err := c.Map(context.Background(), 41641, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "nat-pmp" || m.External.String() != "198.51.100.8:41641" {
		t.Fatalf("mapping %+v", m)
	}
	c.Unmap(context.Background(), m)
	if f.has(41641) {
		t.Fatal("NAT-PMP mapping not removed")
	}
}

func TestDoubleNATRefused(t *testing.T) {
	f := startPMP(t, false, "100.70.1.2") // router behind the ISP's CGNAT
	c := &Client{Gateway: loopback, PMPPort: f.port(), SSDPAddr: "127.0.0.1:9"}
	_, err := c.Map(context.Background(), 41641, nil)
	if err == nil || !strings.Contains(err.Error(), "not public") {
		t.Fatalf("want a 'not public' error, got %v", err)
	}
}

// fakeIGD is a UPnP Internet Gateway Device: SSDP on UDP, description and
// SOAP control over HTTP.
type fakeIGD struct {
	ssdp  *net.UDPConn
	http  *httptest.Server
	mu    sync.Mutex
	maps  map[string]string // external port -> internal client:port
	perm  bool              // only permanent leases (error 725)
	taken string            // external port in use (error 718)
}

func startIGD(t *testing.T) *fakeIGD {
	t.Helper()
	g := &fakeIGD{maps: map[string]string{}}
	g.http = httptest.NewServer(http.HandlerFunc(g.handle))
	t.Cleanup(g.http.Close)
	var err error
	g.ssdp, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.ssdp.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, src, err := g.ssdp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if strings.HasPrefix(string(buf[:n]), "M-SEARCH") {
				resp := "HTTP/1.1 200 OK\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n" +
					"Location: " + g.http.URL + "/desc.xml\r\n\r\n"
				_, _ = g.ssdp.WriteToUDP([]byte(resp), src)
			}
		}
	}()
	return g
}

func (g *fakeIGD) ssdpPort() uint16 { return uint16(g.ssdp.LocalAddr().(*net.UDPAddr).Port) }

const igdDesc = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><device>
 <deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
 <deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
  <deviceList><device><deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType>
   <serviceList>
    <service><serviceType>urn:schemas-upnp-org:service:WANPPPConnection:1</serviceType><controlURL>/ppp</controlURL></service>
    <service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl/IPConn</controlURL></service>
   </serviceList>
  </device></deviceList>
 </device></deviceList>
</device></root>`

func (g *fakeIGD) handle(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		fmt.Fprint(w, igdDesc)
		return
	}
	if r.URL.Path != "/ctl/IPConn" {
		http.NotFound(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	v := xmlLeaves(body)
	action := r.Header.Get("SOAPAction")
	fail := func(code int) {
		w.WriteHeader(500)
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>%d</errorCode><errorDescription>x</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code)
	}
	ok := func(inner string) {
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>%s</s:Body></s:Envelope>`, inner)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case strings.HasSuffix(action, `#GetExternalIPAddress"`):
		ok(`<u:GetExternalIPAddressResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"><NewExternalIPAddress>198.51.100.9</NewExternalIPAddress></u:GetExternalIPAddressResponse>`)
	case strings.HasSuffix(action, `#AddPortMapping"`):
		if g.perm && v["NewLeaseDuration"] != "0" {
			fail(725)
			return
		}
		if v["NewExternalPort"] == g.taken {
			fail(718)
			return
		}
		g.maps[v["NewExternalPort"]] = v["NewInternalClient"] + ":" + v["NewInternalPort"]
		ok(`<u:AddPortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>`)
	case strings.HasSuffix(action, `#DeletePortMapping"`):
		delete(g.maps, v["NewExternalPort"])
		ok(`<u:DeletePortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>`)
	default:
		fail(401)
	}
}

func TestUPnP(t *testing.T) {
	g := startIGD(t)
	g.perm = true     // the client must retry with lease 0
	g.taken = "41641" // and pick another external port
	c := &Client{Gateway: loopback, PMPPort: 9, SSDPAddr: "127.0.0.1:9", SSDPPort: g.ssdpPort()}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m, err := c.Map(ctx, 41641, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "upnp" || m.External.Addr().String() != "198.51.100.9" || m.External.Port() == 41641 {
		t.Fatalf("mapping %+v", m)
	}
	ext := fmt.Sprint(m.External.Port())
	g.mu.Lock()
	got := g.maps[ext]
	g.mu.Unlock()
	if got != "127.0.0.1:41641" {
		t.Fatalf("router maps %s to %q", ext, got)
	}
	c.Unmap(context.Background(), m)
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.maps) != 0 {
		t.Fatalf("UPnP mapping not removed: %v", g.maps)
	}
}

func TestNothingAnswers(t *testing.T) {
	c := &Client{Gateway: loopback, PMPPort: 9, SSDPAddr: "127.0.0.1:9", SSDPPort: 9}
	start := time.Now()
	if _, err := c.Map(context.Background(), 41641, nil); err == nil {
		t.Fatal("mapping without a router")
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Fatalf("giving up took %v", d)
	}
}

func TestParseProcRoute(t *testing.T) {
	in := "Iface\tDestination\tGateway \tFlags\n" +
		"eth0\t00000000\t0110A8C0\t0003\n" + // default via 192.168.16.1
		"eth0\t0010A8C0\t00000000\t0001\n"
	got := parseProcRoute(strings.NewReader(in))
	if len(got) != 1 || got[0].String() != "192.168.16.1" {
		t.Fatalf("got %v", got)
	}
}

func TestPublic(t *testing.T) {
	for s, want := range map[string]bool{
		"180.74.36.146": true, "192.168.1.1": false, "100.64.0.1": false, "10.0.0.1": false, "127.0.0.1": false,
	} {
		if Public(netip.MustParseAddr(s)) != want {
			t.Errorf("Public(%s) != %v", s, want)
		}
	}
}

func TestProbe(t *testing.T) {
	pmp := startPMP(t, false, "198.51.100.8")
	g := startIGD(t)
	c := &Client{Gateway: loopback, PMPPort: pmp.port(), SSDPAddr: "127.0.0.1:9", SSDPPort: g.ssdpPort()}
	r := c.Probe(context.Background())
	if !r.UPnP || !r.PMP || r.PCP {
		t.Fatalf("probe %+v", r)
	}
	if got := strings.Join(r.Methods(), ", "); got != "UPnP, NAT-PMP" {
		t.Fatalf("methods %q", got)
	}
	if !r.External.IsValid() {
		t.Fatal("no external address")
	}
	if len(pmp.maps) != 0 {
		t.Fatal("probe made a mapping")
	}
}

// Command pmpd is a NAT-PMP router for the e2e test. It answers on the LAN
// address, and for each UDP mapping it adds an nft DNAT rule from the WAN port
// to the client. PCP requests get "unsupported version", so clients fall back
// to NAT-PMP, like with many home routers.
//
//	pmpd -listen 192.168.4.1:5351 -ext 203.0.113.14
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os/exec"
)

func main() {
	listen := flag.String("listen", "", "LAN address:port")
	extS := flag.String("ext", "", "public (WAN) address")
	flag.Parse()
	ext := netip.MustParseAddr(*extS).As4()
	if out, err := exec.Command("nft", "add table ip pmp; add chain ip pmp pre { type nat hook prerouting priority -100; }").CombinedOutput(); err != nil {
		log.Fatalf("nft: %v %s", err, out)
	}
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(*listen)))
	if err != nil {
		log.Fatal(err)
	}
	done := map[string]bool{}
	buf := make([]byte, 1500)
	for {
		n, src, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			log.Fatal(err)
		}
		b := buf[:n]
		var out []byte
		switch {
		case n >= 2 && b[0] != 0:
			out = []byte{0, 128 + b[1], 0, 1, 0, 0, 0, 0} // unsupported version
		case n >= 2 && b[1] == 0:
			out = make([]byte, 12)
			out[1] = 128
			copy(out[8:], ext[:])
		case n >= 12 && b[1] == 1:
			in := binary.BigEndian.Uint16(b[4:6])
			life := binary.BigEndian.Uint32(b[8:12])
			rule := fmt.Sprintf(`add rule ip pmp pre iifname "wan" udp dport %d dnat to %s:%d`, in, src.Addr(), in)
			if life > 0 && !done[rule] {
				if o, err := exec.Command("nft", rule).CombinedOutput(); err != nil {
					log.Printf("nft: %v %s", err, o)
					continue
				}
				done[rule] = true
				log.Printf("mapped UDP %d -> %s:%d", in, src.Addr(), in)
			}
			out = make([]byte, 16)
			out[1] = 129
			binary.BigEndian.PutUint16(out[8:], in)
			binary.BigEndian.PutUint16(out[10:], in)
			binary.BigEndian.PutUint32(out[12:], life)
		}
		if out != nil {
			_, _ = conn.WriteToUDPAddrPort(out, src)
		}
	}
}

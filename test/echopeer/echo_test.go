package main

import "testing"

func TestEchoReply(t *testing.T) {
	// IPv4 ICMP echo request 10.0.0.1 -> 10.0.0.2, id 1, seq 1, data "hi".
	req := []byte{
		0x45, 0, 0, 30, 0, 0, 0, 0, 64, 1, 0, 0, 10, 0, 0, 1, 10, 0, 0, 2,
		8, 0, 0, 0, 0, 1, 0, 1, 'h', 'i',
	}
	icmp := req[20:]
	cs := checksum(icmp)
	icmp[2], icmp[3] = byte(cs>>8), byte(cs)
	r := echoReply(req)
	if r == nil {
		t.Fatal("no reply")
	}
	if r[20] != 0 || string(r[12:16]) != "\x0a\x00\x00\x02" || string(r[16:20]) != "\x0a\x00\x00\x01" {
		t.Fatalf("reply %x", r)
	}
	if checksum(r[20:]) != 0 {
		t.Fatal("bad ICMP checksum")
	}
	if echoReply(r) != nil {
		t.Fatal("a reply must not get a reply")
	}
}

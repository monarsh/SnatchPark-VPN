// Command echopeer is a test peer without an OS tunnel. Its in-memory TUN
// answers ICMP echo requests (ping), so another peer can test its own
// tunnel on a host that cannot run two OS tunnels (macOS CI runner).
package main

import (
	"context"
	"encoding/binary"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

func main() {
	state := flag.String("state", "/tmp/echopeer.json", "state file")
	server := flag.String("server", "", "server URL")
	key := flag.String("authkey", "", "auth key")
	port := flag.Uint("port", 41730, "UDP port")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *key != "" {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		if _, err := engine.Enroll(c, *state, *server, *key, "echopeer", "test", "test"); err != nil {
			log.Fatal(err)
		}
		cancel()
	}
	st, err := engine.LoadState(*state)
	if err != nil {
		log.Fatal(err)
	}
	t := newEchoTUN()
	e, err := engine.New(engine.Config{
		State: st, TUN: t, Router: noRouter{}, ListenPort: uint16(*port),
		Hostname: "echopeer", OS: "test", Version: "test", Logf: log.Printf,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer e.Close()
	if err := e.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

type noRouter struct{}

func (noRouter) Set(engine.RouterConfig) error { return nil }
func (noRouter) Close() error                  { return nil }

// echoTUN answers ICMP echo requests from the tunnel.
type echoTUN struct {
	out    chan []byte
	events chan tun.Event
	done   chan struct{}
}

func newEchoTUN() *echoTUN {
	t := &echoTUN{out: make(chan []byte, 64), events: make(chan tun.Event, 1), done: make(chan struct{})}
	t.events <- tun.EventUp
	return t
}

func (t *echoTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case p := <-t.out:
		sizes[0] = copy(bufs[0][offset:], p)
		return 1, nil
	case <-t.done:
		return 0, os.ErrClosed
	}
}

func (t *echoTUN) Write(bufs [][]byte, offset int) (int, error) {
	for _, b := range bufs {
		if r := echoReply(b[offset:]); r != nil {
			select {
			case t.out <- r:
			default:
			}
		}
	}
	return len(bufs), nil
}

// echoReply returns the ICMP echo reply for an IPv4 echo request, or nil.
func echoReply(p []byte) []byte {
	if len(p) < 28 || p[0]>>4 != 4 || p[9] != 1 {
		return nil
	}
	ihl := int(p[0]&0x0f) * 4
	total := int(binary.BigEndian.Uint16(p[2:4]))
	if total > len(p) || ihl+8 > total || p[ihl] != 8 {
		return nil
	}
	r := append([]byte(nil), p[:total]...)
	copy(r[12:16], p[16:20])
	copy(r[16:20], p[12:16])
	r[ihl] = 0 // echo reply
	icmp := r[ihl:]
	icmp[2], icmp[3] = 0, 0
	binary.BigEndian.PutUint16(icmp[2:4], checksum(icmp))
	return r
}

func checksum(b []byte) uint16 {
	var s uint32
	for i := 0; i+1 < len(b); i += 2 {
		s += uint32(b[i])<<8 | uint32(b[i+1])
	}
	if len(b)%2 == 1 {
		s += uint32(b[len(b)-1]) << 8
	}
	for s>>16 != 0 {
		s = s&0xffff + s>>16
	}
	return ^uint16(s)
}

func (t *echoTUN) MTU() (int, error)        { return 1280, nil }
func (t *echoTUN) Name() (string, error)    { return "echo", nil }
func (t *echoTUN) Events() <-chan tun.Event { return t.events }
func (t *echoTUN) BatchSize() int           { return 1 }
func (t *echoTUN) File() *os.File           { return nil }
func (t *echoTUN) Close() error {
	select {
	case <-t.done:
	default:
		close(t.done)
	}
	return nil
}

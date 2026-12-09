//go:build darwin

// utunpeer runs core/mobile on macOS the way the iOS/macOS packet tunnel
// does: the descriptor is a utun (4-byte family header on each packet).
// Test use only (test/apple/run.sh, as root).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/mobile"
)

type darwinPlatform struct {
	dev    tun.Device
	name   string
	routes []string
}

func (p *darwinPlatform) Protect(int32) bool { return true }
func (p *darwinPlatform) Log(line string)    { log.Print(line) }

// Configure makes the utun once, sets its address and routes, and returns a
// copy of its descriptor (the packet tunnel app does the same with dup).
func (p *darwinPlatform) Configure(js string) int32 {
	var c struct {
		Address string   `json:"address"`
		Routes  []string `json:"routes"`
	}
	if err := json.Unmarshal([]byte(js), &c); err != nil {
		log.Print(err)
		return -1
	}
	if p.dev == nil {
		d, err := tun.CreateTUN("utun", 1280)
		if err != nil {
			log.Printf("create utun: %v", err)
			return -1
		}
		p.dev = d
		p.name, _ = d.Name()
	}
	addr, err := netip.ParsePrefix(c.Address)
	if err != nil {
		log.Print(err)
		return -1
	}
	a := addr.Addr().String()
	run("ifconfig", p.name, "inet", a, a, "netmask", "255.255.255.255", "mtu", "1280", "up")
	for _, r := range p.routes {
		run("route", "-q", "-n", "delete", "-inet", r, "-interface", p.name)
	}
	for _, r := range c.Routes {
		run("route", "-q", "-n", "add", "-inet", r, "-interface", p.name)
	}
	p.routes = c.Routes
	fd, err := unix.Dup(int(p.dev.File().Fd()))
	if err != nil {
		log.Printf("dup: %v", err)
		return -1
	}
	log.Printf("configure %s on %s -> fd %d", js, p.name, fd)
	return int32(fd)
}

func run(a ...string) {
	if out, err := exec.Command(a[0], a[1:]...).CombinedOutput(); err != nil {
		log.Printf("%v: %v %s", a, err, out)
	}
}

func main() {
	dir := flag.String("state-dir", "", "state folder")
	server := flag.String("server", "", "server URL")
	key := flag.String("authkey", "", "auth key")
	host := flag.String("hostname", "applepeer", "device name")
	status := flag.String("status", "", "write Status() JSON to this file every second")
	flag.Parse()
	mobile.UseUTUNHeader(true)
	if !mobile.IsEnrolled(*dir) {
		res, err := mobile.Login(*dir, *server, *key, *host, "macos-test")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("login:", res)
	}
	p := &darwinPlatform{}
	if err := mobile.Start(*dir, *host, "macos-test", p); err != nil {
		log.Fatal(err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	t := time.NewTicker(time.Second)
	for {
		select {
		case <-sig:
			mobile.Stop()
			if p.dev != nil {
				p.dev.Close()
			}
			return
		case <-t.C:
			if *status != "" {
				_ = os.WriteFile(*status+".tmp", []byte(mobile.Status()), 0o644)
				_ = os.Rename(*status+".tmp", *status)
			}
		}
	}
}

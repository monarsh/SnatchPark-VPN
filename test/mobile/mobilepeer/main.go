//go:build linux

// mobilepeer runs core/mobile on Linux the way the Android app does: the
// "platform" creates a TUN descriptor for each Configure call and hands it
// to the core. Test use only (test/mobile/run.sh).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/monarsh/snatchpark-vpn/core/mobile"
)

const dev = "spm0"

type linuxPlatform struct{ routes map[string]bool }

func (p *linuxPlatform) Protect(fd int32) bool { return true }
func (p *linuxPlatform) Log(line string)       { log.Print(line) }

// Configure opens a new queue of the TUN device (like Android giving a new
// descriptor) and sets the address and routes.
func (p *linuxPlatform) Configure(js string) int32 {
	var c struct {
		Address string   `json:"address"`
		Routes  []string `json:"routes"`
	}
	if err := json.Unmarshal([]byte(js), &c); err != nil {
		log.Print(err)
		return -1
	}
	fd, err := unix.Open("/dev/net/tun", unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		log.Print(err)
		return -1
	}
	var ifr [unix.IFNAMSIZ + 64]byte
	copy(ifr[:], dev)
	*(*uint16)(unsafe.Pointer(&ifr[unix.IFNAMSIZ])) = unix.IFF_TUN | unix.IFF_NO_PI | unix.IFF_MULTI_QUEUE
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.TUNSETIFF), uintptr(unsafe.Pointer(&ifr[0]))); e != 0 {
		log.Printf("TUNSETIFF: %v", e)
		unix.Close(fd)
		return -1
	}
	run("ip", "link", "set", dev, "mtu", "1280", "up")
	run("ip", "addr", "replace", c.Address, "dev", dev)
	for _, r := range c.Routes {
		run("ip", "route", "replace", r, "dev", dev)
	}
	log.Printf("configure %s -> fd %d", js, fd)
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
	host := flag.String("hostname", "mobile", "device name")
	status := flag.String("status", "", "write Status() JSON to this file every second")
	flag.Parse()
	if !mobile.IsEnrolled(*dir) {
		res, err := mobile.Login(*dir, *server, *key, *host, "android-test")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("login:", res)
	}
	if err := mobile.Start(*dir, *host, "android-test", &linuxPlatform{}); err != nil {
		log.Fatal(err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	t := time.NewTicker(time.Second)
	for {
		select {
		case <-sig:
			mobile.Stop()
			return
		case <-t.C:
			if *status != "" {
				_ = os.WriteFile(*status+".tmp", []byte(mobile.Status()), 0o644)
				_ = os.Rename(*status+".tmp", *status)
			}
		}
	}
}

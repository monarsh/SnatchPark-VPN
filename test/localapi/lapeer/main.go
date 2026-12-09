// Command lapeer runs core/localapi on Linux for tests: the same service
// and API as the Windows peer, with a Linux TUN and router.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/clients/linux/router"
	"github.com/monarsh/snatchpark-vpn/core/engine"
	"github.com/monarsh/snatchpark-vpn/core/localapi"
)

func main() {
	dir := flag.String("dir", "/tmp/lapeer", "data folder")
	addr := flag.String("api", "127.0.0.1:41112", "local API address")
	dev := flag.String("tun", "spl0", "TUN device")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	_ = os.MkdirAll(filepath.Join(*dir, "private"), 0o700)
	token := localapi.NewToken()
	if err := os.WriteFile(filepath.Join(*dir, "localapi.token"), []byte(token), 0o600); err != nil {
		log.Fatal(err)
	}
	s := localapi.NewService(localapi.Config{
		StatePath: filepath.Join(*dir, "private", "state.json"),
		PrefsPath: filepath.Join(*dir, "prefs.json"),
		OS:        "linux-test", Version: "test", ListenPort: 41720,
		Open: func(logf func(string, ...any)) (tun.Device, engine.Router, error) {
			t, err := tun.CreateTUN(*dev, 1280)
			if err != nil {
				return nil, nil, err
			}
			name, _ := t.Name()
			return t, router.New(name, logf), nil
		},
		Logf: log.Printf,
	})
	s.Start()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	if err := localapi.Serve(ctx, ln, localapi.Handler(s, token)); err != nil {
		log.Print(err)
	}
	s.Close()
}

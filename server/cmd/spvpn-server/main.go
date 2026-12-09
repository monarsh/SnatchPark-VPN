// Command spvpn-server runs the SnatchPark VPN control server, the web UI,
// the STUN server and the TURN relay.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/monarsh/snatchpark-vpn/server/internal/api"
	"github.com/monarsh/snatchpark-vpn/server/internal/config"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
	"github.com/monarsh/snatchpark-vpn/server/internal/relay"
	"github.com/monarsh/snatchpark-vpn/server/web"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "", "path to config.yaml")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	api.Version = version

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	d, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer d.Close()

	// The TURN secret is kept in the database so credentials survive a restart.
	if cfg.TURNSecret == "" {
		if v, ok := d.Setting("turn_secret"); ok {
			cfg.TURNSecret = v
		} else {
			b := make([]byte, 32)
			_, _ = rand.Read(b)
			cfg.TURNSecret = hex.EncodeToString(b)
			if err := d.SetSetting("turn_secret", cfg.TURNSecret); err != nil {
				log.Fatalf("store turn secret: %v", err)
			}
		}
	}

	var rs *relay.Server
	if cfg.STUNListen != "" {
		rs, err = relay.Start(relay.Config{
			Listen: cfg.STUNListen, PublicIP: cfg.TURNPublicIP, Realm: cfg.TURNRealm, Secret: cfg.TURNSecret,
			MinPort: cfg.TURNMinPort, MaxPort: cfg.TURNMaxPort, TURN: cfg.TURNEnabled,
		})
		if err != nil {
			log.Fatalf("relay: %v", err)
		}
		defer rs.Close()
	}

	srv := api.New(cfg, d, rs, web.FS())
	if err := srv.SeedAdmin(); err != nil {
		log.Fatalf("seed admin: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.RunMaintenance(ctx)

	hs := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(sctx)
	}()
	log.Printf("spvpn-server %s: web UI and API on %s", version, cfg.Listen)
	if cfg.TLSCert != "" {
		err = hs.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		err = hs.ListenAndServe()
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

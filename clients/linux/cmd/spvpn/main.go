// Command spvpn is the SnatchPark VPN peer for Linux (Debian, Ubuntu, Mint,
// AppImage) and OpenWrt.
//
//	spvpn login --server URL --authkey KEY   enroll this device
//	spvpn up | down                          start or stop the tunnel
//	spvpn daemon                             run the tunnel (systemd service)
//	spvpn status                             show peers and paths
//	spvpn logout                             forget the enrollment
//
// The daemon serves the local API (core/localapi) on its unix socket: the
// CLI, the Flutter GUI (spvpn-gui) and LuCI use it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/clients/linux/router"
	"github.com/monarsh/snatchpark-vpn/core/engine"
	"github.com/monarsh/snatchpark-vpn/core/localapi"
	"github.com/monarsh/snatchpark-vpn/core/netcheck"
)

var version = "dev"

const (
	linuxState    = "/var/lib/spvpn/state.json"
	linuxSocket   = "/run/spvpn/spvpn.sock"
	openwrtState  = "/etc/spvpn/state.json" // /var is in RAM on OpenWrt
	openwrtSocket = "/var/run/spvpn.sock"
)

var defaultState, defaultSocket, restartHint, startHint = pathDefaults()

// pathDefaults returns the state and socket paths and the service hints.
func pathDefaults() (state, socket, restart, start string) {
	if isOpenWrt() {
		return openwrtState, openwrtSocket, "/etc/init.d/snatchpark restart",
			"uci set snatchpark.main.enabled=1 && uci commit snatchpark && /etc/init.d/snatchpark restart"
	}
	return linuxState, linuxSocket, "sudo systemctl restart spvpn",
		"sudo systemctl enable --now spvpn  (or: sudo spvpn daemon)"
}

func isOpenWrt() bool {
	b, err := os.ReadFile("/etc/openwrt_release")
	return err == nil && len(b) > 0
}

func usage() {
	fmt.Fprintf(os.Stderr, `spvpn %s - SnatchPark VPN peer

Usage:
  spvpn login --server URL --authkey KEY [--hostname NAME]
  spvpn up | down              start or stop the tunnel (the daemon keeps it)
  spvpn daemon [--tun spvpn0] [--port 41641]
  spvpn status [--json]
  spvpn netcheck [--json] [--no-public-stun] [--server URL]
  spvpn logs
  spvpn logout
  spvpn version

Common flags: --state %s --socket %s
Root, or members of the group "snatchpark", can change the tunnel.
`, version, defaultState, defaultSocket)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	statePath := fs.String("state", envOr("SPVPN_STATE", defaultState), "state file")
	socketPath := fs.String("socket", envOr("SPVPN_SOCKET", defaultSocket), "daemon socket")
	// stateSet: --state was given, so the CLI writes that file itself.
	stateSet := func() bool {
		set := os.Getenv("SPVPN_STATE") != ""
		fs.Visit(func(f *flag.Flag) { set = set || f.Name == "state" })
		return set
	}
	var err error
	switch cmd {
	case "login", "up":
		server := fs.String("server", "", "control server URL, for example https://vpn.example.com")
		key := fs.String("authkey", "", "auth key from the web UI (Auth Keys page)")
		host := fs.String("hostname", "", "name of this device (default: system hostname)")
		_ = fs.Parse(args)
		if cmd == "up" && *server == "" && *key == "" {
			err = client(*socketPath).Do("POST", "/up", nil, nil)
			if err == nil {
				fmt.Println("Tunnel up.")
			}
			break
		}
		err = login(*statePath, *socketPath, stateSet(), *server, *key, *host)
	case "down":
		_ = fs.Parse(args)
		if err = client(*socketPath).Do("POST", "/down", nil, nil); err == nil {
			fmt.Println("Tunnel down. Start it again: spvpn up")
		}
	case "daemon":
		dev := fs.String("tun", "spvpn0", "TUN device name")
		port := fs.Uint("port", 41641, "UDP port (0 = random)")
		_ = fs.Parse(args)
		err = daemon(*statePath, *socketPath, *dev, uint16(*port))
	case "status":
		asJSON := fs.Bool("json", false, "print JSON (the engine status; error when the tunnel is down)")
		_ = fs.Parse(args)
		err = status(*socketPath, *asJSON)
	case "netcheck":
		asJSON := fs.Bool("json", false, "print JSON")
		noPublic := fs.Bool("no-public-stun", false, "use only the SnatchPark server's STUN (the NAT type is then unknown)")
		server := fs.String("server", "", "server URL (default: from the daemon)")
		_ = fs.Parse(args)
		err = runNetcheck(client(*socketPath), *server, *asJSON, *noPublic)
	case "logs":
		_ = fs.Parse(args)
		var l struct{ Lines []string }
		if err = client(*socketPath).Do("GET", "/logs", nil, &l); err == nil {
			fmt.Println(strings.Join(l.Lines, "\n"))
		}
	case "logout":
		_ = fs.Parse(args)
		err = logout(*statePath, *socketPath, stateSet())
	case "version", "--version", "-v":
		fmt.Println(version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func osName() string {
	if isOpenWrt() {
		return "openwrt"
	}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				return strings.Trim(v, `"`)
			}
		}
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

// client calls the daemon over its unix socket.
// runNetcheck checks the network from this process: it needs no root and
// works when the daemon is down. The daemon gives the STUN servers.
func runNetcheck(c *localapi.Client, server string, asJSON, noPublic bool) error {
	stuns := netcheck.STUNFromURL(server)
	if len(stuns) == 0 {
		var st localapi.State
		if err := c.Do("GET", "/status", nil, &st); err == nil {
			stuns = localapi.STUNServers(st)
		}
	}
	if len(stuns) == 0 && noPublic {
		return fmt.Errorf("no STUN server: the daemon is not running or not enrolled. Give --server URL")
	}
	if !asJSON {
		fmt.Fprintln(os.Stderr, "Checking the network (about 5 seconds)...")
	}
	rep := netcheck.Run(context.Background(), netcheck.Config{ServerSTUN: stuns, NoPublicSTUN: noPublic})
	if asJSON {
		fmt.Println(rep.JSON())
	} else {
		fmt.Print(rep.Text())
	}
	return nil
}

func client(socketPath string) *localapi.Client {
	return &localapi.Client{
		Base: "http://spvpn",
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			}},
		},
	}
}

// daemonUp reports whether a daemon answers on the socket.
func daemonUp(socketPath string) bool {
	c, err := net.DialTimeout("unix", socketPath, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func login(statePath, socketPath string, stateSet bool, server, key, host string) error {
	if server == "" || key == "" {
		return fmt.Errorf("--server and --authkey are required")
	}
	// A running daemon enrolls itself (also for users in the group snatchpark).
	if !stateSet && daemonUp(socketPath) {
		var res localapi.LoginResult
		err := client(socketPath).Do("POST", "/login", map[string]string{"server": server, "authkey": key, "hostname": host}, &res)
		if err != nil {
			return err
		}
		fmt.Printf("Enrolled as peer %d: %s\n", res.PeerID, res.Message)
		return nil
	}
	if host == "" {
		host, _ = os.Hostname()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := engine.Enroll(ctx, statePath, server, key, host, osName(), version)
	if err != nil {
		return err
	}
	fmt.Printf("Enrolled as peer %d.\n", res.PeerID)
	if !res.Approved {
		fmt.Println("An admin must approve this peer in the web UI (Peers page).")
	}
	if daemonUp(socketPath) {
		_ = client(socketPath).Do("POST", "/up", nil, nil)
		fmt.Println("The daemon starts the tunnel.")
	} else {
		fmt.Println("Start the tunnel:", startHint)
	}
	return nil
}

func logout(statePath, socketPath string, stateSet bool) error {
	if !stateSet && daemonUp(socketPath) {
		if err := client(socketPath).Do("POST", "/logout", nil, nil); err != nil {
			return err
		}
		fmt.Println("Logged out.")
		return nil
	}
	if err := os.Remove(statePath); err != nil {
		return err
	}
	fmt.Println("Logged out. Restart the service:", restartHint)
	return nil
}

func daemon(statePath, socketPath, dev string, port uint16) error {
	log.SetFlags(log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := localapi.NewService(localapi.Config{
		StatePath: statePath,
		PrefsPath: filepath.Join(filepath.Dir(statePath), "prefs.json"),
		OS:        osName(), Version: version, ListenPort: port, DefaultUp: true,
		Open: func(logf func(string, ...any)) (tun.Device, engine.Router, error) {
			tdev, err := tun.CreateTUN(dev, 1280)
			if err != nil {
				return nil, nil, fmt.Errorf("create TUN %s (run as root): %w", dev, err)
			}
			name, _ := tdev.Name()
			return tdev, router.New(name, logf), nil
		},
		Logf: log.Printf,
	})
	log.Printf("spvpn %s: daemon, socket %s", version, socketPath)
	s.Start()
	go s.Watch(ctx, 5*time.Second)

	_ = os.MkdirAll(filepath.Dir(socketPath), 0o755)
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		s.Close()
		return fmt.Errorf("socket %s: %w", socketPath, err)
	}
	// Everyone can read the status; authorize() checks changes.
	_ = os.Chmod(socketPath, 0o666)
	srv := &http.Server{
		Handler:           localapi.Handler(s, "", localapi.WithAuthorize(authorize)),
		ReadHeaderTimeout: 5 * time.Second,
		ConnContext:       withPeerCred,
	}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	err = srv.Serve(ln)
	s.Close()
	_ = os.Remove(socketPath)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type credKey struct{}

// withPeerCred stores the caller's uid and gid (SO_PEERCRED).
func withPeerCred(ctx context.Context, c net.Conn) context.Context {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return ctx
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return ctx
	}
	var cred *unix.Ucred
	_ = raw.Control(func(fd uintptr) {
		cred, _ = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	if cred == nil {
		return ctx
	}
	return context.WithValue(ctx, credKey{}, cred)
}

const operatorGroup = "snatchpark"

// authorize lets root and members of the group snatchpark change the tunnel.
func authorize(r *http.Request, write bool) error {
	if !write {
		return nil
	}
	cred, _ := r.Context().Value(credKey{}).(*unix.Ucred)
	if cred == nil {
		return errors.New("permission denied: unknown caller")
	}
	if cred.Uid == 0 {
		return nil
	}
	if g, err := user.LookupGroup(operatorGroup); err == nil {
		gid := g.Gid
		if strconv.Itoa(int(cred.Gid)) == gid {
			return nil
		}
		if u, err := user.LookupId(strconv.Itoa(int(cred.Uid))); err == nil {
			if ids, err := u.GroupIds(); err == nil && slices.Contains(ids, gid) {
				return nil
			}
		}
	}
	return errors.New(`permission denied: run as root, or add your user to the group "snatchpark" (sudo usermod -aG snatchpark $USER, then log out and in)`)
}

func status(socketPath string, asJSON bool) error {
	var st localapi.State
	if err := client(socketPath).Do("GET", "/status", nil, &st); err != nil {
		return fmt.Errorf("daemon not running? (%v)", err)
	}
	s := st.Status
	if asJSON {
		if s == nil {
			return errors.New("the tunnel is down")
		}
		b, _ := json.MarshalIndent(s, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	switch {
	case !st.Enrolled:
		fmt.Println("State:      not enrolled: spvpn login --server URL --authkey KEY")
	case s == nil:
		fmt.Println("State:      down: spvpn up")
	}
	if st.Error != "" {
		fmt.Printf("Error:      %s\n", st.Error)
	}
	if s == nil {
		fmt.Printf("Server:     %s\n", orDash(st.Server))
		return nil
	}
	fmt.Printf("Server:     %s\n", s.Server)
	fmt.Printf("This peer:  %s  %s\n", s.Name, s.OverlayIP)
	if !s.Approved {
		fmt.Printf("State:      waiting for approval. %s\n", s.Message)
	}
	fmt.Printf("Endpoints:  %s\n", strings.Join(s.Endpoints, " "))
	fmt.Printf("Relay:      %s\n", orDash(s.RelayAddr))
	fmt.Printf("Port map:   %s\n", orDash(s.PortMap))
	fmt.Printf("Routes:     %s\n", orDash(strings.Join(s.Routes, " ")))
	for _, m := range s.SiteNAT {
		fmt.Printf("Site NAT:   %s <-> %s\n", m.Mapped, m.Real)
	}
	if s.LastError != "" {
		fmt.Printf("Error:      %s\n", s.LastError)
	}
	fmt.Printf("Traffic:    rx %d B, tx %d B, dropped %d packets\n\n", s.RxBytes, s.TxBytes, s.Dropped)
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PEER\tOVERLAY IP\tALLOWED\tPATH\tADDRESS\tLATENCY")
	for _, p := range s.Peers {
		lat := "-"
		if p.LatencyMS > 0 {
			lat = fmt.Sprintf("%dms", p.LatencyMS)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", p.Name, p.OverlayIP, strings.Join(p.AllowedIPs, ","), orDash(p.Path), orDash(p.Addr), lat)
	}
	return tw.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

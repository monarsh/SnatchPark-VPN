// Command spvpn is the SnatchPark VPN peer for Windows.
//
// The Windows service ("spvpn service") runs the tunnel and the local API on
// 127.0.0.1:41112. The Flutter app and these commands call that API:
//
//	spvpn login --server URL --authkey KEY [--hostname NAME]
//	spvpn up | down | status [--json] | logs | logout | version
//	spvpn install | uninstall      register or remove the service
//	spvpn run                      run in this console (no service)
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/monarsh/snatchpark-vpn/core/localapi"
	"github.com/monarsh/snatchpark-vpn/core/netcheck"
)

var version = "dev"

const (
	serviceName    = "SnatchParkVPN"
	serviceDisplay = "SnatchPark VPN"
)

// dataDir is %ProgramData%\SnatchPark. The private folder holds the keys.
func dataDir() string {
	if d := os.Getenv("SPVPN_DATA"); d != "" {
		return d
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "SnatchPark")
}

func tokenPath() string  { return filepath.Join(dataDir(), "localapi.token") }
func privateDir() string { return filepath.Join(dataDir(), "private") }
func statePath() string  { return filepath.Join(privateDir(), "state.json") }
func prefsPath() string  { return filepath.Join(dataDir(), "prefs.json") }
func logPath() string    { return filepath.Join(dataDir(), "spvpn.log") }
func apiAddr() string    { return envOr("SPVPN_API", localapi.DefaultAddr) }
func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func usage() {
	fmt.Fprintf(os.Stderr, `spvpn %s - SnatchPark VPN peer for Windows

Usage:
  spvpn login --server URL --authkey KEY [--hostname NAME]
  spvpn up | down | logout
  spvpn status [--json]
  spvpn netcheck [--json] [--no-public-stun] [--server URL]
  spvpn logs
  spvpn install | uninstall   (administrator)
  spvpn run                   run the tunnel in this console (administrator)
  spvpn version

Data: %s
`, version, dataDir())
}

func main() {
	if inService, err := svc.IsWindowsService(); err == nil && inService {
		runService()
		return
	}
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	var err error
	switch cmd {
	case "login":
		server := fs.String("server", "", "control server URL, for example https://vpn.example.com")
		key := fs.String("authkey", "", "auth key from the web UI (Auth Keys page)")
		host := fs.String("hostname", "", "name of this device (default: computer name)")
		_ = fs.Parse(args)
		var res localapi.LoginResult
		err = client().Do("POST", "/login", map[string]string{"server": *server, "authkey": *key, "hostname": *host}, &res)
		if err == nil {
			fmt.Printf("Enrolled as peer %d: %s\n", res.PeerID, res.Message)
		}
	case "up":
		err = client().Do("POST", "/up", nil, nil)
	case "down":
		err = client().Do("POST", "/down", nil, nil)
	case "logout":
		err = client().Do("POST", "/logout", nil, nil)
	case "status":
		asJSON := fs.Bool("json", false, "print JSON")
		_ = fs.Parse(args)
		err = printStatus(*asJSON)
	case "netcheck":
		asJSON := fs.Bool("json", false, "print JSON")
		noPublic := fs.Bool("no-public-stun", false, "use only the SnatchPark server's STUN (the NAT type is then unknown)")
		server := fs.String("server", "", "server URL (default: from the daemon)")
		_ = fs.Parse(args)
		err = runNetcheck(client(), *server, *asJSON, *noPublic)
	case "logs":
		var l struct{ Lines []string }
		if err = client().Do("GET", "/logs", nil, &l); err == nil {
			fmt.Println(strings.Join(l.Lines, "\n"))
		}
	case "install":
		err = install()
	case "uninstall":
		err = uninstall()
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		log.SetOutput(os.Stderr)
		err = serve(ctx)
	case "service":
		err = fmt.Errorf("the service manager starts this command")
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

func client() *localapi.Client {
	b, err := os.ReadFile(tokenPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read %s: %v (is the %s service running?)\n", tokenPath(), err, serviceDisplay)
		os.Exit(1)
	}
	return &localapi.Client{Base: "http://" + apiAddr(), Token: strings.TrimSpace(string(b))}
}

// serve runs the tunnel service and the local API until ctx ends.
func serve(ctx context.Context) error {
	if err := prepareDirs(); err != nil {
		return err
	}
	token := localapi.NewToken()
	if err := writeToken(token); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", apiAddr())
	if err != nil {
		return fmt.Errorf("local API %s: %w", apiAddr(), err)
	}
	s := localapi.NewService(localapi.Config{
		StatePath: statePath(), PrefsPath: prefsPath(),
		OS: osName(), Version: version, ListenPort: 41641,
		Open: openTUN, Logf: log.Printf,
	})
	s.Start()
	log.Printf("spvpn %s: local API on %s", version, apiAddr())
	err = localapi.Serve(ctx, ln, localapi.Handler(s, token))
	s.Close()
	_ = os.Remove(tokenPath())
	return err
}

// prepareDirs makes the data folders. Only SYSTEM and Administrators can
// open the private folder: it holds the WireGuard key and the node token.
func prepareDirs() error {
	if err := os.MkdirAll(privateDir(), 0o700); err != nil {
		return err
	}
	return setACL(privateDir(), "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
}

// writeToken writes the API token. Local users can read it, so a normal
// user can control the VPN from the app (like other VPN clients).
func writeToken(token string) error {
	if err := os.WriteFile(tokenPath(), []byte(token), 0o644); err != nil {
		return err
	}
	return setACL(tokenPath(), "D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;BU)")
}

func setACL(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func osName() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("ProductName")
	build, _, _ := k.GetStringValue("CurrentBuildNumber")
	// Windows 11 still reports "Windows 10" in ProductName.
	if strings.HasPrefix(name, "Windows 10") && build >= "22000" && len(build) == 5 {
		name = "Windows 11" + strings.TrimPrefix(name, "Windows 10")
	}
	if name == "" {
		return "Windows"
	}
	return name
}

// winService is the service handler.
type winService struct{}

func (winService) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				st <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			cancel()
			if err != nil {
				log.Printf("service stopped: %v", err)
				return false, 1
			}
			return false, 0
		}
	}
}

func runService() {
	_ = os.MkdirAll(dataDir(), 0o755)
	// Keep the log small: start a new one when it is over 5 MB.
	if fi, err := os.Stat(logPath()); err == nil && fi.Size() > 5<<20 {
		_ = os.Rename(logPath(), logPath()+".old")
	}
	if f, err := os.OpenFile(logPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f))
		defer f.Close()
	}
	if err := svc.Run(serviceName, winService{}); err != nil {
		log.Printf("service: %v", err)
	}
}

func install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("service manager (run as administrator): %w", err)
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		s.Close()
		return fmt.Errorf("service %s exists", serviceName)
	}
	s, err := m.CreateService(serviceName, exe, mgr.Config{
		DisplayName: serviceDisplay, StartType: mgr.StartAutomatic,
		Description: "SnatchPark VPN tunnel and local API",
	}, "service")
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return err
	}
	fmt.Println("Service installed and started.")
	return nil
}

func uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("service manager (run as administrator): %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("service %s not installed", serviceName)
	}
	defer s.Close()
	_, _ = s.Control(svc.Stop)
	if err := s.Delete(); err != nil {
		return err
	}
	fmt.Println("Service removed.")
	return nil
}

func printStatus(asJSON bool) error {
	var st localapi.State
	if err := client().Do("GET", "/status", nil, &st); err != nil {
		return err
	}
	if asJSON {
		b, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("Server:     %s\n", orDash(st.Server))
	switch {
	case !st.Enrolled:
		fmt.Println("State:      not enrolled: spvpn login --server URL --authkey KEY")
	case !st.Running:
		fmt.Println("State:      down: spvpn up")
	}
	if st.Error != "" {
		fmt.Printf("Error:      %s\n", st.Error)
	}
	s := st.Status
	if s == nil {
		return nil
	}
	fmt.Printf("This peer:  %s  %s\n", s.Name, s.OverlayIP)
	if !s.Approved {
		fmt.Printf("State:      waiting for approval. %s\n", s.Message)
	}
	fmt.Printf("Endpoints:  %s\n", strings.Join(s.Endpoints, " "))
	fmt.Printf("Relay:      %s\n", orDash(s.RelayAddr))
	fmt.Printf("Port map:   %s\n", orDash(s.PortMap))
	fmt.Printf("Routes:     %s\n", orDash(strings.Join(s.Routes, " ")))
	fmt.Printf("Traffic:    rx %d B, tx %d B\n\n", s.RxBytes, s.TxBytes)
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PEER\tOVERLAY IP\tPATH\tADDRESS\tLATENCY")
	for _, p := range s.Peers {
		lat := "-"
		if p.LatencyMS > 0 {
			lat = fmt.Sprintf("%dms", p.LatencyMS)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", p.Name, p.OverlayIP, orDash(p.Path), orDash(p.Addr), lat)
	}
	return tw.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

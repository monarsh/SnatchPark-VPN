// Package mobile is the API of the peer core for mobile apps. gomobile
// binds it for Android (.aar) and later for iOS and macOS.
//
// The app calls Login once, then Start from its VPN service. The engine asks
// the app for a tunnel through Platform.Configure whenever the address or
// routes change. Status and Logs return JSON and text for the app screens.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/monarsh/snatchpark-vpn/core/engine"
	"github.com/monarsh/snatchpark-vpn/core/netcheck"
)

// Version is set by the build (-X).
var version = "dev"

// Platform is the part of the app the engine calls.
type Platform interface {
	// Protect keeps a socket out of the VPN (Android VpnService.protect).
	Protect(fd int32) bool
	// Configure creates the OS tunnel for a JSON config
	// {"address":"100.64.0.3/32","routes":["100.64.0.0/16",...],"mtu":1280}
	// and returns its file descriptor (the app gives up ownership), or -1.
	Configure(configJSON string) int32
	// Log receives one log line.
	Log(line string)
}

var (
	mu      sync.Mutex
	eng     *engine.Engine
	cancel  context.CancelFunc
	done    chan struct{}
	lastErr string
	logs    = newRing(300)
)

func statePath(dir string) string { return filepath.Join(dir, "state.json") }

var utun bool

// UseUTUNHeader tells the core that the tunnel descriptor is an Apple utun:
// each packet has a 4-byte address family header. Call it before Start.
func UseUTUNHeader(on bool) {
	mu.Lock()
	utun = on
	mu.Unlock()
}

func tunHeader() int {
	if utun {
		return 4
	}
	return 0
}

// Version returns the core version.
func Version() string { return version }

// IsEnrolled reports whether stateDir holds an enrolled peer.
func IsEnrolled(stateDir string) bool {
	st, err := engine.LoadState(statePath(stateDir))
	return err == nil && st.NodeToken != ""
}

// Login enrolls this device. It returns JSON {"peer_id":N,"approved":bool}.
func Login(stateDir, server, authKey, hostname, osName string) (string, error) {
	if hostname == "" {
		hostname = osName
	}
	ctx, c := context.WithTimeout(context.Background(), 30*time.Second)
	defer c()
	res, err := engine.Enroll(ctx, statePath(stateDir), server, authKey, hostname, osName, version)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(map[string]any{"peer_id": res.PeerID, "approved": res.Approved})
	return string(b), nil
}

// Logout stops the engine and deletes the peer state.
func Logout(stateDir string) error {
	Stop()
	err := os.Remove(statePath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Server returns the server URL of the enrolled peer ("" if none).
func Server(stateDir string) string {
	st, err := engine.LoadState(statePath(stateDir))
	if err != nil {
		return ""
	}
	return st.Server
}

// Start runs the engine. It returns at once; the engine runs until Stop.
func Start(stateDir, hostname, osName string, p Platform) error {
	if p == nil {
		return errors.New("no platform")
	}
	mu.Lock()
	defer mu.Unlock()
	if eng != nil {
		return nil
	}
	st, err := engine.LoadState(statePath(stateDir))
	if err != nil {
		return err
	}
	if hostname == "" {
		hostname = st.Hostname
	}
	logf := func(f string, a ...any) {
		line := fmt.Sprintf(f, a...)
		logs.add(time.Now().Format("15:04:05 ") + line)
		p.Log(line)
	}
	t := newFDTUN(tunHeader())
	e, err := engine.New(engine.Config{
		State: st, TUN: t, Router: &router{p: p, tun: t},
		Hostname: hostname, OS: osName, Version: version, Logf: logf,
		ListenPacket: protectedListen(p),
	})
	if err != nil {
		t.Close()
		return err
	}
	ctx, c := context.WithCancel(context.Background())
	eng, cancel, done, lastErr = e, c, make(chan struct{}), ""
	go func(e *engine.Engine, d chan struct{}) {
		defer close(d)
		if err := e.Run(ctx); err != nil && ctx.Err() == nil {
			mu.Lock()
			lastErr = err.Error()
			mu.Unlock()
			logf("engine stopped: %v", err)
		}
	}(e, done)
	logf("spvpn %s started", version)
	return nil
}

// Stop stops the engine and closes the tunnel.
func Stop() {
	mu.Lock()
	e, c, d := eng, cancel, done
	eng, cancel, done = nil, nil, nil
	mu.Unlock()
	if e == nil {
		return
	}
	c()
	select {
	case <-d:
	case <-time.After(5 * time.Second):
	}
	e.Close()
}

// Running reports whether the engine runs.
func Running() bool {
	mu.Lock()
	defer mu.Unlock()
	return eng != nil
}

// Status returns JSON {"running":bool,"error":"...","status":{engine.Status}}.
func Status() string {
	mu.Lock()
	e, errText := eng, lastErr
	mu.Unlock()
	out := map[string]any{"running": e != nil, "error": errText, "version": version}
	if e != nil {
		out["status"] = e.Status()
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// Logs returns the last log lines, oldest first.
func Logs() string { return strings.Join(logs.lines(), "\n") }

// protectedListen opens UDP sockets outside the VPN.
func protectedListen(p Platform) func(network, addr string) (net.PacketConn, error) {
	return func(network, addr string) (net.PacketConn, error) {
		lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
			ok := false
			if err := c.Control(func(fd uintptr) { ok = p.Protect(int32(fd)) }); err != nil {
				return err
			}
			if !ok {
				return errors.New("protect socket failed")
			}
			return nil
		}}
		return lc.ListenPacket(context.Background(), network, addr)
	}
}

// ring keeps the last n log lines.
type ring struct {
	mu  sync.Mutex
	buf []string
	n   int
}

func newRing(n int) *ring { return &ring{n: n} }

func (r *ring) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, s)
	if len(r.buf) > r.n {
		r.buf = r.buf[len(r.buf)-r.n:]
	}
}

func (r *ring) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.buf...)
}

// Netcheck checks the network (UDP, NAT type, port mapping, IPv6) and
// returns JSON {"report":{...},"text":"..."}. It takes about 5 seconds: call
// it off the UI thread. publicSTUN adds third-party STUN servers, which are
// needed to see the NAT type.
func Netcheck(stateDir string, publicSTUN bool) string {
	mu.Lock()
	e := eng
	mu.Unlock()
	var stuns []string
	if e != nil {
		stuns = e.Status().STUN
	}
	if len(stuns) == 0 {
		stuns = netcheck.STUNFromURL(Server(stateDir))
	}
	rep := netcheck.Run(context.Background(), netcheck.Config{ServerSTUN: stuns, NoPublicSTUN: !publicSTUN})
	b, _ := json.Marshal(map[string]any{"report": rep, "text": rep.Text()})
	return string(b)
}

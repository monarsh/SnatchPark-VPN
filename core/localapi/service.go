// Package localapi runs one peer engine on a desktop OS and lets a local
// GUI or CLI control it over HTTP: login, up, down, status, logs, logout.
// The Windows service uses it; the Flutter desktop app is its client.
package localapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/control"
	"github.com/monarsh/snatchpark-vpn/core/engine"
)

// Config for a Service.
type Config struct {
	StatePath  string // engine state (keys, token): keep it private
	PrefsPath  string // {"want_up":bool}
	OS         string
	Version    string
	ListenPort uint16
	// Open creates the tunnel device and the router for it.
	Open func(logf func(string, ...any)) (tun.Device, engine.Router, error)
	// Logf gets each log line too (for example the Windows event log or stderr).
	Logf func(string, ...any)
	// DefaultUp: bring the tunnel up when no prefs are saved yet (Linux:
	// "spvpn login" then the service starts the tunnel, as before).
	DefaultUp bool
}

// Service owns the engine. It is safe for concurrent use.
type Service struct {
	cfg  Config
	logs *ring

	mu      sync.Mutex
	eng     *engine.Engine
	cancel  context.CancelFunc
	done    chan struct{}
	wantUp  bool
	lastErr string
}

// NewService returns a stopped service. Call Start to apply the saved prefs.
func NewService(cfg Config) *Service {
	s := &Service{cfg: cfg, logs: newRing(500)}
	s.wantUp = s.loadPrefs().WantUp
	return s
}

type prefs struct {
	WantUp bool `json:"want_up"`
}

func (s *Service) loadPrefs() prefs {
	p := prefs{WantUp: s.cfg.DefaultUp}
	if b, err := os.ReadFile(s.cfg.PrefsPath); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

// Watch starts the tunnel when the peer becomes enrolled (for example by
// "spvpn login", which writes the state file) and the user wants it up.
// It returns when ctx ends.
func (s *Service) Watch(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	waiting := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s.mu.Lock()
		idle := s.eng == nil && s.wantUp
		s.mu.Unlock()
		if !idle {
			waiting = false
			continue
		}
		if !s.enrolled() {
			if !waiting {
				s.logf("not enrolled yet: sign in (spvpn login --server URL --authkey KEY, or the app)")
				waiting = true
			}
			continue
		}
		waiting = false
		if err := s.start(); err != nil {
			s.logf("start: %v", err)
		}
	}
}

func (s *Service) savePrefs() {
	b, _ := json.Marshal(prefs{WantUp: s.wantUp})
	_ = os.MkdirAll(filepath.Dir(s.cfg.PrefsPath), 0o755)
	if err := os.WriteFile(s.cfg.PrefsPath, b, 0o644); err != nil {
		s.logf("save prefs: %v", err)
	}
}

func (s *Service) logf(f string, a ...any) {
	line := fmt.Sprintf(f, a...)
	s.logs.add(time.Now().Format("2006-01-02 15:04:05 ") + line)
	if s.cfg.Logf != nil {
		s.cfg.Logf("%s", line)
	}
}

// Start brings the tunnel up when the user left it up and the peer is enrolled.
func (s *Service) Start() {
	s.mu.Lock()
	want := s.wantUp
	s.mu.Unlock()
	if want && s.enrolled() {
		if err := s.start(); err != nil {
			s.logf("start: %v", err)
		}
	}
}

func (s *Service) enrolled() bool {
	st, err := engine.LoadState(s.cfg.StatePath)
	return err == nil && st.NodeToken != ""
}

// LoginResult is the answer to a login.
type LoginResult struct {
	PeerID   int64  `json:"peer_id"`
	Approved bool   `json:"approved"`
	Message  string `json:"message"`
}

// Login enrolls this device, then brings the tunnel up.
func (s *Service) Login(server, authKey, hostname string) (*LoginResult, error) {
	server, authKey = strings.TrimSpace(server), strings.TrimSpace(authKey)
	if server == "" || authKey == "" {
		return nil, errors.New("server and auth key are required")
	}
	if hostname == "" {
		hostname, _ = os.Hostname()
	}
	s.Down()
	ctx, c := context.WithTimeout(context.Background(), 30*time.Second)
	defer c()
	res, err := engine.Enroll(ctx, s.cfg.StatePath, server, authKey, hostname, s.cfg.OS, s.cfg.Version)
	if err != nil {
		return nil, err
	}
	s.logf("enrolled as peer %d on %s", res.PeerID, server)
	out := &LoginResult{PeerID: res.PeerID, Approved: res.Approved, Message: "approved"}
	if !res.Approved {
		out.Message = "waiting for approval: an admin must approve this peer (Peers page)"
	}
	return out, s.Up()
}

// Logout stops the tunnel and deletes the peer state.
func (s *Service) Logout() error {
	s.Down()
	err := os.Remove(s.cfg.StatePath)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	s.logf("logged out")
	return err
}

// Up starts the tunnel and keeps it up after a restart.
func (s *Service) Up() error {
	if !s.enrolled() {
		return errors.New("not enrolled: sign in first")
	}
	s.mu.Lock()
	s.wantUp = true
	s.savePrefs()
	s.mu.Unlock()
	return s.start()
}

// Down stops the tunnel and keeps it down after a restart.
func (s *Service) Down() {
	s.mu.Lock()
	s.wantUp = false
	s.savePrefs()
	s.mu.Unlock()
	s.stop()
}

// Close stops the engine but keeps the user's choice (service shutdown).
func (s *Service) Close() { s.stop() }

func (s *Service) start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.eng != nil {
		return nil
	}
	st, err := engine.LoadState(s.cfg.StatePath)
	if err != nil {
		return err
	}
	tdev, rt, err := s.cfg.Open(s.logf)
	if err != nil {
		s.lastErr = err.Error()
		return err
	}
	host := st.Hostname
	if host == "" {
		host, _ = os.Hostname()
	}
	e, err := engine.New(engine.Config{
		State: st, TUN: tdev, Router: rt, ListenPort: s.cfg.ListenPort,
		Hostname: host, OS: s.cfg.OS, Version: s.cfg.Version, Logf: s.logf,
	})
	if err != nil {
		tdev.Close()
		_ = rt.Close()
		s.lastErr = err.Error()
		return err
	}
	ctx, c := context.WithCancel(context.Background())
	s.eng, s.cancel, s.done, s.lastErr = e, c, make(chan struct{}), ""
	go func(done chan struct{}) {
		defer close(done)
		err := e.Run(ctx)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, control.ErrUnauthorized) {
			err = errors.New("the server refused this peer (deleted?): sign in again")
		}
		if err != nil {
			s.mu.Lock()
			s.lastErr = err.Error()
			s.mu.Unlock()
			s.logf("engine stopped: %v", err)
		}
	}(s.done)
	s.logf("spvpn %s: tunnel up, peer %d, server %s", s.cfg.Version, st.PeerID, st.Server)
	return nil
}

func (s *Service) stop() {
	s.mu.Lock()
	e, c, d := s.eng, s.cancel, s.done
	s.eng, s.cancel, s.done = nil, nil, nil
	s.mu.Unlock()
	if e == nil {
		return
	}
	c()
	select {
	case <-d:
	case <-time.After(5 * time.Second):
	}
	e.Close()
	s.logf("tunnel down")
}

// State is the /status answer. Status is nil while the tunnel is down.
type State struct {
	Running  bool           `json:"running"`
	Enrolled bool           `json:"enrolled"`
	WantUp   bool           `json:"want_up"`
	Error    string         `json:"error"`
	Version  string         `json:"version"`
	Server   string         `json:"server"`
	Status   *engine.Status `json:"status,omitempty"`
}

// Status returns the service state.
func (s *Service) Status() State {
	s.mu.Lock()
	e := s.eng
	out := State{Running: e != nil, WantUp: s.wantUp, Error: s.lastErr, Version: s.cfg.Version}
	s.mu.Unlock()
	if st, err := engine.LoadState(s.cfg.StatePath); err == nil {
		out.Enrolled = st.NodeToken != ""
		out.Server = st.Server
	}
	if e != nil {
		v := e.Status()
		out.Status = &v
	}
	return out
}

// Logs returns the last log lines, oldest first.
func (s *Service) Logs() []string { return s.logs.lines() }

// ring keeps the last n log lines.
type ring struct {
	mu  sync.Mutex
	buf []string
	n   int
}

func newRing(n int) *ring { return &ring{n: n} }

func (r *ring) add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, line)
	if len(r.buf) > r.n {
		r.buf = r.buf[len(r.buf)-r.n:]
	}
}

func (r *ring) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.buf...)
}

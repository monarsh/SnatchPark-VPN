// Package api serves the admin web API, the peer control API and the web UI.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/monarsh/snatchpark-vpn/server/internal/auth"
	"github.com/monarsh/snatchpark-vpn/server/internal/config"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
	"github.com/monarsh/snatchpark-vpn/server/internal/relay"
)

// Version is set by main.
var Version = "dev"

const sessionCookie = "spvpn_session"

// Server holds the shared state of the API.
type Server struct {
	cfg   config.Config
	db    *db.DB
	relay *relay.Server
	web   fs.FS

	loginLimit *auth.Limiter

	mu      sync.Mutex
	version uint64
	changed chan struct{} // closed and replaced on every change
	state   *state        // computed view for the current version
	online  map[int64]time.Time
	punch   map[int64][]int64 // peer -> peers that asked it to ping them
}

// New creates the API server.
func New(cfg config.Config, d *db.DB, r *relay.Server, web fs.FS) *Server {
	s := &Server{
		cfg: cfg, db: d, relay: r, web: web,
		loginLimit: auth.NewLimiter(10, time.Minute),
		version:    uint64(time.Now().UnixNano()),
		changed:    make(chan struct{}),
		online:     map[int64]time.Time{},
		punch:      map[int64][]int64{},
	}
	return s
}

// Handler returns the HTTP handler with all routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Public.
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	// Any signed-in user (also with a pending password change).
	mux.HandleFunc("POST /api/auth/password", s.user(s.changePassword, true))
	mux.HandleFunc("POST /api/auth/activity", s.user(s.activity, true))

	op := func(h func(http.ResponseWriter, *http.Request, *sessionUser)) http.HandlerFunc {
		return s.role(h, auth.RoleAdmin, auth.RoleOperator)
	}
	admin := func(h func(http.ResponseWriter, *http.Request, *sessionUser)) http.HandlerFunc {
		return s.role(h, auth.RoleAdmin)
	}

	mux.HandleFunc("GET /api/dashboard", op(s.dashboard))

	mux.HandleFunc("GET /api/users", admin(s.listUsers))
	mux.HandleFunc("POST /api/users", admin(s.createUser))
	mux.HandleFunc("PUT /api/users/{id}", admin(s.updateUser))
	mux.HandleFunc("POST /api/users/{id}/password", admin(s.setUserPassword))
	mux.HandleFunc("DELETE /api/users/{id}", admin(s.deleteUser))

	mux.HandleFunc("GET /api/peers", op(s.listPeers))
	mux.HandleFunc("PUT /api/peers/{id}", op(s.updatePeer))
	mux.HandleFunc("DELETE /api/peers/{id}", op(s.deletePeer))

	mux.HandleFunc("GET /api/sites", op(s.listSites))
	mux.HandleFunc("POST /api/sites", admin(s.createSite))
	mux.HandleFunc("PUT /api/sites/{id}", admin(s.updateSite))
	mux.HandleFunc("DELETE /api/sites/{id}", admin(s.deleteSite))

	mux.HandleFunc("GET /api/subnets", op(s.listSubnets))
	mux.HandleFunc("POST /api/subnets", op(s.createSubnet))
	mux.HandleFunc("PUT /api/subnets/{id}", op(s.updateSubnet))
	mux.HandleFunc("DELETE /api/subnets/{id}", op(s.deleteSubnet))

	mux.HandleFunc("GET /api/groups", op(s.listGroups))
	mux.HandleFunc("POST /api/groups", admin(s.createGroup))
	mux.HandleFunc("PUT /api/groups/{id}", admin(s.updateGroup))
	mux.HandleFunc("DELETE /api/groups/{id}", admin(s.deleteGroup))

	mux.HandleFunc("GET /api/rules", op(s.listRules))
	mux.HandleFunc("POST /api/rules", admin(s.createRule))
	mux.HandleFunc("PUT /api/rules/{id}", admin(s.updateRule))
	mux.HandleFunc("DELETE /api/rules/{id}", admin(s.deleteRule))
	mux.HandleFunc("GET /api/matrix", op(s.matrix))

	mux.HandleFunc("GET /api/authkeys", op(s.listAuthKeys))
	mux.HandleFunc("POST /api/authkeys", op(s.createAuthKey))
	mux.HandleFunc("DELETE /api/authkeys/{id}", op(s.revokeAuthKey))

	mux.HandleFunc("GET /api/audit", admin(s.listAudit))
	mux.HandleFunc("GET /api/settings", admin(s.settings))

	// Peer control API.
	mux.HandleFunc("POST /api/v1/register", s.register)
	mux.HandleFunc("POST /api/v1/poll", s.poll)
	mux.HandleFunc("POST /api/v1/callmemaybe", s.callMeMaybe)

	mux.Handle("/", s.static())

	var h http.Handler = mux
	h = securityHeaders(h)
	if bp := strings.TrimRight(s.cfg.BasePath, "/"); bp != "" {
		h = http.StripPrefix(bp, h)
	}
	return h
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	if s.web == nil {
		return http.NotFoundHandler()
	}
	fsrv := http.FileServer(http.FS(s.web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusNotFound, "Not found")
			return
		}
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") || strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fsrv.ServeHTTP(w, r)
	})
}

// ---------- change notification ----------

// bump marks the configuration as changed and wakes every poll.
func (s *Server) bump() {
	s.mu.Lock()
	s.version++
	s.state = nil
	close(s.changed)
	s.changed = make(chan struct{})
	s.mu.Unlock()
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return errors.New("bad JSON: " + err.Error())
	}
	return nil
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// clientIP returns the address of the client. A reverse proxy on the same
// machine (loopback address) may pass the real address in X-Real-IP or
// X-Forwarded-For; other senders cannot set it.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return host
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(v) != nil {
		return v
	}
	// The proxy appends the address it saw: take the last entry.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if v := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(v) != nil {
			return v
		}
	}
	return host
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": Version})
}

// RunMaintenance removes stale sessions every minute until ctx ends.
func (s *Server) RunMaintenance(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.cfg.IdleMinutes > 0 {
				cut := time.Now().Add(-time.Duration(s.cfg.IdleMinutes+2) * time.Minute).UTC().Format(time.RFC3339)
				if _, err := s.db.Exec(`DELETE FROM sessions WHERE last_seen < ?`, cut); err != nil {
					log.Printf("session cleanup: %v", err)
				}
			}
		}
	}
}

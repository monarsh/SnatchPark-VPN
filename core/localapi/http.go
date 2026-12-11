package localapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/monarsh/snatchpark-vpn/core/netcheck"
)

// TokenHeader carries the local API token.
const TokenHeader = "X-SPVPN-Token"

// DefaultAddr is the local API address on Windows.
const DefaultAddr = "127.0.0.1:41112"

// NewToken returns a random token.
func NewToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Handler serves the local API:
//
//	GET  /status   State
//	GET  /logs     {"lines":[...]}
//	POST /login    {"server","authkey","hostname"} -> LoginResult
//	POST /up, /down, /logout
//
// Each request needs the token (when token is not empty). Requests with an
// Origin header are refused, so a web page cannot call the API.
func Handler(s *Service, token string, opts ...Option) http.Handler {
	var o options
	for _, f := range opts {
		f(&o)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.Status())
	})
	// GET /netcheck?public=0 checks the network (UDP, NAT type, port
	// mapping, IPv6). It takes about 5 seconds. public=0 skips third-party
	// STUN servers.
	mux.HandleFunc("GET /netcheck", func(w http.ResponseWriter, r *http.Request) {
		rep := netcheck.Run(r.Context(), netcheck.Config{
			ServerSTUN:   STUNServers(s.Status()),
			NoPublicSTUN: r.URL.Query().Get("public") == "0",
		})
		writeJSON(w, http.StatusOK, map[string]any{"report": rep, "text": rep.Text()})
	})
	mux.HandleFunc("GET /logs", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"lines": s.Logs()})
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Server   string `json:"server"`
			AuthKey  string `json:"authkey"`
			Hostname string `json:"hostname"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("bad JSON"))
			return
		}
		res, err := s.Login(in.Server, in.AuthKey, in.Hostname)
		if err != nil && res == nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err != nil {
			res.Message += " (tunnel: " + err.Error() + ")"
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /up", func(w http.ResponseWriter, _ *http.Request) {
		if err := s.Up(); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /down", func(w http.ResponseWriter, _ *http.Request) {
		s.Down()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, _ *http.Request) {
		if err := s.Logout(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			writeErr(w, http.StatusForbidden, errors.New("browser requests are not allowed"))
			return
		}
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(token)) != 1 {
			writeErr(w, http.StatusUnauthorized, errors.New("bad or missing token"))
			return
		}
		if o.authorize != nil {
			if err := o.authorize(r, r.Method != http.MethodGet); err != nil {
				writeErr(w, http.StatusForbidden, err)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// Option changes the Handler.
type Option func(*options)

type options struct {
	authorize func(r *http.Request, write bool) error
}

// WithAuthorize checks each request. write is true for requests that change
// the tunnel (login, up, down, logout). An error answers 403 with its text.
func WithAuthorize(f func(r *http.Request, write bool) error) Option {
	return func(o *options) { o.authorize = f }
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// Serve listens on ln until ctx ends.
func Serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	err := srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Client calls a local API.
type Client struct {
	Base  string // for example http://127.0.0.1:41112
	Token string
	HTTP  *http.Client
}

// Do sends a request and decodes the JSON answer into out (when not nil).
func (c *Client) Do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.Base, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set(TokenHeader, c.Token)
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("service not running? (%v)", err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode != http.StatusOK {
		var e struct{ Error string }
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("%s %s: %s", method, path, res.Status)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

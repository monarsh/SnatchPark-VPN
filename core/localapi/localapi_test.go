package localapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/engine"
)

func newTestService(t *testing.T) *Service {
	dir := t.TempDir()
	return NewService(Config{
		StatePath: filepath.Join(dir, "private", "state.json"),
		PrefsPath: filepath.Join(dir, "prefs.json"),
		OS:        "test", Version: "1.2.3",
		Open: func(func(string, ...any)) (tun.Device, engine.Router, error) {
			return nil, nil, errors.New("no tunnel in tests")
		},
	})
}

func TestTokenAndOrigin(t *testing.T) {
	srv := httptest.NewServer(Handler(newTestService(t), "secret"))
	defer srv.Close()
	get := func(token, origin string) int {
		req, _ := http.NewRequest("GET", srv.URL+"/status", nil)
		if token != "" {
			req.Header.Set(TokenHeader, token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := get("", ""); c != http.StatusUnauthorized {
		t.Fatalf("no token: %d", c)
	}
	if c := get("wrong", ""); c != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", c)
	}
	if c := get("secret", "http://evil.example"); c != http.StatusForbidden {
		t.Fatalf("origin: %d", c)
	}
	if c := get("secret", ""); c != http.StatusOK {
		t.Fatalf("good token: %d", c)
	}
}

func TestNotEnrolled(t *testing.T) {
	s := newTestService(t)
	srv := httptest.NewServer(Handler(s, "tok"))
	defer srv.Close()
	c := &Client{Base: srv.URL, Token: "tok"}
	var st State
	if err := c.Do("GET", "/status", nil, &st); err != nil {
		t.Fatal(err)
	}
	if st.Running || st.Enrolled || st.Version != "1.2.3" || st.Status != nil {
		t.Fatalf("state: %+v", st)
	}
	if err := c.Do("POST", "/up", nil, nil); err == nil || !strings.Contains(err.Error(), "not enrolled") {
		t.Fatalf("up: %v", err)
	}
	if err := c.Do("POST", "/login", map[string]string{"server": "", "authkey": ""}, nil); err == nil {
		t.Fatal("login without key must fail")
	}
	if err := c.Do("POST", "/down", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Do("POST", "/logout", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPrefsKept(t *testing.T) {
	s := newTestService(t)
	s.mu.Lock()
	s.wantUp = true
	s.savePrefs()
	s.mu.Unlock()
	s2 := NewService(s.cfg)
	if !s2.Status().WantUp {
		t.Fatal("want_up not kept")
	}
	s2.Down()
	if NewService(s.cfg).Status().WantUp {
		t.Fatal("down not kept")
	}
}

func TestRing(t *testing.T) {
	r := newRing(3)
	for _, l := range []string{"a", "b", "c", "d"} {
		r.add(l)
	}
	if got := strings.Join(r.lines(), ""); got != "bcd" {
		t.Fatalf("ring: %q", got)
	}
}

func TestAuthorizeAndDefaultUp(t *testing.T) {
	s := newTestService(t)
	h := Handler(s, "", WithAuthorize(func(_ *http.Request, write bool) error {
		if write {
			return errors.New("read only")
		}
		return nil
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	c := &Client{Base: srv.URL}
	if err := c.Do("GET", "/status", nil, nil); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := c.Do("POST", "/down", nil, nil); err == nil || err.Error() != "read only" {
		t.Fatalf("write: %v", err)
	}
	cfg := s.cfg
	cfg.DefaultUp = true
	if !NewService(cfg).Status().WantUp {
		t.Fatal("DefaultUp without prefs")
	}
}

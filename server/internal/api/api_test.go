package api

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/monarsh/snatchpark-vpn/pkg/proto"
	"github.com/monarsh/snatchpark-vpn/server/internal/config"
	"github.com/monarsh/snatchpark-vpn/server/internal/db"
)

func key() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func (c *client) do(method, path string, body any, csrf bool, token string) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	if csrf {
		req.Header.Set("X-SP-Request", "1")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestAdminAndPeerFlow(t *testing.T) {
	cfg := config.Default()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := New(cfg, d, nil, nil)
	if err := s.SeedAdmin(); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: ts.URL, c: &http.Client{Jar: jar}}

	// Login without the CSRF header is refused.
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin"}, false, ""); code != 403 {
		t.Fatalf("login without header: %d", code)
	}
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "wrong"}, true, ""); code != 401 {
		t.Fatalf("bad password: %d", code)
	}
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin"}, true, ""); code != 200 {
		t.Fatalf("login: %d", code)
	}
	// The seeded password must be changed first.
	if code, body := c.do("GET", "/api/peers", nil, true, ""); code != 403 || body["error"] != "Password change required" {
		t.Fatalf("before change: %d %v", code, body)
	}
	if code, _ := c.do("POST", "/api/auth/password", map[string]string{"current_password": "admin", "new_password": "new-admin-pass"}, true, ""); code != 200 {
		t.Fatalf("change password: %d", code)
	}

	// Two sites with the same LAN get different mapped ranges.
	_, a := c.do("POST", "/api/sites", map[string]any{"name": "System A"}, true, "")
	_, b := c.do("POST", "/api/sites", map[string]any{"name": "System B"}, true, "")
	_, sa := c.do("POST", "/api/subnets", map[string]any{"site_id": a["id"], "real_cidr": "10.0.0.0/8"}, true, "")
	_, sb := c.do("POST", "/api/subnets", map[string]any{"site_id": b["id"], "real_cidr": "10.0.0.0/8"}, true, "")
	if sa["mapped_cidr"] == nil || sa["mapped_cidr"] == sb["mapped_cidr"] {
		t.Fatalf("mapped: %v %v", sa, sb)
	}
	// The same LAN twice in one site is refused.
	if code, _ := c.do("POST", "/api/subnets", map[string]any{"site_id": a["id"], "real_cidr": "10.1.0.0/16"}, true, ""); code != 400 {
		t.Fatalf("overlapping subnet in one site: %d", code)
	}

	// Enroll a peer with a one-use key; it waits for approval.
	_, k := c.do("POST", "/api/authkeys", map[string]any{"reusable": false}, true, "")
	reg := proto.RegisterRequest{AuthKey: k["key"].(string), NodeKey: key(), DiscoKey: key(), Hostname: "Car Unit 1", OS: "android"}
	code, r := c.do("POST", "/api/v1/register", reg, false, "")
	if code != 200 || r["approved"] != false {
		t.Fatalf("register: %d %v", code, r)
	}
	reg.NodeKey = key()
	if code, _ := c.do("POST", "/api/v1/register", reg, false, ""); code != 401 {
		t.Fatalf("one-use key used twice: %d", code)
	}
	token := r["node_token"].(string)
	code, nm := c.do("POST", "/api/v1/poll", proto.PollRequest{Endpoints: []string{"192.0.2.10:41641", "bad"}}, false, token)
	if code != 200 || nm["approved"] != false {
		t.Fatalf("poll: %d %v", code, nm)
	}
	if code, _ := c.do("POST", "/api/v1/poll", proto.PollRequest{}, false, "wrong"); code != 401 {
		t.Fatalf("poll with bad token: %d", code)
	}

	// Approve it; the next poll gets an address.
	id := r["peer_id"].(float64)
	if code, _ := c.do("PUT", "/api/peers/"+itoa(id), map[string]any{"approved": true}, true, ""); code != 200 {
		t.Fatalf("approve: %d", code)
	}
	_, nm = c.do("POST", "/api/v1/poll", proto.PollRequest{Version: uint64(nm["version"].(float64))}, false, token)
	self := nm["self"].(map[string]any)
	if nm["approved"] != true || self["overlay_ip"] != "100.64.0.2" || self["name"] != "car-unit-1" {
		t.Fatalf("netmap: %v", nm)
	}

	// An operator cannot manage users.
	c.do("POST", "/api/users", map[string]any{"username": "op", "password": "operator-pass", "role": "operator"}, true, "")
	jar2, _ := cookiejar.New(nil)
	op := &client{t: t, base: ts.URL, c: &http.Client{Jar: jar2}}
	op.do("POST", "/api/auth/login", map[string]string{"username": "op", "password": "operator-pass"}, true, "")
	if code, _ := op.do("GET", "/api/users", nil, true, ""); code != 403 {
		t.Fatalf("operator users: %d", code)
	}
	if code, _ := op.do("GET", "/api/peers", nil, true, ""); code != 200 {
		t.Fatalf("operator peers: %d", code)
	}
}

func itoa(f float64) string {
	b, _ := json.Marshal(int64(f))
	return string(b)
}

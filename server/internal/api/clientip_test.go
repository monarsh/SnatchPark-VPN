package api

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		remote, realIP, xff, want string
	}{
		{"203.0.113.5:1234", "", "", "203.0.113.5"},
		// Headers from a non-proxy client are ignored.
		{"203.0.113.5:1234", "198.51.100.1", "198.51.100.2", "203.0.113.5"},
		// A proxy on the same machine passes the real address.
		{"127.0.0.1:5555", "198.51.100.1", "", "198.51.100.1"},
		{"127.0.0.1:5555", "", "10.0.0.9, 198.51.100.2", "198.51.100.2"},
		{"[::1]:5555", "", "198.51.100.3", "198.51.100.3"},
		{"127.0.0.1:5555", "not-an-ip", "", "127.0.0.1"},
		{"127.0.0.1:5555", "", "", "127.0.0.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.realIP != "" {
			r.Header.Set("X-Real-IP", c.realIP)
		}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("remote %s real %q xff %q: got %s, want %s", c.remote, c.realIP, c.xff, got, c.want)
		}
	}
}

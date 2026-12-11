package api

import (
	"slices"
	"testing"
)

func TestValidEndpoints(t *testing.T) {
	got := validEndpoints([]string{
		"203.0.113.5:41641", "[2001:db8::5]:41641", "[fd00::5]:41641",
		"[fe80::1%eth0]:41641", "[fe80::1]:41641", "[::1]:41641", "[::ffff:192.0.2.1]:41641",
		"203.0.113.5:0", "bad", "203.0.113.5:41641",
	})
	want := []string{"203.0.113.5:41641", "[2001:db8::5]:41641", "[fd00::5]:41641"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

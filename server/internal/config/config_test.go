package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(p, []byte("listen: \":9000\"\nmapped_pools: [\"100.96.0.0/11\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPVPN_DB_PATH", "/data/x.db")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":9000" || c.DBPath != "/data/x.db" || len(c.MappedPools) != 1 {
		t.Fatalf("%+v", c)
	}
	if err := os.WriteFile(p, []byte("mapped_pools: [\"100.64.0.0/10\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("pool overlapping the overlay accepted")
	}
}

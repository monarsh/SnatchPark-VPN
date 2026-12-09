// Package config loads the server configuration file.
package config

import (
	"fmt"
	"net/netip"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the server configuration.
type Config struct {
	// HTTP listener for the web UI and the API.
	Listen  string `yaml:"listen"`
	TLSCert string `yaml:"tls_cert"`
	TLSKey  string `yaml:"tls_key"`
	// URL path prefix when served behind a proxy, for example "/vpn". Empty = root.
	BasePath string `yaml:"base_path"`

	DBPath string `yaml:"db_path"`

	// Overlay address range for peers.
	OverlayCIDR string `yaml:"overlay_cidr"`
	// Pools for mapped site subnets, tried in order.
	MappedPools []string `yaml:"mapped_pools"`

	// STUN and TURN on one UDP port.
	STUNListen   string `yaml:"stun_listen"`
	TURNEnabled  bool   `yaml:"turn_enabled"`
	TURNPublicIP string `yaml:"turn_public_ip"` // address peers use to reach the relay
	TURNRealm    string `yaml:"turn_realm"`
	TURNSecret   string `yaml:"turn_secret"` // empty = random at start
	TURNMinPort  int    `yaml:"turn_min_port"`
	TURNMaxPort  int    `yaml:"turn_max_port"`
	// Host or IP that peers use for STUN/TURN. Default = turn_public_ip.
	PublicHost string `yaml:"public_host"`

	// Admin sign-out after this many idle minutes (0 = off).
	IdleMinutes int `yaml:"idle_minutes"`
	// Peers enrolled with a key are approved without an admin.
	AutoApprove bool `yaml:"auto_approve"`
}

// Default returns a configuration that works for a local test.
func Default() Config {
	return Config{
		Listen:      ":8080",
		DBPath:      "spvpn.db",
		OverlayCIDR: "100.64.0.0/16",
		MappedPools: []string{"100.96.0.0/11", "240.0.0.0/4"},
		STUNListen:  ":3478",
		TURNEnabled: true,
		TURNRealm:   "snatchpark",
		TURNMinPort: 49160,
		TURNMaxPort: 49360,
		IdleMinutes: 30,
	}
}

// Load reads a YAML file over the defaults.
func Load(path string) (Config, error) {
	c := Default()
	if path == "" {
		c.applyEnv()
		return c, c.Validate()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	c.applyEnv()
	return c, c.Validate()
}

// applyEnv lets containers override a few settings.
func (c *Config) applyEnv() {
	for env, dst := range map[string]*string{
		"SPVPN_DB_PATH":        &c.DBPath,
		"SPVPN_LISTEN":         &c.Listen,
		"SPVPN_TURN_PUBLIC_IP": &c.TURNPublicIP,
		"SPVPN_PUBLIC_HOST":    &c.PublicHost,
	} {
		if v := os.Getenv(env); v != "" {
			*dst = v
		}
	}
}

// Validate checks the address ranges.
func (c Config) Validate() error {
	ov, err := netip.ParsePrefix(c.OverlayCIDR)
	if err != nil {
		return fmt.Errorf("overlay_cidr: %w", err)
	}
	for _, p := range c.MappedPools {
		mp, err := netip.ParsePrefix(p)
		if err != nil {
			return fmt.Errorf("mapped_pools: %w", err)
		}
		if mp.Overlaps(ov) {
			return fmt.Errorf("mapped pool %s overlaps overlay_cidr %s", mp, ov)
		}
	}
	return nil
}

// Overlay returns the parsed overlay range.
func (c Config) Overlay() netip.Prefix {
	return netip.MustParsePrefix(c.OverlayCIDR).Masked()
}

// Pools returns the parsed mapped pools.
func (c Config) Pools() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range c.MappedPools {
		out = append(out, netip.MustParsePrefix(p).Masked())
	}
	return out
}

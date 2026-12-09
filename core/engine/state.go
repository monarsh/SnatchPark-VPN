package engine

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/crypto/curve25519"
)

// State is what a peer keeps on disk.
type State struct {
	Server       string `json:"server"`
	PeerID       int64  `json:"peer_id"`
	NodeToken    string `json:"node_token"`
	PrivateKey   string `json:"private_key"`   // WireGuard, base64
	DiscoPrivate string `json:"disco_private"` // NaCl box, base64
	Hostname     string `json:"hostname,omitempty"`
}

// NewPrivateKey returns a clamped curve25519 private key, base64.
func NewPrivateKey() string {
	var k [32]byte
	if _, err := rand.Read(k[:]); err != nil {
		panic(err)
	}
	k[0] &= 248
	k[31] = (k[31] & 127) | 64
	return base64.StdEncoding.EncodeToString(k[:])
}

// PublicKey returns the public key of a base64 private key, base64.
func PublicKey(priv string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(priv)
	if err != nil || len(b) != 32 {
		return "", errors.New("bad private key")
	}
	pub, err := curve25519.X25519(b, curve25519.Basepoint)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(pub), nil
}

// B64ToHex converts a base64 key to hex (the WireGuard UAPI form).
func B64ToHex(k string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(k)
	if err != nil || len(b) != 32 {
		return "", errors.New("bad key")
	}
	return hex.EncodeToString(b), nil
}

// LoadState reads the state file. A missing file gives an empty state.
func LoadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// SaveState writes the state file (mode 0600).
func SaveState(path string, s *State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// EnsureKeys creates missing keys.
func (s *State) EnsureKeys() {
	if s.PrivateKey == "" {
		s.PrivateKey = NewPrivateKey()
	}
	if s.DiscoPrivate == "" {
		s.DiscoPrivate = NewPrivateKey()
	}
}

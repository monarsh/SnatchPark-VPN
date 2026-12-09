// Package relay runs the STUN server and the TURN relay on one UDP port.
//
// STUN binding requests are answered without credentials. TURN allocations
// need short-lived credentials (TURN REST style) that the control server gives
// to each peer in its netmap. The relay only forwards to other allocations on
// this server (relay to relay), so it cannot be used to reach other hosts.
package relay

import (
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	"github.com/pion/turn/v4"
)

// Config for the relay.
type Config struct {
	Listen   string // ":3478"
	PublicIP string // IP given to peers as the relayed address
	Realm    string
	Secret   string
	MinPort  int
	MaxPort  int
	TURN     bool // false = STUN only
}

// Server is a running STUN/TURN server.
type Server struct {
	cfg  Config
	srv  *turn.Server
	conn net.PacketConn
}

// Start listens and serves.
func Start(cfg Config) (*Server, error) {
	conn, err := net.ListenPacket("udp4", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("stun/turn listen %s: %w", cfg.Listen, err)
	}
	relayIP := net.ParseIP(cfg.PublicIP)
	if relayIP == nil {
		relayIP = net.IPv4(127, 0, 0, 1)
	}
	pcc := turn.PacketConnConfig{
		PacketConn: conn,
		RelayAddressGenerator: &turn.RelayAddressGeneratorPortRange{
			RelayAddress: relayIP,
			Address:      "0.0.0.0",
			MinPort:      uint16(cfg.MinPort),
			MaxPort:      uint16(cfg.MaxPort),
		},
		// Relay to relay only: the peer address must be this server.
		PermissionHandler: func(_ net.Addr, peerIP net.IP) bool {
			return peerIP.Equal(relayIP)
		},
	}
	auth := turn.LongTermTURNRESTAuthHandler(cfg.Secret, nil)
	if !cfg.TURN {
		auth = func(string, string, net.Addr) ([]byte, bool) { return nil, false }
	}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:             cfg.Realm,
		AuthHandler:       auth,
		PacketConnConfigs: []turn.PacketConnConfig{pcc},
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	log.Printf("stun/turn: listening on %s, relay address %s, ports %d-%d, turn=%v",
		conn.LocalAddr(), relayIP, cfg.MinPort, cfg.MaxPort, cfg.TURN)
	return &Server{cfg: cfg, srv: srv, conn: conn}, nil
}

// Port returns the UDP port in use.
func (s *Server) Port() int {
	return s.conn.LocalAddr().(*net.UDPAddr).Port
}

// Allocations returns the number of active TURN allocations.
func (s *Server) Allocations() int {
	return s.srv.AllocationCount()
}

// Credentials returns a username and password valid for ttl.
func (s *Server) Credentials(peerID int64, ttl time.Duration) (string, string) {
	u, p, err := turn.GenerateLongTermTURNRESTCredentials(s.cfg.Secret, strconv.FormatInt(peerID, 10), ttl)
	if err != nil {
		return "", ""
	}
	return u, p
}

// Close stops the server.
func (s *Server) Close() error {
	return s.srv.Close()
}

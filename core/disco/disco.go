// Package disco encodes the path discovery messages (ping and pong) that
// peers send to each other for UDP hole punching. Messages are sealed with
// NaCl box between the peers' disco keys, so only a real peer can answer.
package disco

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/netip"

	"golang.org/x/crypto/nacl/box"
)

// Magic starts every disco packet. WireGuard packets start with 1..4 and
// three zero bytes, and STUN packets with 0x00/0x01, so they never match.
var Magic = []byte("SPDSC\x01")

// Message types.
const (
	TypePing = 1
	TypePong = 2
)

// Key is a 32-byte public or private key.
type Key [32]byte

// String returns the base64 form.
func (k Key) String() string { return base64.StdEncoding.EncodeToString(k[:]) }

// ParseKey reads a base64 key.
func ParseKey(s string) (Key, error) {
	var k Key
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return k, errors.New("bad key")
	}
	copy(k[:], b)
	return k, nil
}

// NewKeyPair returns a new disco key pair.
func NewKeyPair() (pub, priv Key) {
	p, s, err := box.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return *p, *s
}

// Public returns the public key of priv.
func Public(priv Key) Key {
	var pub [32]byte
	curve25519ScalarBaseMult(&pub, (*[32]byte)(&priv))
	return pub
}

// Message is a decoded ping or pong.
type Message struct {
	Type uint8
	TxID [12]byte
	// Ping: the sender's WireGuard key. Pong: unused.
	NodeKey Key
	// Pong: the address the ping came from, as seen by the answering peer.
	Observed netip.AddrPort
}

// IsDisco reports whether b looks like a disco packet.
func IsDisco(b []byte) bool {
	return len(b) > len(Magic)+32+24 && bytes.Equal(b[:len(Magic)], Magic)
}

// Seal encodes and encrypts m from sender (priv/pub) to receiver.
func Seal(m Message, senderPub, senderPriv, receiver Key) []byte {
	payload := make([]byte, 0, 1+12+32+18)
	payload = append(payload, m.Type)
	payload = append(payload, m.TxID[:]...)
	switch m.Type {
	case TypePing:
		payload = append(payload, m.NodeKey[:]...)
	case TypePong:
		// IPv4: 4 address bytes + port (6 bytes, as in older versions).
		// IPv6: 16 address bytes + port (18 bytes). Older peers have no IPv6
		// socket, so they never get an IPv6 pong.
		ip := m.Observed.Addr().Unmap()
		if ip.Is4() {
			a := ip.As4()
			payload = append(payload, a[:]...)
		} else {
			a := ip.As16()
			payload = append(payload, a[:]...)
		}
		payload = append(payload, byte(m.Observed.Port()>>8), byte(m.Observed.Port()))
	}
	var nonce [24]byte
	_, _ = rand.Read(nonce[:])
	out := make([]byte, 0, len(Magic)+32+24+len(payload)+box.Overhead)
	out = append(out, Magic...)
	out = append(out, senderPub[:]...)
	out = append(out, nonce[:]...)
	return box.Seal(out, payload, &nonce, (*[32]byte)(&receiver), (*[32]byte)(&senderPriv))
}

// Sender returns the sender's public disco key of a packet.
func Sender(b []byte) Key {
	var k Key
	copy(k[:], b[len(Magic):len(Magic)+32])
	return k
}

// Open decrypts a packet from sender with our private key.
func Open(b []byte, sender, priv Key) (Message, error) {
	var m Message
	off := len(Magic) + 32
	var nonce [24]byte
	copy(nonce[:], b[off:off+24])
	payload, ok := box.Open(nil, b[off+24:], &nonce, (*[32]byte)(&sender), (*[32]byte)(&priv))
	if !ok || len(payload) < 13 {
		return m, errors.New("disco: cannot open")
	}
	m.Type = payload[0]
	copy(m.TxID[:], payload[1:13])
	rest := payload[13:]
	switch m.Type {
	case TypePing:
		if len(rest) < 32 {
			return m, errors.New("disco: short ping")
		}
		copy(m.NodeKey[:], rest[:32])
	case TypePong:
		if len(rest) < 6 {
			return m, errors.New("disco: short pong")
		}
		if len(rest) >= 18 {
			m.Observed = netip.AddrPortFrom(netip.AddrFrom16([16]byte(rest[:16])), uint16(rest[16])<<8|uint16(rest[17]))
		} else {
			m.Observed = netip.AddrPortFrom(netip.AddrFrom4([4]byte(rest[:4])), uint16(rest[4])<<8|uint16(rest[5]))
		}
	default:
		return m, errors.New("disco: unknown type")
	}
	return m, nil
}

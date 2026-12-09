package magicsock

import (
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/pion/turn/v4"

	"github.com/monarsh/snatchpark-vpn/core/disco"
	"github.com/monarsh/snatchpark-vpn/pkg/proto"
)

// relayState is one TURN allocation.
type relayState struct {
	info   proto.TURNInfo
	sock   net.PacketConn
	client *turn.Client
	conn   net.PacketConn
	addr   netip.AddrPort
	once   sync.Once
}

func (r *relayState) write(b []byte, to netip.AddrPort) {
	_, _ = r.conn.WriteTo(b, net.UDPAddrFromAddrPort(to))
}

func (r *relayState) close() {
	r.once.Do(func() {
		_ = r.conn.Close()
		r.client.Close()
		_ = r.sock.Close()
	})
}

// RelayAddr returns our relayed address, or "".
func (c *Conn) RelayAddr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.relay == nil {
		return ""
	}
	return c.relay.addr.String()
}

// SetTURN sets the relay server and credentials. A new allocation is made when
// the server changes or the current one failed.
func (c *Conn) SetTURN(info *proto.TURNInfo) {
	c.mu.Lock()
	old := c.relay
	if info == nil {
		c.turnInfo = nil
		c.relay = nil
		c.mu.Unlock()
		if old != nil {
			old.close()
			c.endpointsMaybeChanged()
		}
		return
	}
	cp := *info
	c.turnInfo = &cp
	same := old != nil && old.info.Addr == info.Addr
	c.mu.Unlock()
	if !same {
		go c.startRelay()
	}
}

func (c *Conn) startRelay() {
	c.mu.Lock()
	if c.turnInfo == nil {
		c.mu.Unlock()
		return
	}
	info := *c.turnInfo
	c.turnTried = time.Now()
	old := c.relay
	c.relay = nil
	c.mu.Unlock()
	if old != nil {
		old.close()
	}

	sock, err := c.opt.ListenPacket("udp4", ":0")
	if err != nil {
		c.opt.Logf("relay: socket: %v", err)
		return
	}
	client, err := turn.NewClient(&turn.ClientConfig{
		STUNServerAddr: info.Addr,
		TURNServerAddr: info.Addr,
		Username:       info.Username,
		Password:       info.Password,
		Realm:          info.Realm,
		Conn:           sock,
	})
	if err != nil {
		c.opt.Logf("relay: client: %v", err)
		sock.Close()
		return
	}
	if err := client.Listen(); err != nil {
		c.opt.Logf("relay: listen: %v", err)
		client.Close()
		sock.Close()
		return
	}
	rc, err := client.Allocate()
	if err != nil {
		c.opt.Logf("relay: allocate on %s: %v", info.Addr, err)
		client.Close()
		sock.Close()
		return
	}
	ua, _ := rc.LocalAddr().(*net.UDPAddr)
	if ua == nil {
		rc.Close()
		client.Close()
		sock.Close()
		return
	}
	ap := ua.AddrPort()
	ap = netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
	// Every peer relay address is on the same server IP: one permission covers all.
	if err := client.CreatePermission(&net.UDPAddr{IP: ua.IP}); err != nil {
		c.opt.Logf("relay: permission: %v", err)
	}
	r := &relayState{info: info, sock: sock, client: client, conn: rc, addr: ap}
	c.mu.Lock()
	if c.turnInfo == nil || c.turnInfo.Addr != info.Addr || c.relay != nil {
		c.mu.Unlock()
		r.close()
		return
	}
	c.relay = r
	c.mu.Unlock()
	c.opt.Logf("relay: allocated %s on %s", ap, info.Addr)
	go c.readRelay(r)
	c.endpointsMaybeChanged()
}

func (c *Conn) readRelay(r *relayState) {
	buf := make([]byte, 65535)
	for {
		n, from, err := r.conn.ReadFrom(buf)
		if err != nil {
			c.mu.Lock()
			if c.relay == r {
				c.relay = nil
			}
			c.mu.Unlock()
			r.close()
			c.opt.Logf("relay: allocation closed: %v", err)
			c.endpointsMaybeChanged()
			return
		}
		ua, ok := from.(*net.UDPAddr)
		if !ok {
			continue
		}
		src := ua.AddrPort()
		src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
		b := buf[:n]
		if disco.IsDisco(b) {
			c.handleDisco(b, src, true)
			continue
		}
		pkt := rxPacket{b: append([]byte(nil), b...), ep: c.endpointFor(src, true)}
		select {
		case c.relayRecv <- pkt:
		default: // queue full: drop
		}
	}
}

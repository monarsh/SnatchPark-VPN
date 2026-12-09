package mobile

import (
	"errors"
	"os"
	"sync"

	"golang.org/x/sys/unix"
	"golang.zx2c4.com/wireguard/tun"
)

const tunMTU = 1280

var errTUNClosed = errors.New("tun closed")

// fdTUN is a tun.Device on a file descriptor from the OS (Android
// VpnService, Apple utun). The OS gives a new descriptor when the routes change, so the
// descriptor can be swapped while WireGuard reads. Read waits until the
// first descriptor arrives.
type fdTUN struct {
	hdr    int // 4 on Apple utun: each packet starts with the address family
	mu     sync.Mutex
	cond   *sync.Cond
	file   *os.File
	gen    int
	closed bool
	events chan tun.Event
}

// Address family values in the utun header (Darwin).
const (
	afInet  = 2
	afInet6 = 30
)

func newFDTUN(hdr int) *fdTUN {
	t := &fdTUN{hdr: hdr, events: make(chan tun.Event, 4)}
	t.cond = sync.NewCond(&t.mu)
	return t
}

// Set swaps in a new descriptor and closes the old one.
func (t *fdTUN) Set(fd int) error {
	if err := unix.SetNonblock(fd, true); err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "spvpn-tun")
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		f.Close()
		return errTUNClosed
	}
	old := t.file
	first := old == nil
	t.file = f
	t.gen++
	t.cond.Broadcast()
	t.mu.Unlock()
	if old != nil {
		old.Close() // a Read blocked on it returns and moves to the new file
	}
	if first {
		t.events <- tun.EventUp
	}
	return nil
}

func (t *fdTUN) current() (*os.File, int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.file == nil && !t.closed {
		t.cond.Wait()
	}
	if t.closed {
		return nil, 0, errTUNClosed
	}
	return t.file, t.gen, nil
}

func (t *fdTUN) swapped(gen int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.closed && t.gen != gen
}

func (t *fdTUN) File() *os.File {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.file
}

func (t *fdTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	for {
		f, gen, err := t.current()
		if err != nil {
			return 0, os.ErrClosed
		}
		n, err := f.Read(bufs[0][offset-t.hdr:])
		if err == nil {
			if n <= t.hdr {
				continue
			}
			sizes[0] = n - t.hdr
			return 1, nil
		}
		if t.swapped(gen) {
			continue
		}
		return 0, err
	}
}

func (t *fdTUN) Write(bufs [][]byte, offset int) (int, error) {
	f, gen, err := t.current()
	if err != nil {
		return 0, os.ErrClosed
	}
	for i, b := range bufs {
		if t.hdr > 0 {
			af := byte(afInet)
			if len(b) > offset && b[offset]>>4 == 6 {
				af = afInet6
			}
			copy(b[offset-4:offset], []byte{0, 0, 0, af})
		}
		if _, err := f.Write(b[offset-t.hdr:]); err != nil {
			if !t.swapped(gen) {
				return i, err
			}
			// Swapped: drop this packet; the next ones use the new file.
			if f, gen, err = t.current(); err != nil {
				return i, os.ErrClosed
			}
		}
	}
	return len(bufs), nil
}

func (t *fdTUN) MTU() (int, error)        { return tunMTU, nil }
func (t *fdTUN) Name() (string, error)    { return "spvpn", nil }
func (t *fdTUN) Events() <-chan tun.Event { return t.events }
func (t *fdTUN) BatchSize() int           { return 1 }

func (t *fdTUN) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	f := t.file
	t.file = nil
	t.cond.Broadcast()
	t.mu.Unlock()
	if f != nil {
		f.Close()
	}
	close(t.events)
	return nil
}

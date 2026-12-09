package engine

import (
	"os"
	"sync/atomic"

	"golang.zx2c4.com/wireguard/tun"

	"github.com/monarsh/snatchpark-vpn/core/filter"
	"github.com/monarsh/snatchpark-vpn/core/sitenat"
)

// wrapTUN puts the site NAT and the packet filter between the OS and WireGuard.
//
// Read (OS -> tunnel): real source -> mapped source, then remember the flow.
// Write (tunnel -> OS): drop what the rules do not allow, then mapped
// destination -> real destination.
type wrapTUN struct {
	inner   tun.Device
	filter  *filter.Filter
	nat     *sitenat.NAT
	dropped atomic.Uint64
	rx, tx  atomic.Uint64
}

func (w *wrapTUN) File() *os.File           { return w.inner.File() }
func (w *wrapTUN) MTU() (int, error)        { return w.inner.MTU() }
func (w *wrapTUN) Name() (string, error)    { return w.inner.Name() }
func (w *wrapTUN) Events() <-chan tun.Event { return w.inner.Events() }
func (w *wrapTUN) Close() error             { return w.inner.Close() }
func (w *wrapTUN) BatchSize() int           { return w.inner.BatchSize() }

func (w *wrapTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	n, err := w.inner.Read(bufs, sizes, offset)
	for i := 0; i < n; i++ {
		pkt := bufs[i][offset : offset+sizes[i]]
		if len(pkt) == 0 || pkt[0]>>4 != 4 {
			sizes[i] = 0 // IPv6 is not used in the overlay
			continue
		}
		w.nat.Outbound(pkt)
		w.filter.Track(pkt)
		w.tx.Add(uint64(len(pkt)))
	}
	return n, err
}

func (w *wrapTUN) Write(bufs [][]byte, offset int) (int, error) {
	keep := bufs[:0:0]
	for _, b := range bufs {
		pkt := b[offset:]
		if !w.filter.Allow(pkt) {
			w.dropped.Add(1)
			continue
		}
		w.nat.Inbound(pkt)
		w.rx.Add(uint64(len(pkt)))
		keep = append(keep, b)
	}
	if len(keep) > 0 {
		if _, err := w.inner.Write(keep, offset); err != nil {
			return 0, err
		}
	}
	return len(bufs), nil
}

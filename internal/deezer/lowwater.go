package deezer

import (
	"context"
	"io"
	"net"
	"net/http/httptrace"
	"sync/atomic"
	"syscall"
)

// A body's socket wakes its reader for every arrival, a few hundred times for one track's
// download. Where the system has a receive low-water mark (lowwater_linux.go), the socket of a
// stream's body wakes it only once a batch is waiting: about one wake per batch.
const (
	// lowWaterBatch is the largest mark, and the mark is at most a quarter of the socket's
	// receive buffer, so it never holds back the TCP window.
	lowWaterBatch = 256 << 10
	// lowWaterHead is how much of a body arrives as it comes before batching starts: the
	// decoder's start margin, so a track starts as soon as before.
	lowWaterHead = 256 << 10
	// lowWaterSlack is how far the mark stays under the bytes the body still owes. The count of
	// bytes owed includes what the transport has read but not handed on: a TLS record or two
	// (16 KB each), an HTTP/2 frame (16 KB, Transport) and a 4 KB buffer, so near the end the
	// socket receives less than is owed.
	lowWaterSlack = 128 << 10
	// lowWaterMin is the smallest mark worth setting: under it the body arrives as it comes.
	lowWaterMin = 16 << 10
	// lowWaterRecheck is how often the mark is set again as the receive buffer grows.
	lowWaterRecheck = 1 << 20
)

// setMark sets a socket's mark (setLowWater; tests record the calls instead).
var setMark = setLowWater

// connTrace records the connection a request went out on.
type connTrace struct{ c atomic.Pointer[net.Conn] }

func (t *connTrace) with(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(i httptrace.GotConnInfo) { t.c.Store(&i.Conn) },
	})
}

func (t *connTrace) conn() net.Conn {
	if c := t.c.Load(); c != nil {
		return *c
	}
	return nil
}

// lowWaterBody reads a body of known length and sets its socket's low-water mark between the
// head and the tail of the body.
type lowWaterBody struct {
	r     io.Reader
	rc    syscall.RawConn
	size  int64 // the body's length
	read  int64
	set   int   // the mark set, 1 when off
	check int64 // when read reaches it, the mark is set again
}

// newLowWaterBody wraps r, a body of size bytes on c, or returns r where c's socket has no
// low-water mark.
func newLowWaterBody(r io.Reader, c net.Conn, size int64) (io.Reader, func()) {
	return lowWaterOn(r, lowWaterSocket(c), size)
}

func lowWaterOn(r io.Reader, rc syscall.RawConn, size int64) (io.Reader, func()) {
	if rc == nil || size < lowWaterHead+lowWaterSlack+lowWaterMin {
		return r, func() {}
	}
	b := &lowWaterBody{r: r, rc: rc, size: size, set: 1, check: lowWaterHead}
	return b, b.off
}

func (b *lowWaterBody) Read(p []byte) (int, error) {
	// The mark tapers off toward the end, always lowWaterSlack under what the body owes.
	want := 1
	if b.read >= lowWaterHead {
		if w := min(lowWaterBatch, b.size-b.read-lowWaterSlack); w >= lowWaterMin {
			want = int(w)
		}
	}
	if b.rc == nil {
		// The system refused a mark: none more.
	} else if want == 1 && b.set != 1 {
		b.off()
	} else if want > 1 && (b.set == 1 || want < b.set || b.read >= b.check) {
		if b.set = setMark(b.rc, want); b.set < 1 {
			setMark(b.rc, 1) // the system refused: no more marks
			b.rc, b.set, b.check = nil, 1, b.size
		} else {
			b.check = b.read + lowWaterRecheck
		}
	}
	n, err := b.r.Read(p)
	b.read += int64(n)
	return n, err
}

// off sets the mark back to one byte, as the connection may carry other requests afterwards.
func (b *lowWaterBody) off() {
	if b.rc != nil && b.set != 1 {
		setMark(b.rc, 1)
	}
	b.set = 1
}

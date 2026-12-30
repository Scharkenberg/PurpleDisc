package audio

import (
	"io"
	"sync"
)

// pcmRing is a fixed-size circular FIFO of interleaved s16 PCM: the decoder writes
// (blocking while full), the audio callback reads without blocking (a short read is an
// underrun padded with silence). flush() drops the PCM and bumps a sequence.
//
// A read wakes a writer blocked on a full ring only once a quarter of the ring is free: the
// decoder refills in a few large batches a second instead of after every device callback,
// so the CPU sleeps in between.
type pcmRing struct {
	mu       sync.Mutex
	cond     *sync.Cond
	buf      []byte
	head     int // read index
	size     int // bytes currently buffered
	room     int // the free space at which a read wakes a writer
	flushSeq uint64
	closed   bool
	err      error // what a blocking reader gets once the bytes are read (fail)
}

func newPCMRing(capacity int) *pcmRing {
	r := &pcmRing{buf: make([]byte, capacity), room: max(capacity/4, frameBytes)}
	r.cond = sync.NewCond(&r.mu)
	return r
}

// write copies p into the ring, blocking until it all fits, in capacity-sized waves.
// It returns false when the ring is closed or flushed (seq changed).
func (r *pcmRing) write(p []byte, seq uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(p) > 0 {
		for r.size == len(r.buf) && !r.closed && seq == r.flushSeq {
			r.cond.Wait()
		}
		if r.closed || seq != r.flushSeq {
			return false
		}
		n := len(r.buf) - r.size // free space
		if n > len(p) {
			n = len(p)
		}
		tail := (r.head + r.size) % len(r.buf)
		c := copy(r.buf[tail:], p[:n]) // up to wrap
		if c < n {
			copy(r.buf, p[c:n]) // wrapped remainder
		}
		r.size += n
		p = p[n:]
		r.cond.Broadcast()
	}
	return true
}

// fill reads up to max bytes from src straight into the ring's free space (whole 4-byte
// frames), so decoded PCM is copied once on its way to the device: blocking while the ring
// is full, reading outside the lock (the ring has one writer, and the reader never touches
// free space). ok is false when the ring was closed or flushed (seq changed), before or
// during the read; what was read then is dropped.
func (r *pcmRing) fill(src io.Reader, seq uint64, max int) (n int, ok bool, err error) {
	r.mu.Lock()
	for r.size+4 > len(r.buf) && !r.closed && seq == r.flushSeq {
		r.cond.Wait()
	}
	if r.closed || seq != r.flushSeq {
		r.mu.Unlock()
		return 0, false, nil
	}
	tail := (r.head + r.size) % len(r.buf)
	n = min(len(r.buf)-r.size, len(r.buf)-tail, max) &^ 3
	region := r.buf[tail : tail+n]
	r.mu.Unlock()

	n, err = src.Read(region)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || seq != r.flushSeq {
		return n, false, err
	}
	r.size += n
	r.cond.Broadcast()
	return n, true, err
}

// read copies up to len(p) bytes into p and returns the count (may be < len(p)).
func (r *pcmRing) read(p []byte) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.readLocked(p)
}

// readLocked is read with the lock held.
func (r *pcmRing) readLocked(p []byte) int {
	n := r.size
	if n > len(p) {
		n = len(p)
	}
	if n > 0 {
		c := copy(p[:n], r.buf[r.head:]) // up to wrap
		if c < n {
			copy(p[c:n], r.buf) // wrapped remainder
		}
		r.head = (r.head + n) % len(r.buf)
		r.size -= n
		// Wake a writer as the free space reaches room, and a drainFlush once empty.
		if free := len(r.buf) - r.size; free >= r.room && free-n < r.room || r.size == 0 {
			r.cond.Broadcast()
		}
	}
	return n
}

// buffered reports how many PCM bytes are queued.
func (r *pcmRing) buffered() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.size
}

// flush empties the ring and returns the new sequence number.
func (r *pcmRing) flush() uint64 {
	r.mu.Lock()
	r.head, r.size = 0, 0
	r.flushSeq++
	s := r.flushSeq
	r.cond.Broadcast()
	r.mu.Unlock()
	return s
}

// drainFlush waits until a reader has taken every byte put under seq, then moves the ring to
// a new sequence, which it returns: that reader gets errLiveRestart, not a byte lost. ok is
// false when the ring was closed or flushed meanwhile.
func (r *pcmRing) drainFlush(seq uint64) (next uint64, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.size > 0 && !r.closed && seq == r.flushSeq {
		r.cond.Wait()
	}
	if r.closed || seq != r.flushSeq {
		return r.flushSeq, false
	}
	r.head = 0
	r.flushSeq++
	r.cond.Broadcast()
	return r.flushSeq, true
}

func (r *pcmRing) seq() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.flushSeq
}

func (r *pcmRing) close() {
	r.mu.Lock()
	r.closed = true
	r.cond.Broadcast()
	r.mu.Unlock()
}

// The same ring carries a station's compressed bytes from the network to the decoder
// (live.go): the network puts, blocking while it is full; the decoder reads through reader,
// blocking while it is empty; flush (a pause) drops what it holds and moves the sequence, so a
// reader of the old one gets errLiveRestart; fail makes an error what a reader gets once the
// bytes are read.

// put is write for the network: errLiveRestart once the ring was flushed after seq,
// io.ErrClosedPipe once it is closed.
func (r *pcmRing) put(p []byte, seq uint64) error {
	if r.write(p, seq) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return io.ErrClosedPipe
	}
	return errLiveRestart
}

// fail makes err what a reader gets once the buffered bytes are read.
func (r *pcmRing) fail(err error) {
	r.mu.Lock()
	if r.err == nil {
		r.err = err
	}
	r.cond.Broadcast()
	r.mu.Unlock()
}

// reader reads the current sequence, blocking while the ring is empty.
func (r *pcmRing) reader() io.Reader { return &ringReader{r: r, seq: r.seq()} }

type ringReader struct {
	r   *pcmRing
	seq uint64
}

// Read copies under the lock, so a flush and a put cannot hand the reader the next
// sequence's bytes.
func (rr *ringReader) Read(p []byte) (int, error) {
	r := rr.r
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.size == 0 && !r.closed && r.err == nil && r.flushSeq == rr.seq {
		r.cond.Wait()
	}
	switch {
	case r.closed:
		return 0, io.ErrClosedPipe
	case r.flushSeq != rr.seq:
		return 0, errLiveRestart
	case r.size == 0:
		return 0, r.err
	}
	return r.readLocked(p), nil
}

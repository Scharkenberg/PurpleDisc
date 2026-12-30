//go:build !darwin

package audio

/*
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// pd_ring holds PCM (s16 stereo) the device plays without entering Go. Go writes it (w) and
// flushes it while it is held; the device callback reads it (r), applies the volume, and ramps
// it out when Go holds it and in when Go lets go.
typedef struct {
	uint64_t w, r;       // bytes written by Go, bytes played: atomic
	int32_t hold, held;  // Go: ramp out, then silence without reading; the callback: done
	uint32_t gain_bits;  // Go: the float gain the ring's audio plays at
	uint8_t *buf;
	uint32_t cap;        // bytes, a multiple of 4
	int32_t fade;        // frames of a ramp
	// the callback's own
	float gain;
	int32_t ramp_in, ramp_out, was_held;
} pd_ring;

static pd_ring *pd_ring_new(uint32_t cap, int32_t fade) {
	pd_ring *g = calloc(1, sizeof(pd_ring));
	if (g == NULL) {
		return NULL;
	}
	g->buf = malloc(cap);
	if (g->buf == NULL) {
		free(g);
		return NULL;
	}
	g->cap = cap;
	g->fade = fade;
	g->gain = -1;
	g->ramp_out = -1;
	return g;
}

static void pd_ring_free(pd_ring *g) {
	free(g->buf);
	free(g);
}

static int16_t pd_clip(float v) {
	if (v > 32767.f) {
		return 32767;
	}
	if (v < -32768.f) {
		return -32768;
	}
	return (int16_t)v;
}

static void pd_ring_copy(pd_ring *g, uint64_t r, uint8_t *dst, uint32_t n) {
	uint32_t at = (uint32_t)(r % g->cap);
	uint32_t first = g->cap - at;
	if (first > n) {
		first = n;
	}
	memcpy(dst, g->buf + at, first);
	if (n > first) {
		memcpy(dst + first, g->buf, n - first);
	}
}

// pd_ring_play writes up to frames frames of the ring to out and returns how many it wrote;
// the device asks Go for the rest. Held, it ramps out what it has, then writes silence: all
// frames, Go is not asked.
static uint32_t pd_ring_play(void *user, void *out, uint32_t frames) {
	pd_ring *g = user;
	int16_t *o = out;
	uint32_t tb = __atomic_load_n(&g->gain_bits, __ATOMIC_RELAXED);
	float target;
	memcpy(&target, &tb, sizeof target);
	if (g->gain < 0) {
		g->gain = target;
	}
	uint64_t r = __atomic_load_n(&g->r, __ATOMIC_ACQUIRE);
	uint64_t w = __atomic_load_n(&g->w, __ATOMIC_ACQUIRE);
	uint32_t have = (uint32_t)((w - r) / 4);
	if (__atomic_load_n(&g->hold, __ATOMIC_ACQUIRE)) {
		uint32_t n = 0;
		if (!g->was_held) {
			if (g->ramp_out < 0) {
				g->ramp_out = g->fade;
			}
			n = frames;
			if (n > have) {
				n = have;
			}
			if (n > (uint32_t)g->ramp_out) {
				n = (uint32_t)g->ramp_out;
			}
			pd_ring_copy(g, r, out, n * 4);
			for (uint32_t i = 0; i < n; i++) {
				float k = g->gain * (float)(g->ramp_out - (int32_t)i) / (float)g->fade;
				o[2 * i] = pd_clip(o[2 * i] * k);
				o[2 * i + 1] = pd_clip(o[2 * i + 1] * k);
			}
			g->ramp_out -= (int32_t)n;
			uint64_t want = r;
			__atomic_compare_exchange_n(&g->r, &want, r + (uint64_t)n * 4, 0, __ATOMIC_RELEASE, __ATOMIC_RELAXED);
			if (g->ramp_out == 0 || n == have) {
				g->was_held = 1;
				g->ramp_out = -1;
			}
		}
		if (g->was_held) {
			__atomic_store_n(&g->held, 1, __ATOMIC_RELEASE);
		}
		memset(o + 2 * n, 0, (size_t)(frames - n) * 4);
		return frames;
	}
	if (g->was_held || g->ramp_out >= 0) {
		g->was_held = 0;
		g->ramp_out = -1;
		g->ramp_in = g->fade;
	}
	if (have == 0) {
		// Go plays what comes next, with its own ramps and volume.
		g->ramp_in = 0;
		g->gain = target;
		return 0;
	}
	uint32_t n = frames < have ? frames : have;
	pd_ring_copy(g, r, out, n * 4);
	float g0 = g->gain;
	if (g0 != 1.f || target != 1.f || g->ramp_in > 0) {
		float step = (target - g0) / (float)n;
		for (uint32_t i = 0; i < n; i++) {
			float k = g0 + step * (float)(i + 1);
			if (g->ramp_in > 0) {
				k *= (float)(g->fade - g->ramp_in) / (float)g->fade;
				g->ramp_in--;
			}
			o[2 * i] = pd_clip(o[2 * i] * k);
			o[2 * i + 1] = pd_clip(o[2 * i + 1] * k);
		}
	}
	g->gain = target;
	// A flush by Go moved r on: keep it.
	uint64_t want = r;
	__atomic_compare_exchange_n(&g->r, &want, r + (uint64_t)n * 4, 0, __ATOMIC_RELEASE, __ATOMIC_RELAXED);
	return n;
}

static uint32_t pd_ring_write(pd_ring *g, const uint8_t *src, uint32_t n) {
	uint64_t w = __atomic_load_n(&g->w, __ATOMIC_RELAXED);
	uint64_t r = __atomic_load_n(&g->r, __ATOMIC_ACQUIRE);
	uint32_t room = g->cap - (uint32_t)(w - r);
	if (n > room) {
		n = room;
	}
	n &= ~3u;
	uint32_t at = (uint32_t)(w % g->cap);
	uint32_t first = g->cap - at;
	if (first > n) {
		first = n;
	}
	memcpy(g->buf + at, src, first);
	if (n > first) {
		memcpy(g->buf, src + first, n - first);
	}
	__atomic_store_n(&g->w, w + n, __ATOMIC_RELEASE);
	return n;
}

static uint64_t pd_ring_load(uint64_t *p) { return __atomic_load_n(p, __ATOMIC_ACQUIRE); }

static uint32_t pd_ring_flush(pd_ring *g) {
	uint64_t w = __atomic_load_n(&g->w, __ATOMIC_RELAXED);
	uint64_t r = __atomic_exchange_n(&g->r, w, __ATOMIC_ACQ_REL);
	return r < w ? (uint32_t)(w - r) : 0;
}

static void pd_ring_hold(pd_ring *g, int32_t on) {
	if (on) {
		if (__atomic_load_n(&g->hold, __ATOMIC_ACQUIRE)) {
			return;
		}
		__atomic_store_n(&g->held, 0, __ATOMIC_RELEASE);
	}
	__atomic_store_n(&g->hold, on, __ATOMIC_RELEASE);
}

static int32_t pd_ring_flag(int32_t *p) { return __atomic_load_n(p, __ATOMIC_ACQUIRE); }

static void pd_ring_set_gain(pd_ring *g, float v) {
	uint32_t b;
	memcpy(&b, &v, sizeof b);
	__atomic_store_n(&g->gain_bits, b, __ATOMIC_RELEASE);
}

static void *pd_ring_hook(void) { return (void *)pd_ring_play; }
*/
import "C"

import "unsafe"

// aheadBytes is how much the output's ring holds when full (4 s); Go tops it up once it is
// down to aheadLow (1.5 s), so it wakes about every 2.5 s while music plays.
const (
	aheadBytes = 4 * bytesPerSec
	aheadLow   = 3 * bytesPerSec / 2
)

// cRing is the ring in C the output device plays from (pd_ring): the device callback reads
// it without entering Go, and Go fills it ahead.
type cRing struct {
	g *C.pd_ring
}

func newCRing(capacity, fadeFrames int) *cRing {
	g := C.pd_ring_new(C.uint32_t(capacity-capacity%frameBytes), C.int32_t(fadeFrames))
	if g == nil {
		return nil
	}
	r := &cRing{g: g}
	r.setGain(1)
	return r
}

// hook is the C function and its argument for the device (malgo.DeviceCallbacks.DataHook).
func (r *cRing) hook() (fn, user unsafe.Pointer) {
	return C.pd_ring_hook(), unsafe.Pointer(r.g)
}

// play is the device callback's first step, from Go: it writes what the ring has to out and
// returns the bytes written.
func (r *cRing) play(out []byte) int {
	if len(out) < frameBytes {
		return 0
	}
	return int(C.pd_ring_play(unsafe.Pointer(r.g), unsafe.Pointer(&out[0]), C.uint32_t(len(out)/frameBytes))) * frameBytes
}

func (r *cRing) write(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	return int(C.pd_ring_write(r.g, (*C.uint8_t)(unsafe.Pointer(&b[0])), C.uint32_t(len(b))))
}

func (r *cRing) written() int64 { return int64(C.pd_ring_load(&r.g.w)) }
func (r *cRing) played() int64  { return int64(C.pd_ring_load(&r.g.r)) }

// fill is the bytes written and not played yet.
func (r *cRing) fill() int {
	w, rd := r.written(), r.played()
	if w <= rd {
		return 0
	}
	return int(w - rd)
}

func (r *cRing) room() int { return int(r.g.cap) - r.fill() }

// flush drops what is not played yet and returns how much that was.
func (r *cRing) flush() int { return int(C.pd_ring_flush(r.g)) }

// hold ramps the ring's audio out and keeps the device silent without reading it (on), or
// lets it play again with a ramp in (off).
func (r *cRing) hold(on bool) {
	v := C.int32_t(0)
	if on {
		v = 1
	}
	C.pd_ring_hold(r.g, v)
}

func (r *cRing) holding() bool { return C.pd_ring_flag(&r.g.hold) != 0 }

// held reports that the ramp out after a hold is over.
func (r *cRing) held() bool { return C.pd_ring_flag(&r.g.held) != 0 }

func (r *cRing) setGain(g float64) { C.pd_ring_set_gain(r.g, C.float(g)) }

// free releases the ring; nothing may use it after (tests).
func (r *cRing) free() { C.pd_ring_free(r.g) }

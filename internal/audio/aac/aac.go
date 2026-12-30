// Package aac decodes AAC with FAAD2's API (GPL-2.0-or-later, internal/audio/cdec/faad2) over
// FAAC's decoder and resampler (LGPL-2.1-or-later, internal/audio/cdec/faac): AAC-LC,
// HE-AAC (SBR) and HE-AAC v2 (PS), from ADTS frames or from raw access units with their
// AudioSpecificConfig. It yields interleaved 16-bit PCM at the stream's own rate and channel
// count, with each channel's position; package audio makes it stereo and resamples it like
// every other codec.
package aac

/*
#cgo CFLAGS: -O2 -w -I${SRCDIR}/../cdec/faad2/include -I${SRCDIR}/../cdec/faac/include
#cgo CFLAGS: -I${SRCDIR}/../cdec/faac/common -I${SRCDIR}/../cdec/faac/libfaad
#cgo CFLAGS: -DMAX_CHANNELS=8 -DCOMMON_PREFIX=faad_ -DFAADAPI= -DFAARAPI= -DFAAR_WIDE_HIGH
#cgo !windows LDFLAGS: -lm
#include "neaacdec.h"

// pd_open opens a decoder for 16-bit output with every channel the stream carries and no
// resampling of its own: package audio folds the channels to stereo (toStereo) and resamples
// as for every codec. A frame with SBR comes at its SBR rate either way.
static NeAACDecHandle pd_open(void) {
	NeAACDecHandle h = NeAACDecOpen();
	if (!h) return h;
	NeAACDecConfigurationPtr c = NeAACDecGetCurrentConfiguration(h);
	c->defObjectType = LC;
	c->outputFormat = FAAD_FMT_16BIT;
	c->downMatrix = 0;
	c->dontUpSampleImplicitSBR = 1;
	NeAACDecSetConfiguration(h, c);
	return h;
}
*/
import "C"

import (
	"errors"
	"runtime"
	"sync/atomic"
	"unsafe"
)

// MaxSamples is the most interleaved samples one frame decodes to: 2048 per channel with
// SBR, eight channels.
const MaxSamples = 2048 * 8

// handle is a decoder's C state, shared with the cleanup that closes it when Close was
// never called.
type handle struct {
	h      C.NeAACDecHandle
	closed atomic.Bool
}

func (x *handle) close() {
	if x.closed.CompareAndSwap(false, true) {
		C.NeAACDecClose(x.h)
	}
}

// Decoder is one FAAD2 decoder. It is not safe for concurrent use.
type Decoder struct {
	x        *handle
	inited   bool
	rate     int
	channels int
	sbr, ps  bool
	pos      [8]byte // each output channel's position, as neaacdec.h numbers them (package audio's pos*)
	info     C.NeAACDecFrameInfo
	pin      runtime.Pinner
	sample   *unsafe.Pointer // the output buffer for NeAACDecDecode2, one cell for every frame
}

// New opens a decoder; the first ADTS frame, or InitConfig, sets it up. FAAD2 fails to open
// one only when C memory is gone, which ends the process as Go's own would.
func New() *Decoder {
	h := C.pd_open()
	if h == nil {
		panic("aac: out of memory")
	}
	x := &handle{h: h}
	d := &Decoder{x: x, sample: new(unsafe.Pointer)}
	runtime.AddCleanup(d, func(x *handle) { x.close() }, x)
	return d
}

// Close frees the decoder's C memory; a closed decoder decodes nothing.
func (d *Decoder) Close() { d.x.close() }

// Closed reports whether Close ran.
func (d *Decoder) Closed() bool { return d.x.closed.Load() }

// InitConfig sets the decoder up from an AudioSpecificConfig (an MP4 esds), for raw access
// units: explicit SBR and PS signalling is read from it.
func (d *Decoder) InitConfig(asc []byte) error {
	if len(asc) == 0 {
		return errors.New("aac: empty AudioSpecificConfig")
	}
	var rate C.ulong
	var ch C.uchar
	if C.NeAACDecInit2(d.x.h, (*C.uchar)(unsafe.Pointer(&asc[0])), C.ulong(len(asc)), &rate, &ch) < 0 {
		return errors.New("aac: AudioSpecificConfig not supported")
	}
	d.inited, d.rate, d.channels = true, int(rate), int(ch)
	return nil
}

// Decode decodes one ADTS frame (or one raw access unit after InitConfig) into out, which
// holds MaxSamples, and returns the interleaved samples at Channels; none, with no error,
// while the decoder fills its delay.
func (d *Decoder) Decode(frame []byte, out []int16) ([]int16, error) {
	if len(frame) == 0 || d.x.closed.Load() {
		return nil, nil
	}
	buf := (*C.uchar)(unsafe.Pointer(&frame[0]))
	if !d.inited {
		var rate C.ulong
		var ch C.uchar
		if C.NeAACDecInit(d.x.h, buf, C.ulong(len(frame)), &rate, &ch) < 0 {
			return nil, errors.New("aac: not an ADTS stream FAAD2 can decode")
		}
		d.inited, d.rate, d.channels = true, int(rate), int(ch)
	}
	info := &d.info
	*info = C.NeAACDecFrameInfo{}
	// FAAD2 writes into out through a pointer to it: pinned, so cgo lets Go memory hold it.
	d.pin.Pin(&out[0])
	defer d.pin.Unpin()
	*d.sample = unsafe.Pointer(&out[0])
	C.NeAACDecDecode2(d.x.h, info, buf, C.ulong(len(frame)), d.sample, C.ulong(len(out)*2))
	*d.sample = nil
	if info.error != 0 {
		return nil, errors.New("aac: " + C.GoString(C.NeAACDecGetErrorMessage(info.error)))
	}
	if info.samplerate > 0 {
		d.rate = int(info.samplerate)
	}
	if info.channels > 0 {
		d.channels = int(info.channels)
		for i := 0; i < d.channels && i < len(d.pos); i++ {
			d.pos[i] = byte(info.channel_position[i])
		}
	}
	d.sbr, d.ps = info.sbr != 0, info.ps != 0
	return out[:int(info.samples)], nil
}

// PostSeekReset readies the decoder for the access unit at frame after a seek.
func (d *Decoder) PostSeekReset(frame int64) { C.NeAACDecPostSeekReset(d.x.h, C.long(frame)) }

// Rate is the last frame's sample rate: twice the core's for a frame with SBR.
func (d *Decoder) Rate() int { return d.rate }

// Channels is the output channel count: as the stream carries them (up to 8), 2 from a mono
// core with PS.
func (d *Decoder) Channels() int { return d.channels }

// Positions are the output channels' positions, as Channels counts them.
func (d *Decoder) Positions() []byte { return d.pos[:min(d.channels, len(d.pos))] }

// SBR and PS report what the last frame used: HE-AAC (v1) and HE-AAC v2.
func (d *Decoder) SBR() bool { return d.sbr }
func (d *Decoder) PS() bool  { return d.ps }

package audio

import (
	"math"
	"unsafe"
)

// growBytes returns b with length n, reusing its array when it is large enough.
func growBytes(b []byte, n int) []byte {
	if cap(b) < n {
		return make([]byte, n)
	}
	return b[:n]
}

// Channel positions, as FAAD2 numbers them (neaacdec.h); the other decoders map to them.
const (
	posCenter    = 1
	posLeft      = 2
	posRight     = 3
	posSideLeft  = 4
	posSideRight = 5
	posBackLeft  = 6
	posBackRight = 7
	posBackCtr   = 8
	posLFE       = 9
)

// flacPositions is FLAC's channel order by channel count (RFC 9639, 9.1.3).
var flacPositions = [9][]byte{
	nil,
	{posCenter},
	{posLeft, posRight},
	{posLeft, posRight, posCenter},
	{posLeft, posRight, posBackLeft, posBackRight},
	{posLeft, posRight, posCenter, posBackLeft, posBackRight},
	{posLeft, posRight, posCenter, posLFE, posBackLeft, posBackRight},
	{posLeft, posRight, posCenter, posLFE, posBackCtr, posSideLeft, posSideRight},
	{posLeft, posRight, posCenter, posLFE, posBackLeft, posBackRight, posSideLeft, posSideRight},
}

// downmixGain is a center or surround channel's share in a side: -3 dB.
const downmixGain = math.Sqrt2 / 2

// stereoAsIs reports that ch channels at positions pos are stereo in left-right order, which
// toStereo returns without a copy.
func stereoAsIs(ch int, pos []byte) bool {
	return ch == 2 && (len(pos) < 2 || pos[0] == posLeft && pos[1] == posRight)
}

// toStereo is the one place decoded audio becomes interleaved s16 stereo bytes, for every
// decoder: pcm holds frames of ch channels at positions pos (nil: left then right). Stereo
// in left-right order is returned as it is (no copy); mono is doubled; more channels are mixed
// down by position (left ones to the left, right ones to the right, centers to both at -3 dB,
// LFE left out), scaled so the sum cannot clip. dst is reused when large enough: a caller
// keeps the result as its next dst unless stereoAsIs.
func toStereo(dst []byte, pcm []int16, ch int, pos []byte) []byte {
	if len(pcm) == 0 {
		return dst[:0]
	}
	frames := len(pcm) / ch
	if stereoAsIs(ch, pos) {
		return unsafe.Slice((*byte)(unsafe.Pointer(&pcm[0])), frames*4)
	}
	dst = growBytes(dst, frames*4)
	if ch == 1 {
		for i, s := range pcm[:frames] {
			o := i * 4
			dst[o], dst[o+1] = byte(s), byte(s>>8)
			dst[o+2], dst[o+3] = byte(s), byte(s>>8)
		}
		return dst
	}
	var wl, wr [8]float64
	var suml, sumr float64
	for c := 0; c < ch && c < len(wl); c++ {
		p := byte(posCenter)
		if c < len(pos) {
			p = pos[c]
		} else if c < 2 {
			p = byte(posLeft + c)
		}
		switch p {
		case posLeft:
			wl[c] = 1
		case posRight:
			wr[c] = 1
		case posCenter, posBackCtr:
			wl[c], wr[c] = downmixGain, downmixGain
		case posSideLeft, posBackLeft:
			wl[c] = downmixGain
		case posSideRight, posBackRight:
			wr[c] = downmixGain
		}
		suml += wl[c]
		sumr += wr[c]
	}
	norm := 1 / max(suml, sumr, 1)
	for i := range frames {
		var l, r float64
		f := pcm[i*ch : i*ch+ch]
		for c, s := range f {
			if c >= len(wl) {
				break
			}
			l += float64(s) * wl[c]
			r += float64(s) * wr[c]
		}
		ls, rs := int16(l*norm), int16(r*norm)
		o := i * 4
		dst[o], dst[o+1] = byte(ls), byte(ls>>8)
		dst[o+2], dst[o+3] = byte(rs), byte(rs>>8)
	}
	return dst
}

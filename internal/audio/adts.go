package audio

import (
	"errors"
	"io"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// adtsHeader is what an ADTS frame header says.
type adtsHeader struct {
	aot      int // audio object type: 2 for LC (HE-AAC streams signal LC with an implicit SBR)
	sfi      int // sampling-frequency index
	channels int // channel configuration
	length   int // the whole frame, header included
}

// adtsRates are the sampling frequencies by index (ISO/IEC 14496-3, 1.6.3.4).
var adtsRates = [13]int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

// parseADTS reads a header at b (7 bytes at least); ok is false when b holds none.
func parseADTS(b []byte) (h adtsHeader, ok bool) {
	if len(b) < 7 || b[0] != 0xff || b[1]&0xf6 != 0xf0 { // sync, layer 00
		return h, false
	}
	h.aot = int(b[2]>>6) + 1
	h.sfi = int(b[2]>>2) & 0xf
	h.channels = int(b[2]&1)<<2 | int(b[3]>>6)
	h.length = int(b[3]&3)<<11 | int(b[4])<<3 | int(b[5]>>5)
	hdr := 7
	if b[1]&1 == 0 {
		hdr = 9 // with a CRC
	}
	return h, h.sfi < len(adtsRates) && h.length > hdr
}

// adtsFrameMax bounds a frame: 13 bits of length.
const adtsFrameMax = 1<<13 - 1

var errADTSLost = errors.New("adts: no frame found")

// adtsReader yields ADTS frames from a byte stream. It skips ID3 tags and anything that is not
// a frame: a header counts only when another one, or the end of the stream, follows it, so a
// corrupt or cut frame costs itself alone and the reader resyncs on the next sync word.
type adtsReader struct {
	r    io.Reader
	buf  []byte
	a, b int // buf[a:b] is buffered
	eof  bool
	err  error // the reader's error, returned once the buffered bytes are used
	lost int   // bytes skipped looking for a frame since the last one
}

func newADTSReader(r io.Reader) *adtsReader {
	return &adtsReader{r: r, buf: make([]byte, 4*adtsFrameMax)}
}

// fill reads until at least n bytes are buffered or the stream ends.
func (ar *adtsReader) fill(n int) {
	if ar.b-ar.a >= n || ar.eof {
		return
	}
	if ar.a > 0 {
		ar.b = copy(ar.buf, ar.buf[ar.a:ar.b])
		ar.a = 0
	}
	for ar.b < n && !ar.eof {
		k, err := ar.r.Read(ar.buf[ar.b:])
		ar.b += k
		if err != nil {
			ar.eof = true
			if err != io.EOF {
				ar.err = err
			}
		}
	}
}

func (ar *adtsReader) end() error {
	if ar.err != nil {
		return ar.err
	}
	return io.EOF
}

// next returns the next frame and its header; the bytes are valid until the next call.
func (ar *adtsReader) next() ([]byte, adtsHeader, error) {
	for {
		ar.fill(10)
		if ar.b-ar.a < 7 {
			return nil, adtsHeader{}, ar.end()
		}
		b := ar.buf[ar.a:ar.b]
		// An ID3 tag (a packed-audio segment's timestamp, a station's leading tag).
		if b[0] == 'I' && b[1] == 'D' && b[2] == '3' && len(b) >= 10 {
			ar.skip(deezer.ID3Size(b))
			continue
		}
		h, ok := parseADTS(b)
		if !ok {
			if err := ar.pass(); err != nil {
				return nil, adtsHeader{}, err
			}
			continue
		}
		ar.fill(h.length + 2)
		b = ar.buf[ar.a:ar.b]
		// Longer than what is left (a false sync word, or a cut last frame, which the search
		// then runs past to the end), or a sync word inside other data: no frame follows it.
		if len(b) < h.length || len(b) >= h.length+2 && (b[h.length] != 0xff || b[h.length+1]&0xf6 != 0xf0) &&
			!(b[h.length] == 'I' && b[h.length+1] == 'D') {
			if err := ar.pass(); err != nil {
				return nil, adtsHeader{}, err
			}
			continue
		}
		ar.lost = 0
		frame := b[:h.length]
		ar.a += h.length
		return frame, h, nil
	}
}

// adtsLostMax is how far the reader looks for a frame before it gives the stream up.
const adtsLostMax = 1 << 20

// pass steps one byte on in the search for a frame; errADTSLost once adtsLostMax bytes went
// by without one (a stream that is no ADTS ends instead of being read for ever).
func (ar *adtsReader) pass() error {
	ar.a++
	if ar.lost++; ar.lost > adtsLostMax {
		return errADTSLost
	}
	return nil
}

// skip drops n bytes, reading past the buffer when it holds fewer.
func (ar *adtsReader) skip(n int) {
	for n > 0 {
		if ar.a == ar.b {
			ar.fill(1)
			if ar.a == ar.b {
				return
			}
		}
		k := min(n, ar.b-ar.a)
		ar.a += k
		n -= k
	}
}

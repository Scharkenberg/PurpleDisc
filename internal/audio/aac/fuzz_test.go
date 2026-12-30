//go:build cgo

package aac

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// silentLC is one ADTS frame of AAC-LC silence: channels 1 or 2 (a single or a channel pair
// element with no scale-factor bands) at sampling index sfi.
func silentLC(channels, sfi int) []byte {
	// The raw data block, bit by bit: the element, its tag, the ICS (global gain 100, long
	// window, no bands and no tools), the pair's second ICS, END.
	var bits []byte
	put := func(v uint32, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, byte(v>>uint(i)&1))
		}
	}
	ics := func() {
		put(100, 8)
		put(0, 1)
		put(0, 2)
		put(0, 1)
		put(0, 6)
		put(0, 4)
	}
	if channels == 1 {
		put(0, 3)
		put(0, 4)
		ics()
	} else {
		put(1, 3)
		put(0, 4)
		put(0, 1)
		ics()
		ics()
	}
	put(7, 3)
	body := make([]byte, (len(bits)+7)/8)
	for i, b := range bits {
		body[i/8] |= b << (7 - uint(i%8))
	}
	n := 7 + len(body)
	h := []byte{0xff, 0xf1, byte(1<<6 | sfi<<2 | channels>>2), byte(channels&3<<6 | n>>11), byte(n >> 3), byte(n&7<<5 | 0x1f), 0xfc}
	return append(h, body...)
}

// seeds is the hand-made frames, and the first frames of the recordings in PD_AAC_DIR and of
// any .aac file in PD_AAC_SEEDS (FAAD2's test streams, for example), when those are set.
func seeds() [][]byte {
	out := [][]byte{silentLC(1, 4), silentLC(2, 3), silentLC(2, 6), append(silentLC(2, 4), silentLC(2, 4)...)}
	for _, env := range []string{"PD_AAC_DIR", "PD_AAC_SEEDS"} {
		files, _ := filepath.Glob(filepath.Join(os.Getenv(env), "*.aac"))
		for _, f := range files {
			if b, err := os.ReadFile(f); err == nil {
				out = append(out, b[:min(len(b), 4096)])
			}
		}
	}
	return out
}

// nextADTS is the length of the ADTS frame data starts with, or all of data when it does not
// start with one.
func nextADTS(data []byte) int {
	if len(data) >= 7 && data[0] == 0xff && data[1]&0xf0 == 0xf0 {
		if n := int(binary.BigEndian.Uint32(data[2:6])>>5) & 0x1fff; n >= 7 && n <= len(data) {
			return n
		}
	}
	return len(data)
}

// The decoder takes any bytes as ADTS frames without a crash, a panic or more samples than
// its buffer holds (go test -fuzz FuzzDecoderADTS ./internal/audio/aac).
func FuzzDecoderADTS(f *testing.F) {
	for _, s := range seeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d := New()
		defer d.Close()
		out := make([]int16, MaxSamples)
		for len(data) > 0 {
			n := nextADTS(data)
			pcm, _ := d.Decode(data[:n], out)
			if len(pcm) > len(out) || d.Channels() > 8 {
				t.Fatalf("%d samples, %d channels", len(pcm), d.Channels())
			}
			data = data[n:]
		}
	})
}

// The decoder takes any AudioSpecificConfig and access units without a crash or a panic (go
// test -fuzz FuzzDecoderRaw ./internal/audio/aac).
func FuzzDecoderRaw(f *testing.F) {
	f.Add([]byte{0x12, 0x10}, silentLC(2, 4)[7:])    // AAC-LC, 44.1 kHz, stereo
	f.Add([]byte{0x13, 0x08}, silentLC(1, 6)[7:])    // AAC-LC, 24 kHz, mono (implicit SBR)
	f.Add([]byte{0x2b, 0x92, 0x08, 0x00}, []byte{0}) // HE-AAC, explicit SBR signalling
	for _, s := range seeds()[4:] {
		f.Add([]byte{0x12, 0x10}, s[min(len(s), 7):])
	}
	f.Fuzz(func(t *testing.T, asc, au []byte) {
		d := New()
		defer d.Close()
		if d.InitConfig(asc) != nil {
			return
		}
		out := make([]int16, MaxSamples)
		for range 4 {
			pcm, _ := d.Decode(au, out)
			if len(pcm) > len(out) {
				t.Fatalf("%d samples", len(pcm))
			}
		}
	})
}

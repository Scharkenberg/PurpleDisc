package audio

import (
	"bytes"
	"errors"
	"io"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// liveCodecs opens a station's decoder per codec: a later codec (Opus, Vorbis) is its decoder
// file and one row here, nothing else. A decoder that can name what it decodes ("HE-AAC v2")
// has Profile.
var liveCodecs = map[string]func(io.Reader) (streamDecoder, error){
	"mp3": func(r io.Reader) (streamDecoder, error) { return newLiveMP3(r) },
	"aac": func(r io.Reader) (streamDecoder, error) { return newAACStream(r) },
}

// readHead reads up to n bytes from the start of r.
func readHead(r io.Reader, n int) []byte {
	b := make([]byte, n)
	k, _ := io.ReadFull(r, b)
	return b[:k]
}

// isMP4 reports whether a file starts with an ftyp box.
func isMP4(head []byte) bool { return len(head) >= 8 && string(head[4:8]) == "ftyp" }

// sniffLen is how far into a stream its codec is looked for.
const sniffLen = 8 << 10

// sniffCodec names what a stream's first bytes are: "aac" (ADTS), "mp3" (MPEG audio), "hls"
// (a playlist), "" when they say nothing. An ID3 tag before the audio is looked past.
func sniffCodec(b []byte) string {
	if bytes.HasPrefix(bytes.TrimLeft(b, "\xef\xbb\xbf \t\r\n"), []byte("#EXTM3U")) {
		return "hls"
	}
	if bytes.HasPrefix(b, []byte(auMagic)) {
		return "aac" // access units with their configuration (HLS fragmented MP4)
	}
	if len(b) >= 10 && b[0] == 'I' && b[1] == 'D' && b[2] == '3' {
		size := deezer.ID3Size(b)
		if size >= len(b) {
			return ""
		}
		b = b[size:]
	}
	for i := 0; i+4 <= len(b); i++ {
		if b[i] != 0xff || b[i+1]&0xe0 != 0xe0 {
			continue
		}
		if b[i+1]&0x06 == 0 { // layer bits 00: ADTS
			if h, ok := parseADTS(b[i:]); ok && (i+h.length+2 > len(b) || b[i+h.length] == 0xff) {
				return "aac"
			}
			continue
		}
		if mpegFrameLen(b[i:]) > 0 {
			return "mp3"
		}
	}
	return ""
}

// mpegFrameLen is the length of the MPEG audio frame whose header is at b, 0 when b holds
// none (layer III and II at the usual rates are enough to tell MP3 from AAC).
func mpegFrameLen(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	version := (b[1] >> 3) & 3 // 3 MPEG-1, 2 MPEG-2, 0 MPEG-2.5
	layer := (b[1] >> 1) & 3   // 1 III, 2 II, 3 I
	bri := int(b[2] >> 4)
	sri := int(b[2]>>2) & 3
	if version == 1 || layer == 0 || bri == 0 || bri == 15 || sri == 3 {
		return 0
	}
	rates := [3]int{44100, 48000, 32000}
	rate := rates[sri]
	if version == 2 {
		rate /= 2
	} else if version == 0 {
		rate /= 4
	}
	v1l3 := [15]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	v2l3 := [15]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	kbps := v1l3[bri]
	if version != 3 {
		kbps = v2l3[bri]
	}
	pad := int(b[2]>>1) & 1
	if version == 3 {
		return 144*kbps*1000/rate + pad
	}
	return 72*kbps*1000/rate + pad
}

var (
	// errFormatChange tells the live decoder loop that SampleRate changed (an ad break in
	// another form): it builds its resampler again and goes on reading the same stream.
	errFormatChange = errors.New("audio: stream format changed")
	// errLiveCodec: the stream is in a codec this build does not decode.
	errLiveCodec = errors.New("audio: this station's stream is in a format Purple Disc does not play")
)

// newLiveDecoder opens the decoder for a station's stream: what its first bytes are wins over
// what the plan said (a station that labels MP3 as AAC still plays); codec is the plan's, for
// when they say nothing. The bytes read to tell are handed on to the decoder.
func newLiveDecoder(r io.Reader, codec string) (streamDecoder, error) {
	head := make([]byte, 0, sniffLen)
	// As little as tells: two frames of a low-bitrate stream are a few hundred bytes.
	for _, n := range []int{256, 1 << 10, 4 << 10, sniffLen} {
		k, err := io.ReadAtLeast(r, head[len(head):n], n-len(head))
		head = head[:len(head)+k]
		if c := sniffCodec(head); c != "" {
			codec = c
			break
		}
		if err != nil {
			if len(head) == 0 {
				return nil, err // nothing came: a pause emptied the buffer, or the stream ended
			}
			break
		}
	}
	open, ok := liveCodecs[codec]
	if !ok {
		return nil, errLiveCodec
	}
	return open(&prefixReader{head: head, r: r})
}

// prefixReader reads head, then r.
type prefixReader struct {
	head []byte
	r    io.Reader
}

func (p *prefixReader) Read(b []byte) (int, error) {
	if len(p.head) > 0 {
		n := copy(b, p.head)
		p.head = p.head[n:]
		return n, nil
	}
	return p.r.Read(b)
}

// formatWatch is how a live decoder reports a change of its output rate: once it has a
// rate, a different one sets errFormatChange, which the decoder returns once, after the
// samples before it and before the new rate's (the caller builds its resampler again).
type formatWatch struct {
	rate    int
	pending bool
}

// saw records the rate of a decoded frame; true when it is a change of a known rate.
func (w *formatWatch) saw(rate int) bool {
	changed := w.rate != 0 && rate != w.rate
	w.rate = rate
	w.pending = w.pending || changed
	return changed
}

// take returns errFormatChange once after a change.
func (w *formatWatch) take() error {
	if w.pending {
		w.pending = false
		return errFormatChange
	}
	return nil
}

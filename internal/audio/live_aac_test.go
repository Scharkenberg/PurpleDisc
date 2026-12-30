package audio

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func init() {
	// A recorded station (PD_AAC_DIR, not in the repository) joins the memory test as real
	// HE-AAC v2.
	if dir := os.Getenv("PD_AAC_DIR"); dir != "" {
		if files, _ := filepath.Glob(filepath.Join(dir, "he*.aac")); len(files) > 0 {
			if data, err := os.ReadFile(files[0]); err == nil {
				data = wholeADTS(data)
				liveTestCodecs = append(liveTestCodecs, liveTestCodec{
					"he-aac-recorded", "aac", "audio/aacp", "AAC_64", func() []byte { return data }, 64_000 / 8,
				})
			}
		}
	}
}

// bitWriter writes MSB-first bits.
type bitWriter struct {
	b    []byte
	nbit int
}

func (w *bitWriter) put(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.nbit%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>uint(i)&1 != 0 {
			w.b[len(w.b)-1] |= 0x80 >> uint(w.nbit%8)
		}
		w.nbit++
	}
}

// silentICS is one AAC-LC channel with no scale-factor bands: silence.
func silentICS(w *bitWriter) {
	w.put(100, 8) // global_gain
	w.put(0, 1)   // ics_reserved_bit
	w.put(0, 2)   // window_sequence: ONLY_LONG
	w.put(0, 1)   // window_shape
	w.put(0, 6)   // max_sfb: no bands, so no section, scale-factor or spectral data
	w.put(0, 1)   // predictor_data_present
	w.put(0, 1)   // pulse_data_present
	w.put(0, 1)   // tns_data_present
	w.put(0, 1)   // gain_control_data_present
}

// adtsSilentFrame is one ADTS frame of AAC-LC silence at channels (1 or 2) and
// sampling-frequency index sfi.
func adtsSilentFrame(channels, sfi int) []byte {
	var p bitWriter
	if channels == 1 {
		p.put(0, 3) // SCE
		p.put(0, 4)
		silentICS(&p)
	} else {
		p.put(1, 3) // CPE
		p.put(0, 4)
		p.put(0, 1) // common_window
		silentICS(&p)
		silentICS(&p)
	}
	p.put(7, 3) // END
	n := 7 + len(p.b)
	h := []byte{
		0xff, 0xf1, // sync, MPEG-4, layer 0, no CRC
		byte(1<<6 | sfi<<2 | channels>>2), // profile LC (object type 2 - 1), rate, channels high bit
		byte(channels&3<<6 | n>>11),
		byte(n >> 3),
		byte(n&7<<5 | 0x1f),
		0xfc, // buffer fullness 0x7ff, one raw data block
	}
	return append(h, p.b...)
}

func adtsSilentLen(channels int) int64 { return int64(len(adtsSilentFrame(channels, 4))) }

// makeADTS is frames ADTS frames of AAC-LC silence.
func makeADTS(frames, channels, sfi int) []byte {
	f := adtsSilentFrame(channels, sfi)
	return bytes.Repeat(f, frames)
}

// wholeADTS trims a recording to whole frames, so its repetition stays a frame stream.
func wholeADTS(b []byte) []byte {
	src := bytes.NewReader(b)
	ar := newADTSReader(src)
	first, end := -1, 0
	for {
		f, _, err := ar.next()
		if err != nil {
			break
		}
		read := len(b) - src.Len()           // bytes the reader took from b
		off := read - (ar.b - ar.a) - len(f) // the frame's offset in b
		if first < 0 {
			first = off
		}
		end = off + len(f)
	}
	if first < 0 {
		return nil
	}
	return b[first:end]
}

// The hand-made frames decode, to silence at their rate and channels.
func TestADTSSilenceDecodes(t *testing.T) {
	for _, ch := range []int{1, 2} {
		s, err := newAACStream(bytes.NewReader(makeADTS(50, ch, 4)))
		if err != nil {
			t.Fatalf("%d channels: %v", ch, err)
		}
		pcm, err := io.ReadAll(s)
		if err != nil {
			t.Fatal(err)
		}
		if s.SampleRate() != 44100 || len(pcm) < 40*1024*4 || bytes.ContainsFunc(pcm, func(r rune) bool { return r != 0 }) {
			t.Fatalf("%d channels: rate %d, %d bytes", ch, s.SampleRate(), len(pcm))
		}
	}
}

// A corrupt frame, a cut one and bytes that are no frame cost only themselves: decoding
// resyncs on the next frame.
func TestADTSResync(t *testing.T) {
	frame := adtsSilentFrame(2, 4)
	var stream []byte
	for i := range 100 {
		switch i {
		case 20:
			stream = append(stream, []byte("junk between frames \xff\xf1 not a frame")...)
		case 40:
			stream = append(stream, frame[:len(frame)-3]...) // cut short
		case 60:
			bad := append([]byte(nil), frame...)
			bad[8] ^= 0xff // a damaged payload
			stream = append(stream, bad...)
			continue
		}
		stream = append(stream, frame...)
	}
	s, err := newAACStream(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := io.ReadAll(s)
	if err != nil {
		t.Fatal(err)
	}
	if frames := len(pcm) / 4 / 1024; frames < 95 || frames > 100 {
		t.Fatalf("%d frames decoded of 100 whole ones", frames)
	}
}

// Whatever comes, the ADTS path neither panics nor loops (go test -fuzz FuzzADTS).
func FuzzADTS(f *testing.F) {
	f.Add(makeADTS(3, 2, 4))
	f.Add(makeADTS(3, 1, 7))
	f.Add([]byte("ID3\x04\x00\x00\x00\x00\x00\x05abcde\xff\xf1"))
	f.Add(append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 63}, append(make([]byte, 63), makeADTS(3, 2, 4)...)...))
	f.Add(append(bytes.Repeat([]byte{0x11}, 4096), makeADTS(2, 6, 4)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := newAACStream(bytes.NewReader(data))
		if err != nil {
			return
		}
		buf := make([]byte, 4096)
		for range 10000 {
			if _, err := s.Read(buf); err != nil && err != errFormatChange {
				return
			}
		}
	})
}

// m4aFile is a progressive MP4 of an ADTS stream's access units: moov (stsd with the esds,
// stsz, stsc, stco) before or after mdat.
func m4aFile(adts []byte, moovFirst bool) []byte { return m4aFileASC(adts, adtsASC(adts), moovFirst) }

// m4aFileASC is m4aFile with the configuration asc in its esds.
func m4aFileASC(adts, asc []byte, moovFirst bool) []byte {
	init := fmp4InitASC(asc)
	stsd := mp4Find(init, "moov", "trak", "mdia", "minf", "stbl", "stsd")
	var sizes, data []byte
	n := 0
	for i := 0; i < len(adts); {
		h, ok := parseADTS(adts[i:])
		if !ok {
			break
		}
		sizes = binary.BigEndian.AppendUint32(sizes, uint32(h.length-7))
		data = append(data, adts[i+7:i+h.length]...)
		i += h.length
		n++
	}
	ftyp := box("ftyp", []byte("M4A "))
	build := func(mdatAt int) []byte {
		stsz := box("stsz", []byte{0, 0, 0, 0, 0, 0, 0, 0}, binary.BigEndian.AppendUint32(nil, uint32(n)), sizes)
		stsc := box("stsc", []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, uint32(n)), []byte{0, 0, 0, 1})
		stco := box("stco", []byte{0, 0, 0, 0, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, uint32(mdatAt+8)))
		return box("moov", box("trak", box("mdia", box("minf", box("stbl", box("stsd", stsd), stsz, stsc, stco)))))
	}
	mdat := box("mdat", data)
	if moovFirst {
		moov := build(0)
		moov = build(len(ftyp) + len(moov))
		return append(append(ftyp, moov...), mdat...)
	}
	return append(append(ftyp, mdat...), build(len(ftyp))...)
}

// AAC in a progressive MP4 decodes whole, moov first or last, and seeks by access unit.
func TestM4AStream(t *testing.T) {
	adts := makeADTS(200, 2, 4)
	for _, first := range []bool{true, false} {
		m, err := newM4AStream(bytes.NewReader(m4aFile(adts, first)))
		if err != nil {
			t.Fatalf("moov first %v: %v", first, err)
		}
		pcm, err := io.ReadAll(m)
		if err != nil || len(pcm) < 195*1024*4 {
			t.Fatalf("moov first %v: %d bytes, %v", first, len(pcm), err)
		}
		if d := m.DurationMS(); d < 4600 || d > 4700 { // 200 x 1024 at 44.1 kHz
			t.Fatalf("length %d ms", d)
		}
		at := int64(150 * 1024 * 4)
		if _, err := m.Seek(at, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		rest, _ := io.ReadAll(m)
		if want := len(pcm) - int(at); abs(len(rest)-want) > 3*1024*4 {
			t.Fatalf("after a seek to frame 150: %d bytes, want about %d", len(rest), want)
		}
	}
}

// An MP4 whose esds signals SBR and PS explicitly (object type 29 over an LC core at 22.05 kHz,
// mono) decodes as it says: twice the core's rate, stereo, named HE-AAC v2.
func TestM4AExplicitHEAACv2(t *testing.T) {
	asc := []byte{0xeb, 0x8a, 0x08, 0x00}
	m, err := newM4AStream(bytes.NewReader(m4aFileASC(makeADTS(100, 1, 7), asc, true)))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	pcm, _ := io.ReadAll(m)
	if m.SampleRate() != 44100 || m.Profile() != "HE-AAC v2" || len(pcm) < 90*2048*4 {
		t.Fatalf("rate %d, %q, %d bytes", m.SampleRate(), m.Profile(), len(pcm))
	}
}

// A station that serves AAC as a progressive MP4 plays.
func TestLiveProgressiveMP4(t *testing.T) {
	file := m4aFile(makeADTS(400, 2, 4), true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mp4")
		_, _ = w.Write(file)
	}))
	t.Cleanup(srv.Close)
	p := livePlayer(t, liveTestCodec{codec: "aac", format: "AAC_128"}, srv.URL)
	waitLive(t, "playing", func() bool { return p.State() == Playing })
	if e := p.LastError(); e != "" {
		t.Fatal(e)
	}
}

// Steady-state decoding allocates nothing per frame.
func BenchmarkAACDecode(b *testing.B) {
	data := makeADTS(2000, 2, 4)
	buf := make([]byte, 16<<10)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		s, _ := newAACStream(bytes.NewReader(data))
		for {
			if _, err := s.Read(buf); err != nil {
				break
			}
		}
	}
}

func BenchmarkMP3Decode(b *testing.B) {
	data := makeMP3(2000)
	buf := make([]byte, 16<<10)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		d, _ := newMiniMP3(bytes.NewReader(data))
		for {
			if _, err := d.Read(buf); err != nil {
				break
			}
		}
	}
}

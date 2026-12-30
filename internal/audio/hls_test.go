package audio

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// ---- test muxers: the forms an HLS station sends, built from a codec's frame stream ----

// splitFrames cuts a frame stream (ADTS or MP3) into segments of n frames each.
func splitFrames(stream []byte, isADTS bool, n int) [][]byte {
	var segs [][]byte
	cur, count := 0, 0
	for i := 0; i < len(stream); {
		var l int
		if isADTS {
			h, ok := parseADTS(stream[i:])
			if !ok {
				break
			}
			l = h.length
		} else if l = mpegFrameLen(stream[i:]); l <= 0 {
			break
		}
		i += l
		if count++; count == n {
			segs = append(segs, stream[cur:i])
			cur, count = i, 0
		}
	}
	return segs
}

// tsMux wraps a segment's audio in MPEG-TS: PAT, PMT (audio stream type, and an ID3 stream
// when title is set), one PES of the audio, one of the ID3 tag.
type tsMux struct{ cc map[int]byte }

func (m *tsMux) packets(pid int, start bool, payload []byte) []byte {
	if m.cc == nil {
		m.cc = map[int]byte{}
	}
	var out []byte
	first := true
	for len(payload) > 0 || first {
		p := make([]byte, tsPacket)
		p[0] = 0x47
		p[1] = byte(pid >> 8 & 0x1f)
		if start && first {
			p[1] |= 0x40
		}
		p[2] = byte(pid)
		room := tsPacket - 4
		n := min(room, len(payload))
		if n < room { // stuffing in an adaptation field
			p[3] = 0x30 | m.cc[pid]&0xf
			af := room - n - 1
			p[4] = byte(af)
			if af > 0 {
				p[5] = 0
				for i := 6; i < 5+af; i++ {
					p[i] = 0xff
				}
			}
			copy(p[5+af:], payload[:n])
		} else {
			p[3] = 0x10 | m.cc[pid]&0xf
			copy(p[4:], payload[:n])
		}
		m.cc[pid]++
		payload = payload[n:]
		out = append(out, p...)
		first = false
	}
	return out
}

func psi(tableID byte, body []byte) []byte {
	sec := []byte{tableID, 0xb0, 0, 0, 1, 0xc1, 0, 0}
	sec = append(sec, body...)
	n := len(sec) - 3 + 4
	sec[1], sec[2] = 0xb0|byte(n>>8), byte(n)
	sec = append(sec, 0, 0, 0, 0) // CRC (not checked)
	return append([]byte{0}, sec...)
}

func pes(streamID byte, payload []byte) []byte {
	h := []byte{0, 0, 1, streamID, 0, 0, 0x80, 0, 0}
	return append(h, payload...)
}

func (m *tsMux) segment(audio []byte, streamType byte, title string) []byte {
	var out []byte
	out = append(out, m.packets(0, true, psi(0, []byte{0, 1, 0xe1, 0x00}))...) // program 1 -> PMT 0x100
	pmt := []byte{0xe1, 0x01, 0xf0, 0x00, streamType, 0xe1, 0x01, 0xf0, 0x00}
	if title != "" {
		pmt = append(pmt, 0x15, 0xe1, 0x02, 0xf0, 0x00)
	}
	out = append(out, m.packets(0x100, true, psi(2, pmt))...)
	out = append(out, m.packets(0x101, true, pes(0xc0, audio))...)
	if title != "" {
		out = append(out, m.packets(0x102, true, pes(0xbd, id3Tag(title)))...)
	}
	return out
}

// id3Tag is an ID3v2.4 tag with "Artist - Title" as TPE1 and TIT2.
func id3Tag(s string) []byte {
	artist, title, _ := strings.Cut(s, " - ")
	frame := func(id, v string) []byte {
		b := []byte(id)
		n := len(v) + 1
		b = append(b, byte(n>>21&0x7f), byte(n>>14&0x7f), byte(n>>7&0x7f), byte(n&0x7f), 0, 0, 3)
		return append(b, v...)
	}
	body := append(frame("TPE1", artist), frame("TIT2", title)...)
	n := len(body)
	return append([]byte{'I', 'D', '3', 4, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}, body...)
}

func box(typ string, parts ...[]byte) []byte {
	var body []byte
	for _, p := range parts {
		body = append(body, p...)
	}
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], typ)
	return append(b, body...)
}

// fmp4Init is an init segment whose one track is AAC with the stream's AudioSpecificConfig.
func fmp4Init(firstFrame []byte) []byte { return fmp4InitASC(adtsASC(firstFrame)) }

// adtsASC is the AudioSpecificConfig an ADTS frame's header implies.
func adtsASC(frame []byte) []byte {
	h, _ := parseADTS(frame)
	return []byte{byte(h.aot<<3 | h.sfi>>1), byte(h.sfi&1<<7 | h.channels<<3)}
}

// fmp4InitASC is an init segment whose one track is AAC with the configuration asc.
func fmp4InitASC(asc []byte) []byte {
	dsi := append([]byte{0x05, byte(len(asc))}, asc...)
	dcd := append([]byte{0x04, byte(13 + len(dsi)), 0x40, 0x15, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, dsi...)
	es := append([]byte{0x03, byte(3 + len(dcd)), 0, 1, 0}, dcd...)
	esds := box("esds", []byte{0, 0, 0, 0}, es)
	mp4a := box("mp4a", make([]byte, 28), esds)
	stsd := box("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, mp4a)
	return append(box("ftyp", []byte("iso6")), box("moov", box("trak", box("mdia", box("minf", box("stbl", stsd)))))...)
}

// fmp4Fragment is moof (sizes in trun) and mdat with the segment's access units.
func fmp4Fragment(adts []byte) []byte {
	var sizes, data []byte
	n := 0
	for i := 0; i < len(adts); {
		h, ok := parseADTS(adts[i:])
		if !ok {
			break
		}
		au := adts[i+7 : i+h.length]
		sizes = binary.BigEndian.AppendUint32(sizes, uint32(len(au)))
		data = append(data, au...)
		i += h.length
		n++
	}
	trun := box("trun", []byte{0, 0, 0x02, 0x00}, binary.BigEndian.AppendUint32(nil, uint32(n)), sizes)
	tfhd := box("tfhd", []byte{0, 0, 0, 0, 0, 0, 0, 1})
	return append(box("moof", box("traf", tfhd, trun)), box("mdat", data)...)
}

func aesEncrypt(key, iv, data []byte) []byte {
	pad := aes.BlockSize - len(data)%aes.BlockSize
	data = append(append([]byte(nil), data...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, _ := aes.NewCipher(key)
	out := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	return out
}

// ---- a rolling HLS station on loopback ----

type hlsForm string

const (
	formPacked hlsForm = "packed"
	formTS     hlsForm = "ts"
	formFMP4   hlsForm = "fmp4"
)

type hlsStation struct {
	srv       *httptest.Server
	mu        sync.Mutex
	segs      [][]byte // the segments' bytes as served (muxed, encrypted)
	window    int      // segments in the playlist
	head      int64    // media sequence of the first listed segment
	frozen    atomic.Bool
	gone      atomic.Bool // the playlist answers 404
	missing   int64       // a segment answering 404 (sequence number), -1 none
	method    string      // EXT-X-KEY METHOD, "" none
	key       []byte
	mapPath   string
	disc      int64 // the sequence number that starts with a discontinuity, -1 none
	playlists atomic.Int32
	served    atomic.Int64 // segments served
	variants  []string     // a master playlist's variant lines, before the media one
	initData  []byte       // the fMP4 init segment (as served)
	iv        []byte       // EXT-X-KEY's IV, nil: the sequence number
	asked     atomic.Value // the last playlist path asked for
}

func newHLSStation(t *testing.T, segs [][]byte) *hlsStation {
	st := &hlsStation{segs: segs, window: 4, missing: -1, disc: -1}
	st.srv = httptest.NewServer(http.HandlerFunc(st.serve))
	t.Cleanup(st.srv.Close)
	return st
}

func (st *hlsStation) serve(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	p := r.URL.Path
	switch {
	case p == "/master.m3u8":
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		fmt.Fprintln(w, "#EXTM3U")
		for _, v := range st.variants {
			fmt.Fprintln(w, v)
		}
	case strings.HasSuffix(p, ".m3u8"):
		st.asked.Store(p)
		if st.gone.Load() {
			http.NotFound(w, r)
			return
		}
		st.playlists.Add(1)
		if !st.frozen.Load() && int(st.head)+st.window < len(st.segs) {
			st.head++ // the window rolls one segment a request
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		fmt.Fprintf(w, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:0.2\n#EXT-X-MEDIA-SEQUENCE:%d\n", st.head)
		if st.method != "" {
			if st.iv != nil {
				fmt.Fprintf(w, "#EXT-X-KEY:METHOD=%s,URI=\"key.bin\",IV=0x%x\n", st.method, st.iv)
			} else {
				fmt.Fprintf(w, "#EXT-X-KEY:METHOD=%s,URI=\"key.bin\"\n", st.method)
			}
		}
		if st.mapPath != "" {
			fmt.Fprintf(w, "#EXT-X-MAP:URI=%q\n", st.mapPath)
		}
		for i := st.head; i < st.head+int64(st.window) && int(i) < len(st.segs); i++ {
			if i == st.disc {
				fmt.Fprintln(w, "#EXT-X-DISCONTINUITY")
			}
			fmt.Fprintf(w, "#EXTINF:0.2,\nseg/%d\n", i)
		}
	case p == "/key.bin":
		_, _ = w.Write(st.key)
	case p == "/init.mp4":
		_, _ = w.Write(st.initData)
	case strings.HasPrefix(p, "/seg/"):
		var i int64
		_, _ = fmt.Sscan(strings.TrimPrefix(p, "/seg/"), &i)
		if i == st.missing || int(i) >= len(st.segs) {
			http.NotFound(w, r)
			return
		}
		st.served.Add(1)
		_, _ = w.Write(st.segs[i])
	default:
		http.NotFound(w, r)
	}
}

// hlsCase builds a station's segments: frames of a codec in a form, encrypted or clear.
type hlsCase struct {
	c       liveTestCodec
	form    hlsForm
	encrypt bool
}

func (hc hlsCase) segments(t *testing.T, st *hlsStation, title string) [][]byte {
	isADTS := hc.c.codec != "mp3"
	frames := 40
	raw := splitFrames(bytes.Repeat(hc.c.audio(), 3), isADTS, frames)
	if len(raw) < 12 {
		t.Fatalf("%d segments", len(raw))
	}
	raw = raw[:12]
	var mux tsMux
	out := make([][]byte, len(raw))
	for i, seg := range raw {
		switch hc.form {
		case formPacked:
			out[i] = seg
		case formTS:
			typ := byte(0x0f)
			if !isADTS {
				typ = 0x03
			}
			out[i] = mux.segment(seg, typ, title)
		case formFMP4:
			out[i] = fmp4Fragment(seg)
		}
	}
	if hc.form == formFMP4 {
		st.initData = fmp4Init(raw[0])
		st.mapPath = "init.mp4"
	}
	if hc.encrypt {
		st.method = "AES-128"
		st.key = []byte("0123456789abcdef")
		if hc.form == formFMP4 {
			// An encrypted init segment needs the IV given (RFC 8216, 4.3.2.5): all use it.
			st.iv = []byte("fedcba9876543210")
			st.initData = aesEncrypt(st.key, st.iv, st.initData)
		}
		for i := range out {
			iv := st.iv
			if iv == nil {
				iv = make([]byte, 16)
				binary.BigEndian.PutUint64(iv[8:], uint64(i))
			}
			out[i] = aesEncrypt(st.key, iv, out[i])
		}
	}
	return out
}

func hlsPlayer(t *testing.T, st *hlsStation, path string, q int) *Player {
	t.Helper()
	srv := st.srv
	// The output takes the audio as it comes, so the ring never fills and decoding goes on.
	out := &drainOutput{stop: make(chan struct{})}
	p := newPlayer(out)
	go p.manage()
	t.Cleanup(func() { close(out.stop); p.Close() })
	_ = p.out.start(p.readPCM)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL + path, TrackID: "hls", Format: "HLS_128", Live: true, Codec: "hls", Quality: q}, 0); err != nil {
		t.Fatal(err)
	}
	return p
}

// hlsCodecs are the codec rows whose frames HLS carries in each form (fMP4: AAC only).
func hlsCases() []hlsCase {
	var cs []hlsCase
	for _, c := range liveTestCodecs {
		for _, f := range []hlsForm{formPacked, formTS, formFMP4} {
			if f == formFMP4 && c.codec == "mp3" {
				continue
			}
			for _, enc := range []bool{false, true} {
				cs = append(cs, hlsCase{c, f, enc})
			}
		}
	}
	return cs
}

// Every segment form, with every codec this build decodes, clear and AES-128: the station
// plays from the live edge, segments in order, and a timed-ID3 title (TS) follows it.
func TestHLSForms(t *testing.T) {
	for _, hc := range hlsCases() {
		name := fmt.Sprintf("%s/%s/encrypted=%v", hc.c.name, hc.form, hc.encrypt)
		t.Run(name, func(t *testing.T) {
			st := newHLSStation(t, nil)
			title := ""
			if hc.form == formTS {
				title = "Artist - TS title"
			}
			st.segs = hc.segments(t, st, title)
			p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
			waitLive(t, "playing", func() bool { return p.State() == Playing })
			if title != "" {
				waitLive(t, "the TS title", func() bool { s, _ := p.LiveTitle(); return s == title })
			}
			cur := p.cur.Load()
			at := cur.decoded.Load()
			waitLive(t, "more segments", func() bool { return st.served.Load() >= 6 && cur.decoded.Load() > at })
			if e := p.LastError(); e != "" {
				t.Fatalf("error %q", e)
			}
		})
	}
}

// A master playlist: one variant, picked by the station rule from BANDWIDTH and CODECS.
func TestHLSMaster(t *testing.T) {
	c := liveTestCodecs[0] // mp3
	st := newHLSStation(t, nil)
	st.segs = hlsCase{c, formPacked, false}.segments(t, st, "")
	st.variants = []string{
		`#EXT-X-STREAM-INF:BANDWIDTH=64000,CODECS="mp4a.40.34"`, "low.m3u8",
		`#EXT-X-STREAM-INF:BANDWIDTH=128000,CODECS="mp4a.40.34"`, "high.m3u8",
	}
	p := hlsPlayer(t, st, "/master.m3u8", deezer.QualityNormal)
	waitLive(t, "playing", func() bool { return p.State() == Playing })
	if got, _ := st.asked.Load().(string); got != "/high.m3u8" {
		t.Fatalf("variant %q, want /high.m3u8 (128 kbps is within Normal's cap)", got)
	}
}

// A discontinuity that changes the codec (AAC to MP3) starts a new decoder and plays on.
func TestHLSDiscontinuity(t *testing.T) {
	if len(liveTestCodecs) < 2 {
		t.Skip("needs a second codec")
	}
	a := hlsCase{liveTestCodecs[1], formPacked, false}
	b := hlsCase{liveTestCodecs[0], formPacked, false}
	st := newHLSStation(t, nil)
	sa, sb := a.segments(t, st, ""), b.segments(t, st, "")
	st.segs = slices.Concat(sa[:6], sb[:6])
	st.disc = 6
	p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
	waitLive(t, "the second codec's segments", func() bool { return st.served.Load() >= 10 })
	cur := p.cur.Load()
	at := cur.decoded.Load()
	waitLive(t, "audio after the discontinuity", func() bool { return cur.decoded.Load() > at })
	if e := p.LastError(); e != "" {
		t.Fatalf("error %q", e)
	}
}

// A pause stops the station's fetches; a resume reads the playlist again from the live edge
// and plays.
func TestHLSPause(t *testing.T) {
	hc := hlsCase{liveTestCodecs[0], formPacked, false}
	st := newHLSStation(t, nil)
	st.segs = hc.segments(t, st, "")
	p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
	waitLive(t, "playing", func() bool { return p.State() == Playing })
	p.Pause()
	if p.State() != Paused {
		t.Fatalf("state %v, want paused", p.State())
	}
	// Fetches in flight at the pause may land; after that nothing is asked for.
	time.Sleep(300 * time.Millisecond)
	lists, segs := st.playlists.Load(), st.served.Load()
	time.Sleep(600 * time.Millisecond)
	if st.playlists.Load() != lists || st.served.Load() != segs {
		t.Fatalf("paused station fetched: playlists %d -> %d, segments %d -> %d", lists, st.playlists.Load(), segs, st.served.Load())
	}
	p.Resume()
	waitLive(t, "the playlist read again", func() bool { return st.playlists.Load() > lists })
	waitLive(t, "playing again", func() bool { return p.State() == Playing })
	if e := p.LastError(); e != "" {
		t.Fatalf("error %q", e)
	}
}

// A segment that answers 404 and a playlist that stops updating reconnect, with the same
// backoff, and play on; a playlist that is gone (404) and a key system end the play.
func TestHLSFailures(t *testing.T) {
	prev := liveWaits
	liveWaits = []time.Duration{20 * time.Millisecond}
	t.Cleanup(func() { liveWaits = prev })
	c := liveTestCodecs[0]

	t.Run("missing segment", func(t *testing.T) {
		st := newHLSStation(t, nil)
		st.segs = hlsCase{c, formPacked, false}.segments(t, st, "")
		st.missing = 4
		p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
		waitLive(t, "segments past the missing one", func() bool { return st.served.Load() >= 7 })
		if p.State() == Errored {
			t.Fatalf("errored: %q", p.LastError())
		}
	})
	t.Run("stalled playlist", func(t *testing.T) {
		st := newHLSStation(t, nil)
		st.segs = hlsCase{c, formPacked, false}.segments(t, st, "")
		p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
		waitLive(t, "playing", func() bool { return p.State() == Playing })
		st.frozen.Store(true)
		at := st.playlists.Load()
		waitLive(t, "a reconnect", func() bool { return p.LiveReconnecting() || st.playlists.Load() > at+8 })
		if p.State() == Errored {
			t.Fatalf("errored: %q", p.LastError())
		}
	})
	t.Run("playlist gone", func(t *testing.T) {
		st := newHLSStation(t, nil)
		st.segs = hlsCase{c, formPacked, false}.segments(t, st, "")
		st.gone.Store(true)
		p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
		waitLive(t, "the error", func() bool { return p.State() == Errored })
		if !strings.Contains(p.LastError(), "404") {
			t.Fatalf("error %q", p.LastError())
		}
	})
	t.Run("key system", func(t *testing.T) {
		st := newHLSStation(t, nil)
		st.segs = hlsCase{c, formPacked, false}.segments(t, st, "")
		st.method = "SAMPLE-AES"
		p := hlsPlayer(t, st, "/live.m3u8", deezer.QualityHigh)
		waitLive(t, "the error", func() bool { return p.State() == Errored })
		if !strings.Contains(p.LastError(), "key system") {
			t.Fatalf("error %q", p.LastError())
		}
	})
}

// The playlist parser: attributes with quoted commas, relative and absolute URIs, keys,
// sequence numbers.
func TestParsePlaylist(t *testing.T) {
	base, _ := url.Parse("https://cdn.example/radio/live.m3u8?token=1")
	pl, err := parsePlaylist([]byte("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXT-X-MEDIA-SEQUENCE:100\n"+
		"#EXT-X-KEY:METHOD=AES-128,URI=\"keys/k1\",IV=0x0000000000000000000000000000000a\n"+
		"#EXTINF:6.0,Artist - Song\na.ts\n#EXT-X-DISCONTINUITY\n#EXTINF:6.0,title=\"x\"\nhttps://other.example/b.ts\n"), base)
	if err != nil {
		t.Fatal(err)
	}
	if pl.master || pl.target != 6*time.Second || len(pl.segments) != 2 {
		t.Fatalf("%+v", pl)
	}
	a, b := pl.segments[0], pl.segments[1]
	if a.seq != 100 || a.uri != "https://cdn.example/radio/a.ts" || a.title != "Artist - Song" || a.key.uri != "https://cdn.example/radio/keys/k1" || a.key.iv[15] != 10 {
		t.Fatalf("first %+v %+v", a, a.key)
	}
	if b.seq != 101 || !b.discontinuity || b.uri != "https://other.example/b.ts" || b.title != "" {
		t.Fatalf("second %+v", b)
	}
	m, err := parsePlaylist([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=96000,CODECS=\"mp4a.40.5,avc1\"\nv1.m3u8\n"), base)
	if err != nil || !m.master || m.variants[0].codecs != "mp4a.40.5,avc1" || m.variants[0].bandwidth != 96000 {
		t.Fatalf("master %+v, %v", m, err)
	}
}

// What a stream's first bytes are.
func TestSniffCodec(t *testing.T) {
	for _, c := range []struct {
		b    []byte
		want string
	}{
		{[]byte("#EXTM3U\n"), "hls"},
		{makeMP3(3), "mp3"},
		{append(id3Tag("A - B"), makeMP3(3)...), "mp3"},
		{[]byte("not audio at all, really not"), ""},
	} {
		if got := sniffCodec(c.b); got != c.want {
			t.Errorf("sniff %q = %q, want %q", c.b[:min(12, len(c.b))], got, c.want)
		}
	}
}

// Whatever comes, the playlist parser, the TS demuxer and the MP4 parsers neither panic nor
// loop (go test -fuzz).
func FuzzPlaylist(f *testing.F) {
	f.Add([]byte("#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6,\na.ts\n"))
	f.Add([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1,CODECS=\"a,\"b\"\nx\n"))
	base, _ := url.Parse("https://h/p.m3u8")
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = parsePlaylist(b, base) })
}

func FuzzTS(f *testing.F) {
	var m tsMux
	f.Add(m.segment(makeMP3(5), 0x03, "A - B"))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = newTSDemux(func(string) {}).demux(b, nil) })
}

func FuzzMP4(f *testing.F) {
	f.Add(fmp4Init(append([]byte{0xff, 0xf1, 0x50, 0x80, 0x01, 0x1f, 0xfc}, 0)))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = fragmentSamples(nil, b)
		_, _ = mp4AAC(mp4Find(b, "moov"))
		_, _ = newProgressiveMP4(bytes.NewReader(b))
		id3Title(b)
	})
}

// One TS segment of about 10 s of AAC through the HLS path (fetch on loopback, demux, the
// ring): allocations and bytes per segment.
func BenchmarkHLSSegment(b *testing.B) {
	var mux tsMux
	seg := mux.segment(makeADTS(430, 2, 4), 0x0f, "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(seg) }))
	defer srv.Close()
	ring := newPCMRing(1 << 20)
	h := &hlsSession{ctx: context.Background(), hc: srv.Client(), onTitle: func(string) {}}
	h.write = func(p []byte) error {
		ring.flush()
		return nil
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(seg)))
	for b.Loop() {
		if err := h.segment(hlsSegment{uri: srv.URL + "/seg"}); err != nil {
			b.Fatal(err)
		}
	}
}

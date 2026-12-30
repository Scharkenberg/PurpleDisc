package audio

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The metadata blocks come out and the audio passes byte for byte, whatever sizes the
// network delivers and the decoder asks for: the stream starts with metaint audio bytes.
func TestICYReaderKeepsAudio(t *testing.T) {
	const metaint = 1000
	audio := make([]byte, 10*metaint+123)
	for i := range audio {
		audio[i] = byte(i*7 + 3)
	}
	var wire []byte
	titles := [][]byte{[]byte("StreamTitle='A - B';"), nil, []byte("StreamTitle='C - D';")}
	for i, block := 0, 0; i < len(audio); i += metaint {
		wire = append(wire, audio[i:min(i+metaint, len(audio))]...)
		if i+metaint <= len(audio) {
			wire = append(wire, icyBlock(titles[block%len(titles)])...)
			block++
		}
	}
	for _, step := range []int{1, 7, 999, 1000, 1001, 4096} {
		var got []string
		ir := &icyReader{r: &chunked{b: wire, step: step}, metaint: metaint, onTitle: func(s string) { got = append(got, s) }}
		out, err := io.ReadAll(ir)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, audio) {
			t.Fatalf("step %d: %d audio bytes out of %d, or changed", step, len(out), len(audio))
		}
		if len(got) == 0 || got[0] != "A - B" {
			t.Fatalf("step %d: titles %q", step, got)
		}
	}
}

// chunked reads b at most step bytes at a time.
type chunked struct {
	b    []byte
	step int
}

func (c *chunked) Read(p []byte) (int, error) {
	if len(c.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p[:min(len(p), c.step)], c.b)
	c.b = c.b[n:]
	return n, nil
}

func TestStreamTitle(t *testing.T) {
	for _, c := range []struct {
		meta  string
		title string
		ok    bool
	}{
		{"StreamTitle='Artist - Song';StreamUrl='';\x00\x00\x00", "Artist - Song", true},
		{"StreamTitle='';\x00", "", true},
		{"StreamTitle='It''s - Me';", "It''s - Me", true}, // the quote doubled as some servers send it
		{"StreamUrl='http://x';", "", false},
		{"StreamTitle='Caf\xe9 - D\xfcsseldorf';", "Café - Düsseldorf", true}, // Latin-1
		{"StreamTitle='Café';", "Café", true},                                 // UTF-8 kept
		{"StreamTitle='no end", "no end", true},
	} {
		title, ok := StreamTitle([]byte(c.meta))
		if title != c.title || ok != c.ok {
			t.Errorf("StreamTitle(%q) = %q, %v; want %q, %v", c.meta, title, ok, c.title, c.ok)
		}
	}
}

// icyBlock is one ICY metadata block: its length byte and the text padded to 16 bytes;
// nil gives an empty block (length 0, no change).
func icyBlock(meta []byte) []byte {
	if meta == nil {
		return []byte{0}
	}
	n := (len(meta) + 15) / 16
	b := make([]byte, 1+n*16)
	b[0] = byte(n)
	copy(b[1:], meta)
	return b
}

// icyStation is a radio station on loopback: an endless MP3 stream, with ICY metadata
// every metaint bytes when asked for it (titles in turn, the last one repeated). status
// answers a request with something other than the stream when it returns non-zero; cut
// ends the response after that many bytes when it returns non-zero. requests counts the
// stream requests; open is the number of responses under way.
type icyStation struct {
	srv      *httptest.Server
	requests atomic.Int32
	open     atomic.Int32
	// hold, when set before the first request, holds the stream after its first block
	// until it is closed.
	hold chan struct{}
}

func newICYStation(t *testing.T, c liveTestCodec, metaint int, titles [][]byte, status func(n int32) int, cut func(n int32) int) *icyStation {
	t.Helper()
	st := &icyStation{}
	audio := c.audio()
	st.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := st.requests.Add(1)
		if code := status(n); code != 0 {
			http.Error(w, "gone", code)
			return
		}
		st.open.Add(1)
		defer st.open.Add(-1)
		icy := r.Header.Get("Icy-MetaData") == "1" && metaint > 0
		w.Header().Set("Content-Type", c.ctype)
		if icy {
			w.Header().Set("icy-metaint", strconv.Itoa(metaint))
		}
		w.WriteHeader(http.StatusOK)
		limit := cut(n)
		sent, block, pos := 0, 0, 0
		for r.Context().Err() == nil {
			step := 4096
			if icy {
				step = metaint
			}
			chunk := make([]byte, 0, step+64)
			for len(chunk) < step {
				k := min(step-len(chunk), len(audio)-pos)
				chunk = append(chunk, audio[pos:pos+k]...)
				pos = (pos + k) % len(audio)
			}
			if icy {
				chunk = append(chunk, icyBlock(titles[min(block, len(titles)-1)])...)
				block++
			}
			if limit > 0 && sent+len(chunk) > limit {
				_, _ = w.Write(chunk[:limit-sent])
				return // a dropped connection
			}
			if _, err := w.Write(chunk); err != nil {
				return
			}
			sent += len(chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if block == 1 && st.hold != nil {
				select {
				case <-st.hold:
				case <-r.Context().Done():
					return
				}
			}
		}
	}))
	t.Cleanup(st.srv.Close)
	return st
}

func never(int32) int { return 0 }

func livePlayer(t *testing.T, c liveTestCodec, url string) *Player {
	t.Helper()
	p := newPlayer(&mockOutput{})
	go p.manage()
	t.Cleanup(p.Close)
	if err := p.Play(&deezer.StreamPlan{CDNURL: url, TrackID: "777", Format: c.format, Live: true, Codec: c.codec}, 0); err != nil {
		t.Fatal(err)
	}
	return p
}

// liveTestCodec is a codec the live tests run with: its test audio (an endless stream is the
// audio repeated; it starts and ends on a frame), its Content-Type and plan format, and the
// bytes of one second of it.
type liveTestCodec struct {
	name, codec, ctype, format string
	audio                      func() []byte
	perSec                     int64
}

// liveTestCodecs are every codec the live path decodes: each live test runs once per row.
var liveTestCodecs = []liveTestCodec{
	{"mp3", "mp3", "audio/mpeg", "MP3_128", func() []byte { return makeMP3(400) }, 128_000 / 8},
	{"aac", "aac", "audio/aac", "AAC_64", func() []byte { return makeADTS(400, 2, 4) }, adtsSilentLen(2) * 44100 / 1024},
}

// forCodecs runs fn as a subtest per codec.
func forCodecs(t *testing.T, fn func(t *testing.T, c liveTestCodec)) {
	for _, c := range liveTestCodecs {
		t.Run(c.name, func(t *testing.T) { fn(t, c) })
	}
}

func waitLive(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The titles a station sends follow it, an empty block changes nothing, Latin-1 is read as
// such; the stream plays with no length and no file.
func TestLiveTitles(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		titles := [][]byte{[]byte("StreamTitle='Artist - One';"), nil, nil, []byte("StreamTitle='Caf\xe9 - Two';")}
		st := newICYStation(t, c, 2048, titles, never, never)
		st.hold = make(chan struct{})
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "the first title", func() bool { s, _ := p.LiveTitle(); return s == "Artist - One" })
		news := p.LiveNews()
		if news == nil {
			t.Fatal("no news channel while a station plays")
		}
		select { // the connect and the first title
		case <-news:
		default:
			t.Fatal("no news of the first title")
		}
		close(st.hold)
		select { // the follower wakes for the next title instead of looking every second
		case <-news:
		case <-time.After(10 * time.Second):
			t.Fatal("no news of the second title")
		}
		waitLive(t, "the Latin-1 title", func() bool { s, _ := p.LiveTitle(); return s == "Café - Two" })
		if _, seq := p.LiveTitle(); seq != 2 {
			t.Fatalf("title count %d, want 2 (empty blocks change nothing)", seq)
		}
		waitLive(t, "playing", func() bool { return p.State() == Playing })
		if !p.IsLive() || p.DurationMS() != 0 {
			t.Fatalf("live %v, length %d", p.IsLive(), p.DurationMS())
		}
		cur := p.cur.Load()
		if cur.sb.f != nil {
			t.Fatal("a station's stream went to a file")
		}
		if n := cur.live.buf.buffered(); n > liveBufMax {
			t.Fatalf("buffer holds %d bytes, more than %d", n, liveBufMax)
		}
	})
}

// A station that sends no metadata plays, with no title.
func TestLiveWithoutMetadata(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		st := newICYStation(t, c, 0, nil, never, never)
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "playing", func() bool { return p.State() == Playing })
		if s, seq := p.LiveTitle(); s != "" || seq != 0 {
			t.Fatalf("title %q (%d), want none", s, seq)
		}
	})
}

// A stream that is gone (404) ends the play Errored at once, not reconnecting.
func TestLiveGone(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		st := newICYStation(t, c, 0, nil, func(int32) int { return http.StatusNotFound }, never)
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "the error", func() bool { return p.State() == Errored })
		if e := p.LastError(); !strings.Contains(e, "404") {
			t.Fatalf("error %q, want the status", e)
		}
		if n := st.requests.Load(); n != 1 {
			t.Fatalf("%d requests, want 1 (a 404 is not retried)", n)
		}
	})
}

// A dropped connection reconnects after the wait and plays on; a server error is retried too.
func TestLiveReconnects(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		prev := liveWaits
		liveWaits = []time.Duration{20 * time.Millisecond}
		t.Cleanup(func() { liveWaits = prev })
		st := newICYStation(t, c, 0, nil,
			func(n int32) int {
				if n == 2 {
					return http.StatusServiceUnavailable
				}
				return 0
			},
			func(n int32) int {
				if n == 1 {
					return 64 << 10 // the first connection drops after 64 KB
				}
				return 0
			})
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "the third connection", func() bool { return st.requests.Load() >= 3 && st.open.Load() == 1 })
		// Reconnecting clears once the new connection's first bytes arrive.
		waitLive(t, "playing on the new connection", func() bool { return p.State() == Playing && !p.LiveReconnecting() })
		if p.LastError() != "" {
			t.Fatalf("error %q after the stream came back", p.LastError())
		}
	})
}

// A pause disconnects; a resume connects again at the live edge.
func TestLivePauseReconnects(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		st := newICYStation(t, c, 0, nil, never, never)
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "playing", func() bool { return p.State() == Playing })
		p.Pause()
		waitLive(t, "the connection to close", func() bool { return st.open.Load() == 0 })
		if p.State() != Paused {
			t.Fatalf("state %v, want paused", p.State())
		}
		before := st.requests.Load()
		p.Resume()
		waitLive(t, "a new connection", func() bool { return st.requests.Load() > before && st.open.Load() == 1 })
		waitLive(t, "playing again", func() bool { return p.State() == Playing })
	})
}

// A station has no position: a seek and a speed change do nothing.
func TestLiveRefusesSeek(t *testing.T) {
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		st := newICYStation(t, c, 0, nil, never, never)
		p := livePlayer(t, c, st.srv.URL)
		waitLive(t, "playing", func() bool { return p.State() == Playing })
		p.SeekMS(60000)
		p.SetSpeed(2)
		cur := p.cur.Load()
		if cur.seekTo.Load() != -1 || speedOf(&cur.speed) != 1 {
			t.Fatalf("seek %d, speed %v: a station took them", cur.seekTo.Load(), speedOf(&cur.speed))
		}
		if p.State() != Playing {
			t.Fatalf("state %v after a seek", p.State())
		}
	})
}

// drainOutput takes the audio as fast as the player gives it, so a stream runs at the speed
// of the network.
type drainOutput struct {
	mockOutput
	stop chan struct{}
}

func (d *drainOutput) start(read func([]byte) int) error {
	go func() {
		buf := make([]byte, 16<<10)
		for {
			select {
			case <-d.stop:
				return
			default:
			}
			read(buf)
		}
	}()
	return nil
}

// Thirty minutes of a station through the player at network speed, per codec: the heap after
// it is the heap after its first 200 seconds, give or take a few MB.
func TestLiveMemorySteady(t *testing.T) {
	if testing.Short() {
		t.Skip("streams thirty minutes of audio per codec")
	}
	forCodecs(t, func(t *testing.T, c liveTestCodec) {
		var sent atomic.Int64
		audio := c.audio()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", c.ctype)
			for r.Context().Err() == nil {
				n, err := w.Write(audio)
				sent.Add(int64(n))
				if err != nil {
					return
				}
			}
		}))
		t.Cleanup(srv.Close)
		out := &drainOutput{stop: make(chan struct{})}
		p := newPlayer(out)
		go p.manage()
		t.Cleanup(func() { close(out.stop); p.Close() })
		_ = p.out.start(p.readPCM)
		if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL, TrackID: "1", Format: c.format, Live: true, Codec: c.codec}, 0); err != nil {
			t.Fatal(err)
		}
		heapAt := func(bytes int64) uint64 {
			deadline := time.Now().Add(3 * time.Minute)
			for sent.Load() < bytes {
				if time.Now().After(deadline) {
					t.Fatalf("only %d of %d bytes streamed", sent.Load(), bytes)
				}
				time.Sleep(20 * time.Millisecond)
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return m.HeapInuse
		}
		early := heapAt(200 * c.perSec)
		late := heapAt(30 * 60 * c.perSec)
		t.Logf("heap in use after 200 s: %d KB, after 30 min (%d KB streamed): %d KB", early>>10, sent.Load()>>10, late>>10)
		if late > early+4<<20 {
			t.Fatalf("heap grew from %d KB to %d KB over the stream", early>>10, late>>10)
		}
		// The bytes can all be on their way before the decoder's first audio reaches the output
		// (a phone, measured): the play is judged once it is under way.
		waitLive(t, "playing", func() bool { return p.State() == Playing || p.LastError() != "" })
		if e := p.LastError(); e != "" {
			t.Fatalf("state %v, error %q", p.State(), e)
		}
	})
}

package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio/aac"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// mp4Patch finds box typ's payload in an MP4 file and calls fn on it, in place.
func mp4Patch(t *testing.T, file []byte, typ string, fn func(payload []byte)) {
	t.Helper()
	i := bytes.Index(file, []byte(typ))
	if i < 4 {
		t.Fatalf("no %s box", typ)
	}
	size := int(binary.BigEndian.Uint32(file[i-4:]))
	fn(file[i+4 : i-4+size])
}

// A sample-to-chunk entry with first_chunk 0 is refused, not indexed at -1.
func TestMP4ChunkZero(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), true)
	mp4Patch(t, file, "stsc", func(p []byte) { binary.BigEndian.PutUint32(p[8:], 0) })
	if _, err := newProgressiveMP4(bytes.NewReader(file)); err == nil {
		t.Fatal("a first_chunk of 0 was accepted")
	}
}

// A fixed sample size with a huge count allocates nothing for it: the count is bounded by
// what the chunks can hold.
func TestMP4HugeSampleCount(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), true)
	mp4Patch(t, file, "stsz", func(p []byte) {
		binary.BigEndian.PutUint32(p[4:], 9)          // a fixed size
		binary.BigEndian.PutUint32(p[8:], 0xfffffff0) // a count no file holds
	})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	m, err := newProgressiveMP4(bytes.NewReader(file))
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("allocated %d MB for a 9-byte sample size", grew>>20)
	}
	if err == nil && len(m.sizes) > 20 {
		t.Fatalf("%d samples from a file of 20", len(m.sizes))
	}
}

// A sample size no access unit has is refused when the table is read, not allocated when the
// sample is.
func TestMP4HugeSampleSize(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), true)
	mp4Patch(t, file, "stsz", func(p []byte) { binary.BigEndian.PutUint32(p[4:], 1<<30) })
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	m, err := newProgressiveMP4(bytes.NewReader(file))
	if err == nil {
		_, _ = m.sample(0)
	}
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("allocated %d MB for one sample", grew>>20)
	}
	if err == nil {
		t.Fatal("a 1 GiB sample size was accepted")
	}
}

// A chunk that claims millions of samples gets no more than the file's bytes can hold.
func TestMP4HugeSamplesPerChunk(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), true)
	mp4Patch(t, file, "stsz", func(p []byte) {
		binary.BigEndian.PutUint32(p[4:], 9)       // a fixed size
		binary.BigEndian.PutUint32(p[8:], 1<<24-1) // as many as the bound allows
	})
	mp4Patch(t, file, "stsc", func(p []byte) { binary.BigEndian.PutUint32(p[12:], 1<<24) })
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	m, err := newProgressiveMP4(bytes.NewReader(file))
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("allocated %d MB for a %d-byte file", grew>>20, len(file))
	}
	if err == nil && m.count() > len(file)/9 {
		t.Fatalf("%d samples of 9 bytes in a %d-byte file", m.count(), len(file))
	}
}

// An EXT-X-KEY IV that is not 16 bytes, or not hexadecimal, is refused, never handed to the
// cipher (keys come only from parsePlaylist).
func TestHLSIVLength(t *testing.T) {
	base, _ := url.Parse("https://h/p.m3u8")
	var keys []*hlsKey
	for _, iv := range []string{"0x00112233445566778899aabbccddeeff0011", "0xzz"} {
		pl, err := parsePlaylist([]byte("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\",IV="+iv+"\n#EXTINF:6,\na.ts\n"), base)
		if err != nil {
			t.Fatal(err)
		}
		if len(pl.segments) != 1 || pl.segments[0].key == nil || !pl.segments[0].key.badIV {
			t.Fatalf("IV %s was not marked", iv)
		}
		keys = append(keys, pl.segments[0].key)
	}
	h := &hlsSession{keyURI: "k"}
	for _, key := range keys {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("decrypt panicked: %v", r)
				}
			}()
			if _, err := h.decrypt(hlsSegment{key: key}, make([]byte, 32)); !errors.Is(err, errHLSKey) {
				t.Fatalf("decrypt answered %v, want the broken key", err)
			}
		}()
	}
}

// Junk with no ADTS in it ends the stream with an error once the bound is read, instead of
// being read for ever; frames after junk below the bound are kept.
func TestADTSLostBound(t *testing.T) {
	junk := &endlessJunk{}
	ar := newADTSReader(junk)
	done := make(chan error, 1)
	go func() { _, _, err := ar.next(); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, errADTSLost) {
			t.Fatalf("error %v, want errADTSLost", err)
		}
	case <-time.After(5 * time.Second):
		junk.stop.Store(true)
		t.Fatal("junk without ADTS was read for ever")
	}
	stream := append(bytes.Repeat([]byte{0x11}, 900<<10), makeADTS(30, 2, 4)...)
	ar = newADTSReader(bytes.NewReader(stream))
	n := 0
	for {
		if _, _, err := ar.next(); err != nil {
			break
		}
		n++
	}
	if n < 29 {
		t.Fatalf("%d frames after 900 KB of junk, want 30", n)
	}
}

type endlessJunk struct{ stop atomic.Bool }

func (j *endlessJunk) Read(p []byte) (int, error) {
	if j.stop.Load() {
		return 0, io.EOF
	}
	for i := range p {
		p[i] = 0x22
	}
	return len(p), nil
}

// An ID3 tag's size is its 10-byte header plus the syncsafe size (plus a 10-byte footer when
// its flag says so): a 63-byte body is 73, and both the sniff and the ADTS reader look past it.
func TestID3Size(t *testing.T) {
	tag := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 63}, make([]byte, 63)...)
	if n := deezer.ID3Size(tag); n != 73 {
		t.Fatalf("ID3Size %d, want 73", n)
	}
	footer := append([]byte(nil), tag...)
	footer[5] = 0x10
	if n := deezer.ID3Size(footer); n != 83 {
		t.Fatalf("ID3Size with a footer %d, want 83", n)
	}
	if n := deezer.ID3Size(tag[:9]); n != 0 {
		t.Fatalf("ID3Size of a cut header %d, want 0", n)
	}
	ar := newADTSReader(bytes.NewReader(append(append([]byte(nil), tag...), makeADTS(10, 2, 4)...)))
	n := 0
	for {
		if _, _, err := ar.next(); err != nil {
			break
		}
		n++
	}
	if n != 10 || ar.lost != 0 {
		t.Fatalf("%d frames, %d bytes searched past, after a 73-byte tag", n, ar.lost)
	}
	if c := sniffCodec(append(append([]byte(nil), tag...), makeMP3(4)...)); c != "mp3" {
		t.Fatalf("sniff past a 73-byte tag: %q", c)
	}
}

// A reader of an old generation never gets the new generation's bytes, and never (0, nil).
func TestRingReaderGeneration(t *testing.T) {
	for range 2000 {
		r := newPCMRing(4096)
		rd := r.reader()
		if err := r.put([]byte{1, 1, 1, 1}, r.seq()); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			r.flush()
			_ = r.put([]byte{2, 2, 2, 2}, r.seq())
			close(done)
		}()
		buf := make([]byte, 4)
		for {
			n, err := rd.Read(buf)
			if n == 0 && err == nil {
				t.Fatal("(0, nil) from the ring reader")
			}
			if n > 0 && buf[0] == 2 {
				t.Fatal("an old reader got the new generation's bytes")
			}
			if err != nil || n > 0 {
				break
			}
		}
		<-done
	}
}

// A target duration is clamped: a tiny one does not poll a thousand times a second, a huge
// one still polls.
func TestHLSTargetClamp(t *testing.T) {
	base, _ := url.Parse("https://h/p.m3u8")
	for _, c := range []struct {
		td   string
		want time.Duration
	}{{"0.001", time.Second}, {"1000000000", time.Minute}, {"6", 6 * time.Second}} {
		pl, err := parsePlaylist([]byte("#EXTM3U\n#EXT-X-TARGETDURATION:"+c.td+"\n#EXTINF:1,\na.ts\n"), base)
		if err != nil || pl.target != c.want {
			t.Errorf("target %s: %v, %v (want %v)", c.td, pl.target, err, c.want)
		}
	}
}

// A body over the cap is refused, not cut and used.
func TestHLSBodyCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, hlsMaxBody+100))
	}))
	defer srv.Close()
	h := &hlsSession{ctx: t.Context(), hc: srv.Client()}
	if _, _, err := h.get(srv.URL, false, nil); err == nil {
		t.Fatal("a body over the cap was used")
	}
}

// A playlist that ends (#EXT-X-ENDLIST) ends the play once its segments are played: no
// reconnect and no replay.
func TestHLSEndList(t *testing.T) {
	prev := liveWaits
	liveWaits = []time.Duration{20 * time.Millisecond}
	t.Cleanup(func() { liveWaits = prev })
	segs := splitFrames(makeMP3(120), false, 40)
	var lists atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".m3u8") {
			lists.Add(1)
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n")
			for i := range segs {
				fmt.Fprintf(w, "#EXTINF:1,\ns/%d\n", i)
			}
			fmt.Fprint(w, "#EXT-X-ENDLIST\n")
			return
		}
		var i int
		_, _ = fmt.Sscanf(r.URL.Path, "/s/%d", &i)
		_, _ = w.Write(segs[i])
	}))
	defer srv.Close()
	out := &drainOutput{stop: make(chan struct{})}
	p := newPlayer(out)
	go p.manage()
	t.Cleanup(func() { close(out.stop); p.Close() })
	_ = p.out.start(p.readPCM)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL + "/live.m3u8", TrackID: "end", Live: true, Codec: "hls"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "the end", func() bool { st := p.State(); return st == Stopped || st == Errored || p.cur.Load() == nil })
	time.Sleep(200 * time.Millisecond)
	if n := lists.Load(); n > 2 {
		t.Fatalf("the playlist was asked %d times after it ended", n)
	}
}

// mp3At48 is MPEG-1 Layer III 128 kbps silence at 48 kHz (384-byte frames).
func mp3At48(frames int) []byte {
	fh := make([]byte, 384)
	fh[0], fh[1], fh[2], fh[3] = 0xff, 0xfb, 0x94, 0x00
	return bytes.Repeat(fh, frames)
}

// A change of the stream's rate mid-stream (an ad break) is said once, for every codec, with the
// new rate; every frame after it is decoded (the MP3 decoder's state carries over, the AAC
// decoder opens again on the new form).
func TestFormatChangePerCodec(t *testing.T) {
	for _, c := range []struct {
		name  string
		data  []byte
		after int // PCM bytes of the 50 frames after the change
	}{
		{"aac", append(makeADTS(50, 2, 4), makeADTS(50, 1, 3)...), 49 * 1024 * 4},
		{"mp3", append(makeMP3(50), mp3At48(50)...), 50 * 1152 * 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := liveCodecs[c.name](bytes.NewReader(c.data))
			if err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 4096)
			changes, before, after := 0, 0, 0
			for {
				n, err := d.Read(buf)
				if changes == 0 {
					before += n
				} else {
					after += n
				}
				if errors.Is(err, errFormatChange) {
					changes++
					if d.SampleRate() != 48000 {
						t.Fatalf("rate %d after the change", d.SampleRate())
					}
					continue
				}
				if err != nil {
					break
				}
			}
			if changes != 1 || before < 40*1024*4 || after < c.after {
				t.Fatalf("%d changes, %d bytes before, %d after", changes, before, after)
			}
		})
	}
}

// drainPlayer is a player whose output takes the audio as fast as it comes.
func drainPlayer(t *testing.T) *Player {
	t.Helper()
	out := &drainOutput{stop: make(chan struct{})}
	p := newPlayer(out)
	go p.manage()
	t.Cleanup(func() { close(out.stop); p.Close() })
	_ = p.out.start(p.readPCM)
	return p
}

// countAAC records every AAC decoder opened until the test ends; open is how many of them are
// not closed.
func countAAC(t *testing.T) (open func() int64) {
	var mu sync.Mutex
	var opened []*aac.Decoder
	prev := newAAC
	newAAC = func() *aac.Decoder {
		d := prev()
		mu.Lock()
		opened = append(opened, d)
		mu.Unlock()
		return d
	}
	t.Cleanup(func() { newAAC = prev })
	return func() int64 {
		mu.Lock()
		defer mu.Unlock()
		n := int64(0)
		for _, d := range opened {
			if !d.Closed() {
				n++
			}
		}
		return n
	}
}

// An episode in M4A closes its decoder when the play ends, not when the collector gets to it.
func TestEpisodeM4AClosesDecoder(t *testing.T) {
	open := countAAC(t)
	file := m4aFile(makeADTS(200, 2, 4), true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "episode.m4a", time.Time{}, bytes.NewReader(file))
	}))
	defer srv.Close()
	p := drainPlayer(t)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL, TrackID: "episode", Format: "MP4"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "playing", func() bool { return p.State() == Playing })
	if open() != 1 {
		t.Fatalf("%d decoders open while playing", open())
	}
	p.Stop()
	waitLive(t, "the decoder closed", func() bool { return open() == 0 })
}

// Replacing a decoder (a change of the stream's form, a seek in an M4A file) closes the old
// one: no more than one is open at a time, and none after the stream.
func TestAACDecoderReplaced(t *testing.T) {
	open := countAAC(t)
	base := open()
	var stream []byte
	for i := range 100 {
		stream = append(stream, makeADTS(3, 2, 3+i%2)...) // 48 and 44.1 kHz in turn
	}
	s, err := newAACStream(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	most := int64(0)
	for {
		_, err := s.Read(buf)
		most = max(most, open()-base)
		if err != nil && err != errFormatChange {
			break
		}
	}
	m, err := newM4AStream(bytes.NewReader(m4aFile(makeADTS(200, 2, 4), true)))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 100 {
		if _, err := m.Seek(int64(i%150)*1024*4, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Read(buf); err != nil {
			t.Fatal(err)
		}
		most = max(most, open()-base)
	}
	m.Close()
	if most > 1 || open() != base {
		t.Fatalf("%d decoders open at most, %d left open", most, open()-base)
	}
}

// A station that is a progressive MP4 file is fetched once, plays to its end and ends there:
// no truncation, no second download, no loop; a pause does not cut it.
func TestLiveFileEnds(t *testing.T) {
	prev := liveWaits
	liveWaits = []time.Duration{20 * time.Millisecond}
	t.Cleanup(func() { liveWaits = prev })
	const frames = 400
	file := m4aFile(makeADTS(frames, 2, 4), false)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "audio/mp4")
		_, _ = w.Write(file)
	}))
	defer srv.Close()
	p := drainPlayer(t)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL, TrackID: "file", Live: true, Codec: "aac"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "the source", func() bool { return p.cur.Load() != nil })
	cur := p.cur.Load()
	waitLive(t, "playing", func() bool { return p.State() == Playing })
	p.Pause()
	p.Resume()
	waitLive(t, "the end", func() bool { return cur.eof.Load() })
	time.Sleep(100 * time.Millisecond)
	if n := requests.Load(); n != 1 {
		t.Fatalf("%d requests for one file", n)
	}
	if e := p.LastError(); e != "" {
		t.Fatal(e)
	}
	if got, want := cur.decoded.Load(), int64(frames*1024*4); got < want-3*1024*4 {
		t.Fatalf("%d PCM bytes decoded of %d", got, want)
	}
}

// A station file whose connection drops halfway goes on from where it stopped, as a track's
// download does, and plays to its end.
func TestLiveFileResumes(t *testing.T) {
	const frames = 400
	file := m4aFile(makeADTS(frames, 2, 4), false)
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			// the whole length announced, half of it sent, then the connection is gone
			w.Header().Set("Content-Type", "audio/mp4")
			w.Header().Set("Content-Length", strconv.Itoa(len(file)))
			_, _ = w.Write(file[:len(file)/2])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
			return
		}
		http.ServeContent(w, r, "station.m4a", time.Time{}, bytes.NewReader(file))
	}))
	defer srv.Close()
	p := drainPlayer(t)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL, TrackID: "file", Live: true, Codec: "aac"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "the source", func() bool { return p.cur.Load() != nil })
	cur := p.cur.Load()
	waitLive(t, "the end", func() bool { return cur.eof.Load() })
	if got, want := cur.decoded.Load(), int64(frames*1024*4); got < want-3*1024*4 {
		t.Fatalf("%d PCM bytes decoded of %d after the drop", got, want)
	}
	if n := requests.Load(); n != 2 {
		t.Fatalf("%d requests, want the first and one resume", n)
	}
}

// A station file larger than a station's stream can be ends the play with that reason instead
// of filling the disk.
func TestLiveFileBounded(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mp4")
		w.Header().Set("Content-Length", strconv.Itoa(maxStationFile+1))
		_, _ = w.Write(file)
	}))
	defer srv.Close()
	p := drainPlayer(t)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL, TrackID: "file", Live: true, Codec: "aac"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "the refusal", func() bool { return p.LastError() != "" })
	if e := p.LastError(); !strings.Contains(e, errStationFileSize.Error()) {
		t.Fatalf("error %q", e)
	}
}

// A codec change at a discontinuity loses none of the audio before it: the first codec's
// buffered bytes are decoded before the new decoder starts.
func TestHLSCodecChangeKeepsAudio(t *testing.T) {
	mp3 := splitFrames(makeMP3(300), false, 100)
	adts := splitFrames(makeADTS(300, 2, 4), true, 100)
	segs := append(append([][]byte(nil), mp3...), adts...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".m3u8") {
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:3\n#EXT-X-MEDIA-SEQUENCE:0\n")
			for i := range segs {
				if i == len(mp3) {
					fmt.Fprint(w, "#EXT-X-DISCONTINUITY\n")
				}
				fmt.Fprintf(w, "#EXTINF:3,\ns/%d\n", i)
			}
			fmt.Fprint(w, "#EXT-X-ENDLIST\n")
			return
		}
		var i int
		_, _ = fmt.Sscanf(r.URL.Path, "/s/%d", &i)
		_, _ = w.Write(segs[i])
	}))
	defer srv.Close()
	p := drainPlayer(t)
	if err := p.Play(&deezer.StreamPlan{CDNURL: srv.URL + "/live.m3u8", TrackID: "switch", Live: true, Codec: "hls"}, 0); err != nil {
		t.Fatal(err)
	}
	waitLive(t, "the source", func() bool { return p.cur.Load() != nil })
	cur := p.cur.Load()
	waitLive(t, "the end", func() bool { return cur.eof.Load() })
	want := int64(300*1152*4 + 300*1024*4)
	if got := cur.decoded.Load(); got < want-4*1152*4 {
		t.Fatalf("%d PCM bytes decoded of %d: audio was dropped at the change", got, want)
	}
	if e := p.LastError(); e != "" {
		t.Fatal(e)
	}
}

// A body that stops after its headers is given up within a few target durations, not waited
// on for ever.
func TestHLSBodyStall(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("#EXTM3U\n"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	h := &hlsSession{ctx: t.Context(), hc: srv.Client(), target: 100 * time.Millisecond}
	start := time.Now()
	_, _, err := h.get(srv.URL, false, nil)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("a stalled body: %v after %v", err, time.Since(start))
	}
}

// Whatever comes as access-unit records, the reader neither panics nor loops.
func FuzzAURecords(f *testing.F) {
	asc := []byte{0x12, 0x10}
	f.Add(appendAU(appendAUConfig(nil, asc), []byte{0x21, 0x10, 0x04, 0x60, 0x8c, 0x1c}))
	f.Add(appendAUConfig(nil, nil))
	f.Add([]byte("PDA"))
	f.Add([]byte{0x1f, 0xff, 1, 2})
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := newAACStream(&prefixReader{head: data, r: bytes.NewReader(nil)})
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

// More than two channels mix down by their positions (FAAD2 puts the center first, FLAC
// third): left ones left, right ones right, the center to both at -3 dB, the LFE nowhere.
func TestDownmixByPosition(t *testing.T) {
	stereoAt := func(b []byte, i int) (int16, int16) {
		return int16(binary.LittleEndian.Uint16(b[i*4:])), int16(binary.LittleEndian.Uint16(b[i*4+2:]))
	}
	// AAC 5.1 as FAAD2 gives it (TestAAC51ReachesToStereo): C, L, R, BL, BR, LFE.
	out := toStereo(nil, []int16{1000, 2000, -2000, 500, -500, 30000}, 6,
		[]byte{posCenter, posLeft, posRight, posBackLeft, posBackRight, posLFE})
	l, r := stereoAt(out, 0)
	if l < 1250 || l > 1290 || r < -700 || r > -660 {
		t.Fatalf("5.1 to %d, %d; want about 1268, -682", l, r)
	}
	// FLAC 3.0: L, R, C.
	out = toStereo(nil, []int16{2000, -2000, 1000}, 3, flacPositions[3])
	if l, r := stereoAt(out, 0); l < 1575 || l > 1595 || r > -747 || r < -767 {
		t.Fatalf("3.0 to %d, %d; want about 1585, -757", l, r)
	}
	// Mono is doubled; stereo stays as it is.
	if l, r := stereoAt(toStereo(nil, []int16{1234}, 1, nil), 0); l != 1234 || r != 1234 {
		t.Fatalf("mono to %d, %d", l, r)
	}
	if l, r := stereoAt(toStereo(nil, []int16{5, -5}, 2, nil), 0); l != 5 || r != -5 {
		t.Fatalf("stereo to %d, %d", l, r)
	}
}

// A 5.1 stream reaches toStereo with its six channels and their positions (the decoder mixes
// nothing down itself), and plays as stereo.
func TestAAC51ReachesToStereo(t *testing.T) {
	var p bitWriter
	p.put(0, 3) // SCE: center
	p.put(0, 4)
	silentICS(&p)
	for tag := uint32(0); tag < 2; tag++ { // CPE: front left and right, then the surrounds
		p.put(1, 3)
		p.put(tag, 4)
		p.put(0, 1) // common_window
		silentICS(&p)
		silentICS(&p)
	}
	p.put(3, 3) // LFE
	p.put(0, 4)
	silentICS(&p)
	p.put(7, 3) // END
	n := 7 + len(p.b)
	const sfi, channels = 4, 6
	frame := append([]byte{
		0xff, 0xf1,
		byte(1<<6 | sfi<<2 | channels>>2),
		byte(channels&3<<6 | n>>11),
		byte(n >> 3),
		byte(n&7<<5 | 0x1f),
		0xfc,
	}, p.b...)
	var dec *aac.Decoder
	defer func(old func() *aac.Decoder) { newAAC = old }(newAAC)
	newAAC = func() *aac.Decoder { dec = aac.New(); return dec }
	s, err := newAACStream(bytes.NewReader(bytes.Repeat(frame, 50)))
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	pcm, err := io.ReadAll(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := dec.Channels(); got != 6 {
		t.Fatalf("the decoder gives %d channels, want 6", got)
	}
	want := []byte{posCenter, posLeft, posRight, posBackLeft, posBackRight, posLFE}
	if got := dec.Positions(); !bytes.Equal(got, want) {
		t.Fatalf("positions %v, want %v", got, want)
	}
	if len(pcm) < 40*1024*4 || len(pcm)%4 != 0 {
		t.Fatalf("%d bytes of stereo", len(pcm))
	}
}

// unsized hides a reader's size, as a chunked download's.
type unsized struct{ io.ReadSeeker }

// The same chunk with a download of unknown size: the bytes received bound nothing, so the
// offsets are not made ahead.
func TestMP4HugeSamplesPerChunkUnknownSize(t *testing.T) {
	file := m4aFile(makeADTS(20, 2, 4), true)
	mp4Patch(t, file, "stsz", func(p []byte) {
		binary.BigEndian.PutUint32(p[4:], 9)
		binary.BigEndian.PutUint32(p[8:], 1<<24-1)
	})
	mp4Patch(t, file, "stsc", func(p []byte) { binary.BigEndian.PutUint32(p[12:], 1<<24) })
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	m, err := newProgressiveMP4(unsized{bytes.NewReader(file)})
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Fatalf("allocated %d MB for a %d-byte file of unknown size", grew>>20, len(file))
	}
	if err == nil {
		if _, err := m.sample(m.count() - 1); err == nil {
			t.Fatal("the last of 16 million samples read from a file of a few hundred bytes")
		}
	}
}

// A stray byte before a packet loses only that byte: the packet right after it is read.
func TestTSResyncKeepsTheNextPacket(t *testing.T) {
	packet := func(fill byte) []byte {
		p := make([]byte, tsPacket)
		p[0], p[1], p[2], p[3] = 0x47, 0x01, 0x00, 0x10 // PID 0x100, payload only
		for i := 4; i < tsPacket; i++ {
			p[i] = fill
		}
		return p
	}
	seg := append([]byte{0x00}, packet(0xAA)...)
	seg = append(seg, packet(0xBB)...)
	d := newTSDemux(nil)
	d.audioPID = 0x100
	out, err := d.demux(seg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := 2 * (tsPacket - 4); len(out) != want || out[0] != 0xAA {
		t.Fatalf("got %d bytes starting %#x, want %d starting 0xaa", len(out), out[0], want)
	}
}

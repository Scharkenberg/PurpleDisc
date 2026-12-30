package audio

// Live radio: a station's stream is endless MP3 or AAC, plain or as HLS (hls.go). It goes
// through a bounded buffer (no file, no cache), ICY metadata is taken out of it for the
// title, a lost connection reconnects with a growing wait, and a pause disconnects so a resume
// starts at the live edge instead of where the pause left it. The decoder is the codec's
// (livecodecs.go).

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

const (
	// liveBufMax is the compressed audio held between the network and the decoder:
	// about 16 s at 128 kbps, whatever the station plays for.
	liveBufMax = 256 << 10
	// liveStall drops a connection that delivers nothing for this long.
	liveStall = 15 * time.Second
	// liveSteady is how long a connection must have lasted for the next reconnect to
	// start again from the shortest wait.
	liveSteady = 30 * time.Second
)

// liveWaits are the waits before each reconnect: 1 s doubling to 30 s.
var liveWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

// errLiveRestart tells the decoder the buffer was emptied (a pause): it starts a new
// decoder on the bytes that follow.
var errLiveRestart = errors.New("audio: live stream restarted")

// liveStatusError is an HTTP status the station's server answered other than 200.
type liveStatusError struct{ code int }

func (e *liveStatusError) Error() string { return fmt.Sprintf("station stream: HTTP %d", e.code) }

// fatal reports a status a reconnect will not change: the stream is gone or refused.
func (e *liveStatusError) fatal() bool {
	return e.code >= 400 && e.code < 500 && e.code != http.StatusRequestTimeout && e.code != http.StatusTooManyRequests
}

// icyReader takes the metadata blocks out of a stream sent with icy-metaint: every
// metaint bytes of audio, one length byte (×16) and that much metadata. The stream
// starts with audio.
type icyReader struct {
	r       io.Reader
	metaint int
	left    int // audio bytes before the next block
	started bool
	onTitle func(string)
	meta    [255 * 16]byte // a metadata block's bytes (one length byte counts 16), reused
}

func (ir *icyReader) Read(p []byte) (int, error) {
	if ir.metaint <= 0 {
		return ir.r.Read(p)
	}
	if !ir.started {
		ir.started, ir.left = true, ir.metaint
	}
	if ir.left == 0 {
		var l [1]byte
		if _, err := io.ReadFull(ir.r, l[:]); err != nil {
			return 0, err
		}
		if n := int(l[0]) * 16; n > 0 {
			meta := ir.meta[:n]
			if _, err := io.ReadFull(ir.r, meta); err != nil {
				return 0, err
			}
			if t, ok := StreamTitle(meta); ok {
				ir.onTitle(t)
			}
		}
		ir.left = ir.metaint
	}
	if len(p) > ir.left {
		p = p[:ir.left]
	}
	n, err := ir.r.Read(p)
	ir.left -= n
	return n, err
}

// StreamTitle reads StreamTitle='...'; from an ICY metadata block; ok is false when the
// block has none. Text that is not UTF-8 is read as Latin-1, as older servers send it.
func StreamTitle(meta []byte) (title string, ok bool) {
	s := strings.TrimRight(string(meta), "\x00")
	const key = "StreamTitle='"
	i := strings.Index(s, key)
	if i < 0 {
		return "", false
	}
	s = s[i+len(key):]
	if j := strings.Index(s, "';"); j >= 0 {
		s = s[:j]
	} else {
		s = strings.TrimSuffix(s, "'")
	}
	if !utf8.ValidString(s) {
		r := make([]rune, len(s))
		for k := 0; k < len(s); k++ {
			r[k] = rune(s[k])
		}
		s = string(r)
	}
	return strings.TrimSpace(s), true
}

// liveState is a live source's connection: the buffer, the pause, the title.
type liveState struct {
	buf *pcmRing // the compressed bytes between the network and the decoder

	mu     sync.Mutex
	paused bool
	file   bool               // the stream is a file (progressive MP4): it pauses as a track does
	conn   context.CancelFunc // ends the connection under way
	wake   chan struct{}      // a resume

	title        atomic.Pointer[string]
	titleSeq     atomic.Uint64
	reconnecting atomic.Bool
	news         chan struct{} // a new title, a lost connection or a connect (LiveNews)
}

func newLiveState() *liveState {
	return &liveState{buf: newPCMRing(liveBufMax), wake: make(chan struct{}, 1), news: make(chan struct{}, 1)}
}

func (l *liveState) tell() {
	select {
	case l.news <- struct{}{}:
	default:
	}
}

// pause disconnects and drops what was buffered; false for a file, which is not cut.
func (l *liveState) pause() bool {
	l.mu.Lock()
	if l.file {
		l.mu.Unlock()
		return false
	}
	l.paused = true
	if l.conn != nil {
		l.conn()
	}
	l.mu.Unlock()
	l.buf.flush()
	return true
}

// asFile marks the stream a file; false when a pause came first.
func (l *liveState) asFile() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.file = !l.paused
	return l.file
}

// resume lets the stream connect again.
func (l *liveState) resume() {
	l.mu.Lock()
	was := l.paused
	l.paused = false
	l.mu.Unlock()
	if was {
		l.buf.flush()
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
}

func (l *liveState) isPaused() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.paused
}

// connect records cancel as the connection under way; false while paused (cancel is
// not kept, the caller does not connect).
func (l *liveState) connect(cancel context.CancelFunc) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.paused {
		return false
	}
	l.conn = cancel
	return true
}

func (l *liveState) setTitle(t string) {
	if old := l.title.Load(); old != nil && *old == t {
		return
	}
	l.title.Store(&t)
	l.titleSeq.Add(1)
	l.tell()
}

// liveHTTP follows the redirects most stations answer with before the stream; a stream has
// no length, so nothing bounds the whole request.
var liveHTTP = func() *http.Client { return deezer.HTTPClient(0) }

// errLiveFile tells the decoder the station's stream is a file, written to the source's file
// (s.sb): it plays from there, to its end.
var errLiveFile = errors.New("audio: the station's stream is a file")

// downloadLive connects to the station and keeps the buffer fed: while paused it waits,
// a lost connection reconnects after liveWaits for as long as the play lasts (Loading and
// reconnecting meanwhile); only a status a reconnect cannot change (4xx) ends it Errored, and a
// stream that ends (errLiveEnded) ends the play.
func (s *source) downloadLive() {
	l := s.live
	attempt := 0
	for !s.dead.Load() {
		for l.isPaused() {
			select {
			case <-s.ctx.Done():
				return
			case <-l.wake:
			}
		}
		ctx, cancel := context.WithCancel(s.ctx)
		if !l.connect(cancel) {
			cancel()
			continue
		}
		start := time.Now()
		err := s.liveConnect(ctx, l.buf.seq())
		cancel()
		if s.dead.Load() {
			return
		}
		if errors.Is(err, errLiveEnded) {
			l.buf.fail(io.EOF)
			return
		}
		if l.isPaused() {
			continue
		}
		var st interface{ fatal() bool }
		if errors.As(err, &st) && st.fatal() {
			s.setErr(err)
			l.buf.fail(err)
			return
		}
		if time.Since(start) >= liveSteady {
			attempt = 0
		}
		if !l.reconnecting.Swap(true) {
			l.tell()
		}
		s.waitingNetwork()
		t := time.NewTimer(liveWaits[min(attempt, len(liveWaits)-1)])
		attempt++
		select {
		case <-s.ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// connected clears the reconnecting state once bytes come again.
func (s *source) connected() {
	if s.live.reconnecting.Swap(false) {
		s.netWait.Store(false)
	}
	s.live.tell()
}

// liveConnect plays one connection into the buffer until it ends; the error says why.
func (s *source) liveConnect(ctx context.Context, gen uint64) error {
	l := s.live
	session := ctx
	resp, err := liveGet(ctx, liveHTTP(), s.plan().CDNURL, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := time.AfterFunc(liveStall, cancel)
	defer stall.Stop()
	go func() {
		<-ctx.Done()
		resp.Body.Close()
	}()
	body := bufio.NewReaderSize(deezer.StallReader{R: resp.Body, Timer: stall, After: liveStall}, 4096)
	head, _ := body.Peek(8)
	if isMP4(head) {
		return s.liveFile(session, resp.ContentLength, body)
	}
	// An HLS station: by its codec, its Content-Type, or a playlist under an audio label.
	if s.plan().Codec == "hls" || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "mpegurl") ||
		bytes.HasPrefix(head, []byte("#EXTM3U")) {
		playlist, err := readBody(nil, body, resp.ContentLength)
		if err != nil {
			return err
		}
		stall.Stop()
		return s.liveHLS(ctx, gen, playlist, resp.Request.URL)
	}
	metaint, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("icy-metaint")))
	r := &icyReader{r: body, metaint: metaint, onTitle: l.setTitle}
	buf := make([]byte, 16<<10)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			s.connected()
			if werr := l.buf.put(buf[:n], gen); werr != nil {
				return werr
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return rerr
		}
	}
}

// maxStationFile bounds a station's stream that is a file: three hours of AAC at 320 kbps.
const maxStationFile = 512 << 20

var errStationFileSize = errors.New("the station's file is too large to play")

// liveFile writes a station's stream that is a file (AAC in progressive MP4) to the source's
// file, where the decoder plays it as it arrives; the play ends with it. A dropped connection
// goes on from the bytes written, as a track's download does.
func (s *source) liveFile(ctx context.Context, size int64, body io.Reader) error {
	if !s.live.asFile() {
		return errLiveRestart // a pause came first: connect again on resume
	}
	s.live.buf.fail(errLiveFile)
	if size > maxStationFile {
		s.setErr(errStationFileSize)
		s.sb.finish(errStationFileSize)
		return errLiveEnded
	}
	if size > 0 {
		s.sb.setTotal(size)
	}
	// pump feeds one body, bounded by what a station's file may hold.
	pump := func(r io.Reader, buf []byte, consumed *int64, skip int64) (bool, error) {
		s.connected()
		done, err := s.pump(io.LimitReader(r, maxStationFile+skip-*consumed+1), buf, consumed, skip)
		if *consumed > maxStationFile {
			return false, errStationFileSize
		}
		return done, err
	}
	buf := make([]byte, 32<<10)
	var consumed int64
	done, err := pump(body, buf, &consumed, 0)
	if !done && err != nil && !errors.Is(err, errStationFileSize) && !s.writeFailed.Load() && !s.dead.Load() {
		var dryAt time.Time
		_, _, err = deezer.Resume{
			Plan:        s.plan(),
			URL:         s.plan().CDNURL,
			Start:       consumed,
			Pump:        pump,
			WaitNetwork: func(n int) bool { return s.waitNetwork(n, &dryAt) },
			Opened:      func() { dryAt = time.Time{} },
			Fatal: func(err error) bool {
				return errors.Is(err, errStationFileSize) || s.writeFailed.Load()
			},
		}.Run(ctx)
	}
	if s.dead.Load() {
		err = nil
	}
	if err != nil {
		s.setErr(err)
	}
	s.sb.finish(err)
	return errLiveEnded
}

// liveHLS plays an HLS station from its first playlist (body, at base) into the buffer.
func (s *source) liveHLS(ctx context.Context, gen uint64, body []byte, base *url.URL) error {
	l := s.live
	h := &hlsSession{ctx: ctx, hc: liveHTTP(), onTitle: l.setTitle}
	h.write = func(b []byte) error {
		if len(b) > 0 {
			s.connected()
		}
		return l.buf.put(b, gen)
	}
	h.restart = func() error {
		next, ok := l.buf.drainFlush(gen)
		if !ok {
			return errLiveRestart
		}
		gen = next
		return nil
	}
	return h.run(body, base, s.plan().Quality)
}

// decodeLive decodes the buffer into the ring with the decoder the stream's codec takes
// (liveCodecs); after a pause emptied the buffer, a new decoder starts on the bytes of the new
// connection, and after a change of the stream's rate the resampler is built again. A stream
// that is a file is decoded from the source's file (decodeLiveFile).
func (s *source) decodeLive() {
	for !s.dead.Load() {
		d, err := newLiveDecoder(s.live.buf.reader(), s.plan().Codec)
		switch {
		case errors.Is(err, errLiveRestart):
			continue
		case errors.Is(err, errLiveFile):
			s.decodeLiveFile()
			return
		case err != nil:
			s.liveFail(err)
			return
		}
	restart:
		for {
			s.publishStream(d)
			seq := s.ring.seq()
			dec := s.resampled(d)
			for {
				rerr := s.fillFrom(dec, &seq)
				switch {
				case rerr == nil:
				case errors.Is(rerr, errFormatChange):
					continue restart
				case errors.Is(rerr, errLiveRestart):
					break restart
				case errors.Is(rerr, errLiveFile):
					s.decodeLiveFile()
					return
				default:
					s.liveFail(rerr)
					return
				}
			}
		}
	}
}

// decodeLiveFile decodes a station's file from the source's file into the ring, to its end.
func (s *source) decodeLiveFile() {
	m, err := newM4AStream(s.sb.reader())
	if err != nil {
		s.liveFail(err)
		return
	}
	defer m.Close()
	s.publishStream(m)
	seq := s.ring.seq()
	dec := s.resampled(m)
	for !s.dead.Load() {
		if err := s.fillFrom(dec, &seq); err != nil {
			s.liveFail(err)
			return
		}
	}
}

// publishStream records what the station decodes as.
func (s *source) publishStream(d streamDecoder) {
	info := &StreamInfo{SampleRate: d.SampleRate()}
	if p, ok := d.(interface{ Profile() string }); ok {
		info.Profile = p.Profile()
	}
	s.stream.Store(info)
}

// resampled is d at the device's rate.
func (s *source) resampled(d streamDecoder) pcmStream {
	if r := d.SampleRate(); r != sampleRate {
		return newResampleStream(d, r, &s.speed)
	}
	return d
}

// fillFrom decodes one chunk into the ring (one copy to the device); a flush of the ring moves
// *seq on.
func (s *source) fillFrom(dec pcmStream, seq *uint64) error {
	n, ok, err := s.ring.fill(dec, *seq, decodeChunk)
	switch {
	case ok:
		s.decoded.Add(int64(n))
	case s.dead.Load():
		return io.ErrClosedPipe
	default:
		*seq = s.ring.seq()
	}
	return err
}

// liveFail ends the play: at the stream's end (io.EOF) as a track ends, else Errored.
func (s *source) liveFail(err error) {
	if s.dead.Load() {
		return
	}
	if !errors.Is(err, io.EOF) && s.lastErr() == "" {
		s.setErr(err)
	}
	s.eof.Store(true)
}

// IsLive reports whether the current track is a radio station.
func (p *Player) IsLive() bool {
	cur := p.cur.Load()
	return cur != nil && cur.live != nil
}

// LiveTitle is the title the playing station last sent ("" none yet) and a count that
// moves with each new one.
func (p *Player) LiveTitle() (string, uint64) {
	cur := p.cur.Load()
	if cur == nil || cur.live == nil {
		return "", 0
	}
	t := cur.live.title.Load()
	if t == nil {
		return "", cur.live.titleSeq.Load()
	}
	return *t, cur.live.titleSeq.Load()
}

// LiveNews receives when the playing station sends a new title, loses its connection or
// connects; nil while no station plays.
func (p *Player) LiveNews() <-chan struct{} {
	cur := p.cur.Load()
	if cur == nil || cur.live == nil {
		return nil
	}
	return cur.live.news
}

// LiveReconnecting reports whether the playing station lost its connection and waits
// to connect again.
func (p *Player) LiveReconnecting() bool {
	cur := p.cur.Load()
	return cur != nil && cur.live != nil && cur.live.reconnecting.Load()
}

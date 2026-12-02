package audio

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// HLS stations: a master or a media playlist becomes the byte stream the live decoder reads.
// One variant is picked by the station stream rule (no adaptive switching); the media
// playlist is polled at its target duration, from the live edge; segments are fetched in
// order, decrypted when AES-128 says so, and their audio handed on: packed audio (ADTS or MP3,
// ID3 stripped by the decoders), MPEG-TS (tsDemux) or fragmented MP4 (fragmentSamples, as
// access-unit records with the init segment's configuration). SAMPLE-AES and DRM key systems
// end the play with one line. A playlist that ends (#EXT-X-ENDLIST) ends the play.

const (
	hlsMaxBody   = 16 << 20 // a playlist, key or segment larger than this is refused
	hlsEdge      = 3        // segments back from the end of a live playlist where play starts
	hlsStallFor  = 3        // target durations without a new segment before reconnecting
	hlsMaxTarget = time.Minute
	hlsMinTarget = time.Second // the shortest target duration a playlist is polled at
)

// liveFatalError ends a live play: reconnecting would not change it.
type liveFatalError struct{ msg string }

func (e *liveFatalError) Error() string { return e.msg }
func (e *liveFatalError) fatal() bool   { return true }

var (
	errHLSProtected = &liveFatalError{"this station's stream is protected by a key system Purple Disc cannot use"}
	errHLSKey       = &liveFatalError{"this station's stream has a broken key"}
	errHLSBody      = errors.New("hls: a response larger than any playlist, key or segment")
	// errLiveEnded: the station's stream came to its end (a playlist with #EXT-X-ENDLIST, a
	// file): the play ends there, with no reconnect.
	errLiveEnded = errors.New("audio: the station's stream ended")
)

// hlsKey is an EXT-X-KEY in force.
type hlsKey struct {
	method, uri string
	iv          []byte // nil: the media sequence number
	badIV       bool   // an IV that is not 128 bits
}

type hlsSegment struct {
	uri           string
	seq           int64
	title         string
	discontinuity bool
	key           *hlsKey
	mapURI        string
}

type hlsVariant struct {
	uri       string
	bandwidth int
	codecs    string
}

type hlsPlaylist struct {
	master   bool
	variants []hlsVariant
	target   time.Duration
	seq      int64
	segments []hlsSegment
	ended    bool
}

// parsePlaylist reads an M3U8 playlist; URIs are resolved against base.
func parsePlaylist(body []byte, base *url.URL) (*hlsPlaylist, error) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	if !sc.Scan() || !strings.HasPrefix(strings.TrimLeft(sc.Text(), "\xef\xbb\xbf \t"), "#EXTM3U") {
		return nil, errors.New("hls: not a playlist")
	}
	pl := &hlsPlaylist{target: 10 * time.Second}
	resolve := func(ref string) string {
		u, err := base.Parse(strings.TrimSpace(ref))
		if err != nil {
			return ref
		}
		return u.String()
	}
	var key *hlsKey
	var mapURI, title string
	var pending *hlsVariant
	disc := false
	seq := int64(-1)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF:"):
			a := hlsAttrs(line[len("#EXT-X-STREAM-INF:"):])
			bw, _ := strconv.Atoi(a["AVERAGE-BANDWIDTH"])
			if bw == 0 {
				bw, _ = strconv.Atoi(a["BANDWIDTH"])
			}
			pending = &hlsVariant{bandwidth: bw, codecs: a["CODECS"]}
			pl.master = true
		case strings.HasPrefix(line, "#EXT-X-TARGETDURATION:"):
			if n, err := strconv.ParseFloat(line[len("#EXT-X-TARGETDURATION:"):], 64); err == nil && n > 0 {
				pl.target = max(time.Duration(min(n, hlsMaxTarget.Seconds())*float64(time.Second)), hlsMinTarget)
			}
		case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"):
			n, _ := strconv.ParseInt(line[len("#EXT-X-MEDIA-SEQUENCE:"):], 10, 64)
			pl.seq = n
		case line == "#EXT-X-DISCONTINUITY":
			disc = true
		case line == "#EXT-X-ENDLIST":
			pl.ended = true
		case strings.HasPrefix(line, "#EXT-X-KEY:"):
			a := hlsAttrs(line[len("#EXT-X-KEY:"):])
			key = nil
			if m := a["METHOD"]; m != "" && m != "NONE" {
				key = &hlsKey{method: m, uri: resolve(a["URI"])}
				if iv := strings.TrimPrefix(strings.TrimPrefix(a["IV"], "0x"), "0X"); iv != "" {
					// A hexadecimal integer: shorter than 32 digits is a smaller number.
					b, err := hex.DecodeString(strings.Repeat("0", max(0, 32-len(iv))) + iv)
					if err != nil || len(b) != aes.BlockSize {
						key.badIV = true
					} else {
						key.iv = b
					}
				}
			}
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			mapURI = resolve(hlsAttrs(line[len("#EXT-X-MAP:"):])["URI"])
		case strings.HasPrefix(line, "#EXTINF:"):
			// "#EXTINF:10.0,Artist - Title": the text after the comma, when it is a title.
			if _, t, ok := strings.Cut(line, ","); ok && !strings.Contains(t, "=") {
				title = strings.TrimSpace(t)
			} else {
				title = ""
			}
		case strings.HasPrefix(line, "#"):
		default:
			if pending != nil {
				pending.uri = resolve(line)
				pl.variants = append(pl.variants, *pending)
				pending = nil
				continue
			}
			if seq < 0 {
				seq = pl.seq
			}
			pl.segments = append(pl.segments, hlsSegment{uri: resolve(line), seq: seq, title: title,
				discontinuity: disc, key: key, mapURI: mapURI})
			seq++
			disc, title = false, ""
		}
	}
	if pl.master && len(pl.variants) == 0 {
		return nil, errors.New("hls: a master playlist without variants")
	}
	return pl, nil
}

// hlsAttrs reads an attribute list: KEY=value,KEY="quoted, value".
func hlsAttrs(s string) map[string]string {
	a := map[string]string{}
	for s != "" {
		k, rest, ok := strings.Cut(s, "=")
		if !ok {
			break
		}
		var v string
		if strings.HasPrefix(rest, `"`) {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				v, rest = rest[1:], ""
			} else {
				v, rest = rest[1:1+end], rest[2+end:]
			}
			rest = strings.TrimPrefix(rest, ",")
		} else {
			v, rest, _ = strings.Cut(rest, ",")
		}
		a[strings.ToUpper(strings.TrimSpace(k))] = v
		s = rest
	}
	return a
}

// pickVariant takes one variant by the station stream rule at quality q.
func pickVariant(vs []hlsVariant, q int) hlsVariant {
	streams := make([]deezer.StationStream, len(vs))
	for i, v := range vs {
		codec := deezer.HLSCodec(v.codecs)
		if codec == "" {
			codec = "hls" // unnamed: the segments will say
		}
		streams[i] = deezer.StationStream{Codec: codec, Bitrate: v.bandwidth / 1000, URL: strconv.Itoa(i)}
	}
	if s, ok := deezer.StationStreamFor(streams, q); ok {
		i, _ := strconv.Atoi(s.URL)
		return vs[i]
	}
	return vs[0]
}

// hlsSession plays one connection to an HLS station.
type hlsSession struct {
	ctx     context.Context
	hc      *http.Client
	write   func([]byte) error // into the live buffer
	onTitle func(string)
	restart func() error  // lets the buffer drain, then starts a new decoder on what follows
	target  time.Duration // the playlist's, bounding how long one response may take

	keyURI  string // the key in force, and where it came from
	block   cipher.Block
	iv      [aes.BlockSize]byte
	initURI string
	asc     audioSpecificConfig
	cfgFor  string // the init segment whose configuration the decoder was last given
	ts      *tsDemux
	codec   string // what the last segment carried, for a discontinuity that changes it

	list, seg, aux []byte   // response bodies, reused: a playlist, a segment, an init segment
	aus            [][]byte // a fragment's access units, reused
	out            []byte   // a segment's audio as the decoder reads it, reused
}

// liveGet sends a GET for a station's stream, playlist, key or segment; a status other than
// 200 is a liveStatusError.
func liveGet(ctx context.Context, hc *http.Client, u string, icy bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &liveStatusError{code: http.StatusBadRequest}
	}
	if icy {
		req.Header.Set("Icy-MetaData", "1")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, &liveStatusError{code: resp.StatusCode}
	}
	return resp, nil
}

// readBody reads a whole body of at most hlsMaxBody bytes into dst's space; size is what the
// response said it holds (-1 unknown).
func readBody(dst []byte, r io.Reader, size int64) ([]byte, error) {
	if size > hlsMaxBody {
		return dst[:0], errHLSBody
	}
	if size > int64(cap(dst)) {
		dst = make([]byte, 0, size+1)
	}
	dst = dst[:0]
	for {
		if len(dst) == cap(dst) {
			dst = append(dst, 0)[:len(dst)]
		}
		n, err := r.Read(dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+n]
		if len(dst) > hlsMaxBody {
			return dst[:0], errHLSBody
		}
		if err == io.EOF {
			return dst, nil
		}
		if err != nil {
			return dst, err
		}
	}
}

// get fetches a URL whole into dst's space, within hlsStallFor target durations (a segment
// that takes longer cannot keep up with the station; the connection is made again); a
// playlist's 4xx is fatal (the station is gone), a segment's or a key's is not.
func (h *hlsSession) get(u string, playlist bool, dst []byte) ([]byte, *url.URL, error) {
	limit := liveStall // before the playlist says its target duration
	if h.target > 0 {
		limit = hlsStallFor * h.target
	}
	ctx, cancel := context.WithTimeout(h.ctx, limit)
	defer cancel()
	resp, err := liveGet(ctx, h.hc, u, false)
	if err != nil {
		var st *liveStatusError
		if !playlist && errors.As(err, &st) {
			err = fmt.Errorf("hls segment: HTTP %d", st.code)
		}
		return dst, nil, err
	}
	defer resp.Body.Close()
	b, err := readBody(dst, resp.Body, resp.ContentLength)
	return b, resp.Request.URL, err
}

// run plays from a playlist already fetched (body at base) until the connection ends, or the
// playlist does (errLiveEnded).
func (h *hlsSession) run(body []byte, base *url.URL, quality int) error {
	pl, err := parsePlaylist(body, base)
	if err != nil {
		return err
	}
	media := base.String()
	if pl.master {
		media = pickVariant(pl.variants, quality).uri
		if h.list, base, err = h.get(media, true, h.list); err != nil {
			return err
		}
		if pl, err = parsePlaylist(h.list, base); err != nil {
			return err
		}
		if pl.master {
			return errors.New("hls: a variant that is a master playlist")
		}
	}
	next := int64(-1)
	lastNew := time.Now()
	poll := time.NewTimer(time.Hour)
	defer poll.Stop()
	for {
		h.target = pl.target
		if next < 0 {
			next = pl.seq + int64(max(0, len(pl.segments)-hlsEdge))
			if pl.ended {
				next = pl.seq // a playlist that already ended plays whole
			}
		}
		if len(pl.segments) > 0 && next < pl.seq {
			next = pl.seq // fell behind the window: rejoin it
		}
		fresh := false
		for _, seg := range pl.segments {
			if seg.seq < next {
				continue
			}
			if err := h.segment(seg); err != nil {
				return err
			}
			next, fresh = seg.seq+1, true
		}
		switch {
		case pl.ended:
			return errLiveEnded
		case fresh:
			lastNew = time.Now()
		case time.Since(lastNew) > hlsStallFor*pl.target:
			return errors.New("hls: the playlist stopped updating")
		}
		wait := pl.target
		if !fresh {
			wait = pl.target / 2
		}
		poll.Reset(wait)
		select {
		case <-h.ctx.Done():
			return h.ctx.Err()
		case <-poll.C:
		}
		if h.list, base, err = h.get(media, true, h.list); err != nil {
			return err
		}
		if pl, err = parsePlaylist(h.list, base); err != nil {
			return err
		}
	}
}

// segment fetches, decrypts and hands on one segment's audio.
func (h *hlsSession) segment(seg hlsSegment) error {
	var err error
	if h.seg, _, err = h.get(seg.uri, false, h.seg); err != nil {
		return err
	}
	data, err := h.decrypt(seg, h.seg)
	if err != nil {
		return err
	}
	if seg.title != "" {
		h.onTitle(seg.title)
	}
	if seg.mapURI != "" {
		return h.fragment(seg, data)
	}
	audio := data
	if isTS(data) {
		if h.ts == nil || seg.discontinuity {
			h.ts = newTSDemux(h.onTitle)
		}
		if h.out, err = h.ts.demux(data, h.out[:0]); err != nil {
			return err
		}
		audio = h.out
	} else if t := id3Title(data); t != "" {
		h.onTitle(t) // packed audio goes on as it came: the decoders look past its ID3
	}
	if c := sniffCodec(audio[:min(len(audio), sniffLen)]); c != "" {
		if err := h.switchTo(c); err != nil {
			return err
		}
	}
	return h.write(audio)
}

// fragment hands on a fragmented MP4 segment's access units, after the configuration record
// when the decoder has not had this init segment's.
func (h *hlsSession) fragment(seg hlsSegment, data []byte) error {
	if seg.mapURI != h.initURI {
		var err error
		if h.aux, _, err = h.get(seg.mapURI, false, h.aux); err != nil {
			return err
		}
		init, err := h.decrypt(seg, h.aux)
		if err != nil {
			return err
		}
		asc, err := mp4AAC(mp4Find(init, "moov"))
		if err != nil {
			return err
		}
		asc.raw = bytes.Clone(asc.raw)
		h.asc, h.initURI = asc, seg.mapURI
	}
	var err error
	if h.aus, err = fragmentSamples(h.aus[:0], data); err != nil {
		return err
	}
	if err := h.switchTo("aac-au"); err != nil {
		return err
	}
	h.out = h.out[:0]
	if h.cfgFor != h.initURI {
		h.out = appendAUConfig(h.out, h.asc.raw)
		h.cfgFor = h.initURI
	}
	for _, au := range h.aus {
		if len(au) <= maxAUSize {
			h.out = appendAU(h.out, au)
		}
	}
	return h.write(h.out)
}

// switchTo records the codec of the segment about to be handed on; after a discontinuity that
// changes it, the decoder reads what it has and a new one starts on this segment.
func (h *hlsSession) switchTo(codec string) error {
	if h.codec != "" && codec != h.codec {
		if err := h.restart(); err != nil {
			return err
		}
		h.cfgFor = ""
	}
	h.codec = codec
	return nil
}

// decrypt undoes AES-128 (CBC, PKCS#7) in place: the key in force fetched when it changes, the
// IV as given or the media sequence number. Any other method cannot be played.
func (h *hlsSession) decrypt(seg hlsSegment, data []byte) ([]byte, error) {
	if seg.key == nil {
		return data, nil
	}
	if seg.key.method != "AES-128" {
		return nil, errHLSProtected
	}
	if seg.key.badIV {
		return nil, errHLSKey
	}
	if h.block == nil || seg.key.uri != h.keyURI {
		k, _, err := h.get(seg.key.uri, false, nil)
		if err != nil {
			return nil, err
		}
		if len(k) != 16 {
			return nil, fmt.Errorf("hls: a key of %d bytes", len(k))
		}
		if h.block, err = aes.NewCipher(k); err != nil {
			return nil, err
		}
		h.keyURI = seg.key.uri
	}
	if seg.key.iv != nil {
		copy(h.iv[:], seg.key.iv)
	} else {
		h.iv = [aes.BlockSize]byte{}
		binary.BigEndian.PutUint64(h.iv[8:], uint64(seg.seq))
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errors.New("hls: an encrypted segment of a broken length")
	}
	cipher.NewCBCDecrypter(h.block, h.iv[:]).CryptBlocks(data, data)
	pad := int(data[len(data)-1])
	if pad == 0 || pad > aes.BlockSize {
		return nil, errors.New("hls: bad padding")
	}
	return data[:len(data)-pad], nil
}

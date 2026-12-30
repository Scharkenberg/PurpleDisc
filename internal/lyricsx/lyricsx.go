// Package lyricsx asks LRCLIB (lrclib.net), an open lyrics database, for a track's lyrics: the
// second source when Deezer has none. Only the track's artist, title, album and length are
// sent, with a User-Agent naming the app; no account, id, token or cookie.
package lyricsx

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/version"
)

// Base is LRCLIB's address; tests point it at a loopback server.
var Base = "https://lrclib.net"

var userAgent = "PurpleDisc " + version.Number + " (https://github.com/Scharkenberg/PurpleDisc)"

// client is built per request on the engine's one transport (deezer.Transport), whose hosts
// are the published list (PRIVACY.md).
func client() *http.Client { return deezer.HTTPClient(10 * time.Second) }

// Track is what is sent: the first artist, the title, the album and the length.
type Track struct {
	Artist, Title, Album string
	DurationMS           int64
}

// record is LRCLIB's lyrics record (GET /api/get).
type record struct {
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	Plain        *string `json:"plainLyrics"`
	Synced       *string `json:"syncedLyrics"`
}

// feat is a "(feat. …)" or "[ft …]" tail of a title, which LRCLIB's titles do not carry.
var feat = regexp.MustCompile(`(?i)\s*[\(\[](feat\.?|ft\.?|featuring)\s.*$`)

// Find returns t's lyrics from LRCLIB, nil when it has none. It asks with the album, then once
// more without it. Synced lines only when LRCLIB's length is within 2 s of the track's; else
// its plain text.
func Find(ctx context.Context, t Track) (*deezer.Lyrics, error) {
	title := strings.TrimSpace(feat.ReplaceAllString(t.Title, ""))
	if t.Artist == "" || title == "" {
		return nil, nil
	}
	var r *record
	var err error
	for _, album := range slices.Compact([]string{t.Album, ""}) {
		if r, err = get(ctx, t.Artist, title, album, t.DurationMS); err != nil || r != nil {
			break
		}
	}
	if err != nil || r == nil || r.Instrumental {
		return nil, err
	}
	l := &deezer.Lyrics{}
	if r.Plain != nil {
		l.Plain = *r.Plain
	}
	if r.Synced != nil && math.Abs(r.Duration-float64(t.DurationMS)/1000) <= 2 {
		l.Synced = ParseLRC(*r.Synced)
	}
	if l.Plain == "" && len(l.Synced) == 0 {
		return nil, nil
	}
	return l, nil
}

func get(ctx context.Context, artist, title, album string, durMS int64) (*record, error) {
	q := url.Values{"artist_name": {artist}, "track_name": {title}}
	if album != "" {
		q.Set("album_name", album)
	}
	if s := int((durMS + 500) / 1000); s >= 1 && s <= 3600 {
		q.Set("duration", strconv.Itoa(s))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Base+"/api/get?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("lrclib: HTTP %d", resp.StatusCode)
	}
	var r record
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("lrclib: %w", err)
	}
	return &r, nil
}

// stamp is one LRC time tag, [mm:ss], [mm:ss.x], [mm:ss.xx] or [mm:ss.xxx].
var stamp = regexp.MustCompile(`^\[(\d+):(\d{1,2})(?:[.:](\d{1,3}))?\]`)

// ParseLRC reads LRC text into timed lines, in time order: a line with several stamps is one
// line per stamp, [offset:±ms] moves every line (a positive offset shows them sooner), blank
// lines are kept for their timing, and lines without a stamp (tags, malformed) are skipped.
func ParseLRC(s string) []deezer.LyricLine {
	var out []deezer.LyricLine
	var offset int64
	for raw := range strings.Lines(s) {
		line := strings.TrimRight(raw, "\r\n")
		if v, ok := strings.CutPrefix(strings.ToLower(line), "[offset:"); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(v, "]")), 10, 64); err == nil {
				offset = n
			}
			continue
		}
		var times []int64
		for {
			m := stamp.FindStringSubmatch(line)
			if m == nil {
				break
			}
			min, _ := strconv.ParseInt(m[1], 10, 64)
			sec, _ := strconv.ParseInt(m[2], 10, 64)
			frac := int64(0)
			if m[3] != "" {
				frac, _ = strconv.ParseInt(m[3], 10, 64)
				for range 3 - len(m[3]) {
					frac *= 10
				}
			}
			times = append(times, min*60000+sec*1000+frac)
			line = line[len(m[0]):]
		}
		text := strings.TrimSpace(line)
		for _, t := range times {
			out = append(out, deezer.LyricLine{TimeMS: max(0, t-offset), Text: text})
		}
	}
	slices.SortStableFunc(out, func(a, b deezer.LyricLine) int { return int(a.TimeMS - b.TimeMS) })
	return out
}

package engine

// A track's lyrics: Deezer's, then, with the setting on, LRCLIB's (internal/lyricsx) when Deezer
// has none for the track or the offer has none. Answers are kept for the session, misses too.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/lyricsx"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/translit"
)

// lyricsKept is how many tracks' lyrics the session keeps.
const lyricsKept = 32

var lyr struct {
	sync.Mutex
	kept  map[string]*deezer.Lyrics // by track id; an answer with no lines is "none"
	order []string                  // oldest first
	miss  map[string]bool           // tracks LRCLIB has nothing for
}

// lyricsOfferless is set once Deezer said the account's offer has no lyrics: later tracks ask
// only whether lyrics exist.
var lyricsOfferless atomic.Bool

// lyricsOther is the LyricsOther setting, read from playback.json once.
var lyricsOther = sync.OnceValue(func() *atomic.Bool {
	var b atomic.Bool
	pb, _ := config.LoadPlayback()
	b.Store(pb.LyricsOther)
	return &b
})

// SetLyricsOther turns the second lyrics source (LRCLIB) on or off and saves it.
func SetLyricsOther(on bool) {
	lyricsOther().Store(on)
	savePlayback(func(pb *config.Playback) { pb.LyricsOther = on })
	forgetLyrics()
}

// LyricsOther reports whether LRCLIB is asked for lyrics Deezer has none of.
func LyricsOther() bool { return lyricsOther().Load() }

// forgetLyrics drops the kept lyrics and what the offer allows (sign-in, sign-out, the setting).
func forgetLyrics() {
	lyr.Lock()
	lyr.kept, lyr.order, lyr.miss = nil, nil, nil
	lyr.Unlock()
	lyricsOfferless.Store(false)
}

// Lyrics is a track's lyrics, synced where the source has them; empty lyrics when there are
// none, deezer.ErrOffer when the offer has none (and LRCLIB, if asked, had none either).
func Lyrics(id string) (*deezer.Lyrics, error) {
	if refusedStation(id) {
		return nil, errLive
	}
	lyr.Lock()
	l, ok := lyr.kept[id]
	lyr.Unlock()
	if ok {
		return l, nil
	}
	c, err := Online()
	if err != nil {
		return nil, err
	}
	if lyricsOfferless.Load() {
		var has bool
		if has, err = c.HasLyrics(id); err == nil {
			l = &deezer.Lyrics{}
			if has {
				l, err = nil, deezer.ErrOffer
			}
		}
	} else if l, err = c.Lyrics(id); errors.Is(err, deezer.ErrOffer) {
		lyricsOfferless.Store(true)
	}
	none := err == nil && l.Plain == "" && len(l.Synced) == 0
	if (none || errors.Is(err, deezer.ErrOffer)) && LyricsOther() && !privateOn.Load() {
		if x := otherLyrics(c, id); x != nil {
			l, err = x, nil
		}
	}
	if err == nil {
		spellLatin(l)
		lyr.Lock()
		if lyr.kept == nil {
			lyr.kept = map[string]*deezer.Lyrics{}
		}
		if _, ok := lyr.kept[id]; !ok {
			lyr.order = append(lyr.order, id)
		}
		lyr.kept[id] = l
		if len(lyr.order) > lyricsKept {
			delete(lyr.kept, lyr.order[0])
			lyr.order = lyr.order[1:]
		}
		lyr.Unlock()
	}
	return l, err
}

// spellLatin adds the Latin spelling of lines in other scripts, from either source.
func spellLatin(l *deezer.Lyrics) {
	if len(l.Synced) > 0 {
		lines := make([]string, len(l.Synced))
		for i, s := range l.Synced {
			lines[i] = s.Text
		}
		for i, s := range translit.Lines(lines) {
			l.Synced[i].Latin = s
		}
	}
	if l.Plain != "" {
		l.Plain = strings.ReplaceAll(l.Plain, "\r\n", "\n")
		l.PlainLatin = translit.Lines(strings.Split(l.Plain, "\n"))
	}
}

// otherLyrics is LRCLIB's lyrics for track id, nil when it has none (remembered) or fails.
func otherLyrics(c *deezer.Client, id string) *deezer.Lyrics {
	lyr.Lock()
	missed := lyr.miss[id]
	lyr.Unlock()
	if missed {
		return nil
	}
	t, ok := lyricsTrack(c, id)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	lt := lyricsx.Track{Title: t.Name, Album: t.AlbumName, DurationMS: t.DurationMS}
	if len(t.Artists) > 0 {
		lt.Artist = t.Artists[0].Name
	}
	l, err := lyricsx.Find(ctx, lt)
	if err != nil || l == nil {
		if err == nil {
			lyr.Lock()
			if lyr.miss == nil || len(lyr.miss) >= 4*lyricsKept { // bounded, as kept is
				lyr.miss = map[string]bool{}
			}
			lyr.miss[id] = true
			lyr.Unlock()
		}
		return nil
	}
	l.Source = "lrclib"
	return l
}

// lyricsTrack is track id's title, artists, album and length: the playing track's, a queue
// row's, else Deezer's.
func lyricsTrack(c *deezer.Client, id string) (deezer.Track, bool) {
	if t, _ := currentTrackSnapshot(); t.ID == id && t.Name != "" {
		return t, true
	}
	queueMu.Lock()
	for _, t := range engineQ.Tracks() {
		if t.ID == id && !t.Live && t.Name != "" {
			queueMu.Unlock()
			return t, true
		}
	}
	queueMu.Unlock()
	t, err := c.Track(id)
	return t, err == nil
}

package engine

// My Deezer Year and My Deezer Month as slides the hosts draw natively. The year's cards come
// from Pipe as keyed values; each becomes one of seven layouts by its keys (never its id, which
// carries the year). The month's sections are made here, with the engine's own sentences.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The seven slide layouts.
const (
	LayoutText     = "text"     // Lines, the last one large
	LayoutHero     = "hero"     // one Picture (Round for an artist) with its texts
	LayoutMosaic   = "mosaic"   // Pictures
	LayoutList     = "list"     // ranked Rows of picture, title, subtitle, value
	LayoutFigures  = "figures"  // Rows of label and value (or a heading and Items)
	LayoutChips    = "chips"    // Chips under the title
	LayoutCalendar = "calendar" // Days (0 none, 1 listened, 2 the peak) from January 1, under Months
)

// Slide is one slide of the year or one section of a month.
type Slide struct {
	Layout   string         `json:"layout"`
	Chapter  bool           `json:"chapter,omitempty"` // a chapter of the year starts here
	Heading  string         `json:"heading,omitempty"` // a month section's title
	Surtitle string         `json:"surtitle,omitempty"`
	Title    string         `json:"title,omitempty"`
	Subtitle string         `json:"subtitle,omitempty"`
	Caption  string         `json:"caption,omitempty"`
	Lines    []string       `json:"lines,omitempty"`
	Picture  string         `json:"picture,omitempty"`
	Round    bool           `json:"round,omitempty"`
	Pictures []string       `json:"pictures,omitempty"`
	Rows     []SlideRow     `json:"rows,omitempty"`
	Chips    []string       `json:"chips,omitempty"`
	Months   []string       `json:"months,omitempty"`
	Days     []int          `json:"days,omitempty"`
	Sound    string         `json:"sound,omitempty"` // a track id whose preview plays
	Share    *SlideShare    `json:"share,omitempty"`
	Open     *SlideOpen     `json:"open,omitempty"`
	Tracks   []bridge.Track `json:"tracks,omitempty"` // what Play queues (a month's playlist)
}

// SlideRow is a row of a list or figures slide.
type SlideRow struct {
	Rank     int           `json:"rank,omitempty"`
	Picture  string        `json:"picture,omitempty"`
	Round    bool          `json:"round,omitempty"`
	Title    string        `json:"title,omitempty"`
	Subtitle string        `json:"subtitle,omitempty"`
	Value    string        `json:"value,omitempty"`
	Items    []string      `json:"items,omitempty"`
	Place    int           `json:"place,omitempty"` // the value's place in a row of Of (a weekday of 7, a month of 12)
	Of       int           `json:"of,omitempty"`
	Fraction float64       `json:"fraction,omitempty"` // a bar's length, 0..1
	Kind     string        `json:"kind,omitempty"`     // "track" or "artist": the row opens it
	ID       string        `json:"id,omitempty"`
	Track    *bridge.Track `json:"track,omitempty"` // a track row's track, to play
}

// SlideShare is what Share hands the system's share sheet: Deezer's message and its link.
type SlideShare struct {
	Message string `json:"message"`
	Link    string `json:"link,omitempty"`
}

// SlideOpen is a slide's button: Kind and ID when the link names an item the app opens, else the
// link opens in the browser.
type SlideOpen struct {
	Label string `json:"label,omitempty"`
	Link  string `json:"link"`
	Kind  string `json:"kind,omitempty"`
	ID    string `json:"id,omitempty"`
}

// The keys of a list's parallel names, the subtitle and value lists beside them.
var (
	listNames    = []string{"trackNames", "albumNames", "artistsNames", "coversTitles"}
	listValues   = []string{"nbPlays", "timePlayed"}
	figureKeys   = []string{"topArtists", "topTracks", "minuteListened", "topGenre", "listeningTime", "topAlbum", "topTrack", "topPercent", "fanRanking", "time", "day", "month", "discovery", "favorites", "trendsetter"}
	headedKeys   = map[string]bool{"topArtists": true, "topTracks": true}
	rowPictures  = map[string]string{"listeningTime": "artistCover", "topAlbum": "albumCover", "topTrack": "trackCover"}
	placeOf      = map[string]int{"day": 7, "month": 12}
	heroPictures = []string{"cover", "artistCover"}
)

// yearSlides turns the year's cards into slides: unavailable cards and cards with nothing to show
// are dropped, and a list that is the start of a later list of the same kind (a top 5 before the
// top 10, a podium before the top 10) goes; a list that goes on from the one before keeps its ranks.
func yearSlides(cards []deezer.RecapCard) []Slide {
	type built struct {
		s   Slide
		key string // a list's names key
	}
	var out []built
	for _, c := range cards {
		if v := c.Get("available"); len(v) > 0 && v[0] == "false" {
			continue
		}
		if s, key, ok := cardSlide(c); ok {
			out = append(out, built{s, key})
		}
	}
	titles := func(s Slide) []string {
		t := make([]string, len(s.Rows))
		for i, r := range s.Rows {
			t[i] = r.Title
		}
		return t
	}
	startsWith := func(long, short []string) bool {
		if len(short) == 0 || len(short) > len(long) {
			return false
		}
		for i := range short {
			if long[i] != short[i] {
				return false
			}
		}
		return true
	}
	slides := make([]Slide, 0, len(out))
	prev := map[string]Slide{} // the last list kept of each kind
	for i, b := range out {
		if b.key != "" {
			drop := false
			for _, later := range out[i+1:] {
				if later.key == b.key {
					drop = startsWith(titles(later.s), titles(b.s))
					break
				}
			}
			if drop {
				continue
			}
			if p, ok := prev[b.key]; ok && !startsWith(titles(b.s), titles(p)) {
				base := p.Rows[len(p.Rows)-1].Rank
				for j := range b.s.Rows {
					b.s.Rows[j].Rank = base + j + 1
				}
			}
			prev[b.key] = b.s
		}
		slides = append(slides, b.s)
	}
	return slides
}

// cardSlide is a card's slide by its keys; key is a list's names key. ok is false when the card
// has nothing to show.
func cardSlide(c deezer.RecapCard) (s Slide, key string, ok bool) {
	one := func(k string) string {
		if v := c.Get(k); len(v) > 0 {
			return v[0]
		}
		return ""
	}
	s = Slide{Surtitle: one("surtitle"), Title: one("title"), Subtitle: one("subtitle"), Caption: one("caption"), Sound: c.Sound}
	covers := c.Get("covers")
	switch {
	case c.Has("daysPlayed"):
		s.Layout, s.Months = LayoutCalendar, c.Get("monthNames")
		for _, d := range c.Get("daysPlayed") {
			n, _ := strconv.Atoi(d)
			s.Days = append(s.Days, n)
		}
	case listKey(c) != "":
		key = listKey(c)
		names := c.Get(key)
		subs := c.Get("artistNames")
		var values []string
		for _, k := range listValues {
			if v := c.Get(k); v != nil {
				values = v
				break
			}
		}
		at := func(list []string, i int) string {
			if i < len(list) {
				return list[i]
			}
			return ""
		}
		s.Layout = LayoutList
		for i, name := range names {
			s.Rows = append(s.Rows, SlideRow{Rank: i + 1, Picture: at(covers, i), Round: key == "artistsNames", Title: name, Subtitle: at(subs, i), Value: at(values, i)})
		}
	case hasAny(c, figureKeys):
		s.Layout = LayoutFigures
		for _, m := range c.Meta {
			if !slices.Contains(figureKeys, m.Key) || len(m.Value) == 0 {
				continue
			}
			r := SlideRow{Title: m.Value[0]}
			switch {
			case headedKeys[m.Key]:
				r.Items = m.Value[1:]
			case len(m.Value) > 1:
				r.Value = m.Value[1]
			}
			if of := placeOf[m.Key]; of > 0 && len(m.Value) > 2 {
				if p, err := strconv.Atoi(m.Value[2]); err == nil && p >= 1 && p <= of {
					r.Place, r.Of = p, of
				}
			}
			if pk, ok := rowPictures[m.Key]; ok {
				r.Picture, r.Round = one(pk), pk == "artistCover"
			}
			s.Rows = append(s.Rows, r)
		}
		s.Pictures = covers
		for _, k := range []string{"artistCover", "cover"} {
			if p := one(k); p != "" && s.Picture == "" {
				s.Picture, s.Round = p, k == "artistCover"
			}
		}
		if s.Picture == "" && len(covers) > 0 {
			s.Picture = covers[0]
		}
	case c.Has("genres"):
		s.Layout, s.Chips = LayoutChips, c.Get("genres")
	case hasAny(c, heroPictures):
		s.Layout = LayoutHero
		for _, k := range heroPictures {
			if p := one(k); p != "" {
				s.Picture, s.Round = p, k == "artistCover"
				break
			}
		}
		if s.Subtitle == "" {
			s.Subtitle = one("trackName")
		}
		if s.Caption == "" {
			s.Caption = one("artistName")
		}
	case len(covers) > 0:
		s.Layout, s.Pictures = LayoutMosaic, covers
	case c.Has("texts"):
		s.Layout, s.Chapter, s.Lines = LayoutText, true, c.Get("texts")
	default:
		// A title in two parts, or texts with no picture: lines, the last one large.
		var lines []string
		if t := c.Get("title"); len(t) > 1 {
			lines = append(lines, s.Surtitle)
			lines = append(lines, t...)
		} else {
			lines = []string{s.Surtitle, s.Title, s.Subtitle}
		}
		lines = append(lines, c.Get("cardTitles")...)
		lines = append(lines, s.Caption)
		lines = nonEmpty(lines)
		if len(lines) == 0 {
			return s, "", false
		}
		s = Slide{Layout: LayoutText, Lines: lines, Sound: c.Sound}
	}
	if s.Layout == LayoutList && len(s.Rows) == 0 || s.Layout == LayoutChips && len(s.Chips) == 0 || s.Layout == LayoutCalendar && len(s.Days) == 0 {
		return s, "", false
	}
	a := c.CTA
	switch {
	case a.Message != "":
		link := a.ShareLink
		if link == "" {
			link = webLink(a.Link)
		}
		s.Share = &SlideShare{Message: a.Message, Link: link}
	case a.Type == "GET_STARTED" && a.Link != "":
		link := webLink(a.Link)
		kind, id := deezer.ParseLink(link)
		s.Open = &SlideOpen{Label: a.Label, Link: link, Kind: kind, ID: id}
	}
	return s, key, true
}

// webLink is a Deezer link as the browser opens it: deezer://www.deezer.com/… as https://.
func webLink(link string) string {
	if rest, ok := strings.CutPrefix(link, "deezer://"); ok {
		return "https://" + rest
	}
	return link
}

// listKey is the card's names key when it has one beside a picture list, "" otherwise.
func listKey(c deezer.RecapCard) string {
	if !c.Has("covers") {
		return ""
	}
	for _, k := range listNames {
		if c.Has(k) {
			return k
		}
	}
	return ""
}

func hasAny(c deezer.RecapCard, keys []string) bool { return slices.ContainsFunc(keys, c.Has) }

func nonEmpty(in []string) []string {
	out := in[:0:0]
	for _, s := range in {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

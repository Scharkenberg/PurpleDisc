//go:build windows

package main

// My Deezer Year and My Deezer Month from the engine's slides, as rows. The year is a deck, one
// slide at a time, moving on by itself (6 s a slide, 3 s a text slide): Right and Left change
// slides (mirrored right to left), Space pauses, M mutes, Backspace closes; its last rows do the
// same for a reader who prefers Enter. This app plays no sound of its own, so Mute is kept for the
// other apps. The month is one page of sections whose tracks play and whose artists open.

import (
	"fmt"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

const vkM = 0x4D

// deck is the year's deck while it shows.
type deck struct {
	slides  []engine.Slide
	at      int
	left    time.Duration // until the next slide
	last    time.Time     // the clock's last look
	paused  bool
	muted   bool
	chapter []int
	title   string // the page's title while the deck shows it
}

// recap opens My Deezer Year's deck.
func (a *app) recap() {
	a.background(true, func() func() {
		slides, err := engine.RecapYearSlides()
		return func() {
			if err != nil || len(slides) == 0 {
				a.announce(recapFailed(err))
				return
			}
			d := &deck{slides: slides, muted: engine.RecapMuted()}
			for i, s := range slides {
				if i == 0 || s.Chapter {
					d.chapter = append(d.chapter, i)
				}
			}
			engine.RecapOpened()
			a.deck = d
			a.showSlide(0, true)
		}
	})
}

// recapFailed is what a reader hears when a recap cannot be read: the engine's sentence and where
// to see it instead.
func recapFailed(err error) string {
	text := engine.Text("errornone", "")
	if err != nil && engine.Retryable(err) {
		text = engine.ErrorText(err, "")
	}
	return text + " · " + engine.Text("recapOpenWeb", "") + ": " + engine.RecapWeb
}

// deckOn reports whether the deck still shows; one left behind is closed.
func (a *app) deckOn() bool {
	if a.deck == nil {
		return false
	}
	if a.page != a.deck.title {
		a.closeDeck()
		return false
	}
	return true
}

func (a *app) closeDeck() {
	if a.deck != nil {
		go engine.StopRecapSound()
		engine.RecapClosed()
	}
	a.deck = nil
}

// deckKey handles a key on the list while the deck shows.
func (a *app) deckKey(vk uintptr) bool {
	if !a.deckOn() {
		return false
	}
	rtl := i18n.RTL()
	switch {
	case vk == vkRight && !rtl, vk == vkLeft && rtl:
		a.stepSlide(1)
	case vk == vkLeft && !rtl, vk == vkRight && rtl:
		a.stepSlide(-1)
	case vk == vkSpace:
		a.deck.paused = !a.deck.paused
		a.showSlide(a.deck.at, false)
	case vk == vkM:
		a.deck.muted = !a.deck.muted
		engine.SetRecapMuted(a.deck.muted)
		engine.SetRecapSoundMuted(a.deck.muted)
		a.showSlide(a.deck.at, false)
	case vk == vkBack:
		a.closeDeck()
		return false // the list's Back goes on
	default:
		return false
	}
	return true
}

func (a *app) stepSlide(by int) {
	if to := a.deck.at + by; to >= 0 && to < len(a.deck.slides) {
		a.showSlide(to, false) // a manual change restarts the slide's time; a paused deck stays paused
	}
}

// followDeck moves a running deck on, from the player's timer.
func (a *app) followDeck() {
	if !a.deckOn() {
		return
	}
	d := a.deck
	now := time.Now()
	if !d.paused && !reducedMotion() { // with animations off in Windows the reader turns the slides
		d.left -= now.Sub(d.last)
	}
	d.last = now
	if d.left <= 0 && d.at < len(d.slides)-1 {
		a.showSlide(d.at+1, false)
	}
}

// showSlide shows slide i as rows; push keeps the page before the deck for Back.
func (a *app) showSlide(i int, push bool) {
	d := a.deck
	d.at, d.last = i, time.Now()
	engine.SetRecapSoundMuted(d.muted)
	go engine.PlayRecapSound(d.slides[i].Sound) // the slide's music; the same sound plays on
	d.left = 6 * time.Second
	if d.slides[i].Layout == engine.LayoutText {
		d.left = 3 * time.Second
	}
	chapter := 1
	for c, start := range d.chapter {
		if i >= start {
			chapter = c + 1
		}
	}
	state := []string{i18n.T("My Deezer Year"), fmt.Sprintf("%d/%d", i+1, len(d.slides)), fmt.Sprintf("%d/%d", chapter, len(d.chapter))}
	if d.paused {
		state = append(state, engine.Text("recapPause", ""))
	}
	if d.muted {
		state = append(state, engine.Text("recapMute", ""))
	}
	d.title = strings.Join(state, " · ")
	rows := slideRows(d.slides[i], false)
	s := d.slides[i]
	if s.Share != nil {
		rows = append(rows, row{kind: "deckShare", title: engine.Text("recapCopyLink", "")})
	} else if s.Open != nil {
		rows = append(rows, row{kind: "deckOpen", title: firstOf(s.Open.Label, engine.Text("recapOpenWeb", ""))})
	}
	rows = append(rows,
		row{kind: "deckNext", title: engine.Text("recapNext", "")},
		row{kind: "deckPrev", title: engine.Text("recapPrevious", "")},
		row{kind: "deckPause", title: engine.Text(map[bool]string{false: "recapPause", true: "recapPlay"}[d.paused], "")},
		row{kind: "deckMute", title: engine.Text(map[bool]string{false: "recapMute", true: "recapUnmute"}[d.muted], "")})
	a.showPage(rows, d.title, push)
	// The slide's lines read out as it shows.
	var lines []string
	for _, r := range rows {
		if r.kind == "hint" {
			lines = append(lines, r.title)
		}
	}
	a.announce(strings.Join(lines, ". "))
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// activateDeck does a deck row's action; false for another kind.
func (a *app) activateDeck(r row) bool {
	if r.kind == "channelItem" { // a channel's item: kind, id and link
		f := strings.SplitN(r.id, "\x00", 3)
		if len(f) == 3 {
			a.openLinked(f[0], f[1], f[2], r.title, r.art)
		}
		return true
	}
	if !strings.HasPrefix(r.kind, "deck") || !a.deckOn() {
		return false
	}
	d := a.deck
	s := d.slides[d.at]
	switch r.kind {
	case "deckNext":
		a.stepSlide(1)
	case "deckPrev":
		a.stepSlide(-1)
	case "deckPause":
		a.deckKey(vkSpace)
	case "deckMute":
		a.deckKey(vkM)
	case "deckShare":
		if a.setClipboard(strings.TrimSpace(s.Share.Message + " " + s.Share.Link)) {
			a.announce(engine.Text("recapLinkCopied", ""))
		}
	case "deckOpen":
		a.openLinked(s.Open.Kind, s.Open.ID, s.Open.Link, "", "")
	}
	return true
}

// openMonth opens a month of My Deezer Month as one page.
func (a *app) openMonth(id string) {
	var y, m int
	fmt.Sscanf(id, "%d-%d", &y, &m)
	a.background(true, func() func() {
		p, err := engine.RecapMonth(y, m)
		return func() {
			if err != nil || len(p.Sections) == 0 {
				a.announce(recapFailed(err))
				return
			}
			var rows []row
			for _, s := range p.Sections {
				if s.Heading != "" {
					rows = append(rows, row{kind: "header", title: s.Heading})
				}
				rows = append(rows, slideRows(s, true)...)
				for _, t := range s.Tracks {
					rows = append(rows, trackRow(deezer.Track{ID: t.ID, Name: t.Name, DurationMS: t.DurationMS, Artists: []deezer.Artist{{Name: t.ArtistLine}}}))
				}
			}
			a.showRows(rows, fmt.Sprintf("%s %d", monthName(m), y))
		}
	})
}

// slideRows are a slide's lines (as hints) and rows; playable keeps a month's tracks and artists
// as their rows.
func slideRows(s engine.Slide, playable bool) []row {
	var out []row
	add := func(texts ...string) {
		for _, t := range texts {
			if strings.TrimSpace(t) != "" {
				out = append(out, row{kind: "hint", title: t})
			}
		}
	}
	add(s.Surtitle, s.Title, s.Subtitle)
	add(s.Lines...)
	for _, r := range s.Rows {
		switch {
		case playable && r.Kind == "track" && r.Track != nil:
			tr := trackRow(deezer.Track{ID: r.ID, Name: r.Title, Artists: []deezer.Artist{{Name: r.Subtitle}}})
			tr.meta = strings.TrimSpace(r.Subtitle + " · " + r.Value)
			out = append(out, tr)
			continue
		case playable && r.Kind == "artist":
			out = append(out, row{kind: "artist", id: r.ID, title: r.Title, meta: r.Value, art: r.Picture})
			continue
		}
		add(r.Line())
		for _, it := range r.Items {
			add("    " + it)
		}
	}
	if len(s.Chips) > 0 {
		add(strings.Join(s.Chips, " · "))
	}
	add(s.CalendarLine())
	add(s.Caption)
	if s.Share != nil {
		add(s.Share.Message)
	}
	return out
}

// openChannel shows one of Deezer's channels as rows: each section's title, its items, and a
// row for View all where Deezer has more.
func (a *app) openChannel(page string) {
	a.background(true, func() func() {
		ch, err := engine.Channel(page)
		return func() {
			if err != nil || len(ch.Sections) == 0 {
				a.announce(recapFailed(err))
				return
			}
			var rows []row
			for _, s := range ch.Sections {
				if s.Title != "" {
					rows = append(rows, row{kind: "header", title: s.Title})
				}
				for _, it := range s.Items {
					switch it.Kind {
					case "track": // plays here, named at once
						rows = append(rows, trackRow(deezer.Track{ID: it.ID, Name: it.Title, ArtworkURL: it.Picture, Artists: []deezer.Artist{{Name: it.Subtitle}}}))
						continue
					case "live":
						st := deezer.Station{ID: it.ID, Name: it.Title, Picture: it.Picture, Playable: true}
						rows = append(rows, row{kind: "station", id: it.ID, title: it.Title, meta: it.Subtitle, art: it.Picture, station: st})
						continue
					}
					rows = append(rows, row{kind: "channelItem", id: it.Kind + "\x00" + it.ID + "\x00" + it.Link, title: it.Title, meta: it.Subtitle, art: it.Picture})
				}
				if s.More != "" {
					rows = append(rows, row{kind: "channelItem", id: "channel\x00" + s.More + "\x00", title: i18n.T("Show all")})
				}
			}
			a.showRows(rows, ch.Title)
		}
	})
}

// openLinked opens what a channel's item or a slide's button names: an item's page, a channel, the
// year's deck for its story, else the link in the browser.
// title and art: what the card showed, so the page it opens is named at once.
func (a *app) openLinked(kind, id, link, title, art string) {
	switch {
	case kind == "channel":
		a.openChannel(id)
	case kind == "story" && (id == "mdy" || id == "mdy-recap"):
		a.recap()
	case kind == "album" || kind == "artist" || kind == "playlist" || kind == "podcast":
		a.activate(row{kind: kind, id: id, title: title, art: art}, -1)
	case kind == "track":
		a.playTrack(deezer.Track{ID: id, Name: title, ArtworkURL: art}, false)
	case link != "":
		a.openURL(link)
	}
}

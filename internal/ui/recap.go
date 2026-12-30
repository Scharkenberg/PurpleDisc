package ui

// My Deezer Year and My Deezer Month in the terminal, from the engine's slides as lines and rows.
// The year is a deck, one slide at a time, that moves on by itself (6 s a slide, 3 s a text
// slide): → and ← (l, h) change slides, space pauses, m mutes, esc closes. The terminal plays no
// sound of its own, so Mute is only kept for the other apps. The month is one page of sections
// whose tracks play and whose artists open.

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

type recapMsg struct {
	slides []engine.Slide
	month  bool
	title  string
	err    error
}

type deckTickMsg struct{ seq int }

func recapYearCmd() tea.Cmd {
	return func() tea.Msg {
		s, err := engine.RecapYearSlides()
		return recapMsg{slides: s, title: i18n.T("My Deezer Year"), err: err}
	}
}

func recapMonthCmd(id string) tea.Cmd {
	return func() tea.Msg {
		var y, mo int
		if _, err := fmt.Sscanf(id, "%d-%d", &y, &mo); err != nil {
			return recapMsg{month: true, err: deezer.ErrNoRecap}
		}
		p, err := engine.RecapMonth(y, mo)
		if err != nil {
			return recapMsg{month: true, err: err}
		}
		return recapMsg{slides: p.Sections, month: true, title: fmt.Sprintf("%s %d", engine.MonthName(mo), y)}
	}
}

// deck is the year's deck while it shows.
type deck struct {
	slides  []engine.Slide
	at      int
	left    int // tenths of a second until the next slide, from started
	started time.Time
	paused  bool
	held    bool // paused by an overlay in front of the deck (help, credits, the queue…), not by the reader
	muted   bool
	seq     int // the tick that counts; an older one does nothing
	opened  bool
	chapter []int
	title   string // the list's title while the deck shows it
}

func slideLength(s engine.Slide) int {
	if s.Layout == engine.LayoutText {
		return 30
	}
	return 60
}

// deckTick is one timer for the slide's remaining time; none while paused (the frame does not
// redraw ten times a second for a slide that changes every 3 or 6 s).
func (m *Model) deckTick() tea.Cmd {
	d := m.deck
	if d == nil || d.paused {
		return nil
	}
	d.seq++
	seq := d.seq
	d.started = time.Now()
	return tea.Tick(time.Duration(max(1, d.left))*100*time.Millisecond, func(time.Time) tea.Msg { return deckTickMsg{seq} })
}

// recapUpdate handles the replies above and the deck's clock.
func (m *Model) recapUpdate(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case recapMsg:
		m.loading = false
		if msg.err != nil || len(msg.slides) == 0 {
			m.status = engine.ErrorText(msg.err, i18n.Locale()) + " · " + engine.Text("recapOpenWeb", "") + ": " + engine.RecapWeb
			if msg.err == nil || engine.ErrorKind(msg.err) == "none" {
				m.status = engine.Text("errornone", "") + " · " + engine.Text("recapOpenWeb", "") + ": " + engine.RecapWeb
			}
			return m, nil, true
		}
		if msg.month {
			mm, cmd := m.showMenuList(msg.title, monthRows(msg.slides))
			return mm, cmd, true
		}
		d := &deck{slides: msg.slides, muted: engine.RecapMuted(), opened: true}
		for i, s := range msg.slides {
			if i == 0 || s.Chapter {
				d.chapter = append(d.chapter, i)
			}
		}
		m.deck = d
		engine.RecapOpened()
		m.showSlide(0)
		return m, m.deckTick(), true
	case channelMsg:
		m.loading = false
		if msg.err != nil || msg.ch == nil || len(msg.ch.Sections) == 0 {
			m.status = engine.Text("errornone", "")
			return m, nil, true
		}
		mm, cmd := m.showMenuList(msg.ch.Title, channelRows(msg.ch))
		return mm, cmd, true
	case deckTickMsg:
		d := m.deck
		if d == nil || msg.seq != d.seq {
			return m, nil, true
		}
		if m.screen != screenList || m.list.Title != d.title {
			m.closeDeck()
			return m, nil, true
		}
		if d.paused || d.at >= len(d.slides)-1 {
			return m, nil, true // the last slide stays
		}
		m.showSlide(d.at + 1)
		return m, m.deckTick(), true
	}
	return m, nil, false
}

// deckKey handles a key while the deck shows; false leaves it to the list.
func (m *Model) deckKey(k string) (tea.Cmd, bool) {
	d := m.deck
	if d == nil {
		return nil, false
	}
	if m.screen != screenList || m.list.Title != d.title { // the reader went elsewhere
		m.closeDeck()
		return nil, false
	}
	rtl := i18n.RTL()
	switch k {
	case "right", "l", "n":
		m.stepSlide(map[bool]int{false: 1, true: -1}[rtl])
		return m.deckTick(), true // the new slide's own time
	case "left", "h", "p":
		m.stepSlide(map[bool]int{false: -1, true: 1}[rtl])
		return m.deckTick(), true
	case "space":
		left := d.left
		if !d.paused { // what is left of the slide's time waits for the resume
			left = max(1, d.left-int(time.Since(d.started)/(100*time.Millisecond)))
		}
		d.paused = !d.paused
		m.showSlide(d.at)
		d.left = left
		if d.paused {
			d.seq++ // the running timer no longer counts
		}
		return m.deckTick(), true
	case "m":
		d.muted = !d.muted
		engine.SetRecapMuted(d.muted)
		engine.SetRecapSoundMuted(d.muted)
		left := d.left
		m.showSlide(d.at)
		d.left = left // the slide's timer runs on
	case "esc", "q":
		m.closeDeck()
		return nil, false // the list's own esc goes back
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) stepSlide(by int) {
	if to := m.deck.at + by; to >= 0 && to < len(m.deck.slides) {
		m.showSlide(to) // a manual change restarts the slide's time; a paused deck stays paused
	}
}

// holdDeck pauses the deck while an overlay is in front of it, keeping what is left of the
// slide's time.
func (m *Model) holdDeck() {
	d := m.deck
	if d == nil || d.paused {
		return
	}
	d.left = max(1, d.left-int(time.Since(d.started)/(100*time.Millisecond)))
	d.paused, d.held = true, true
	d.seq++ // the running timer no longer counts
}

// releaseDeck runs the deck on when the overlay that held it closes.
func (m *Model) releaseDeck() tea.Cmd {
	d := m.deck
	if d == nil || !d.held {
		return nil
	}
	d.paused, d.held = false, false
	return m.deckTick()
}

func (m *Model) closeDeck() {
	if m.deck != nil && m.deck.opened {
		go engine.StopRecapSound()
		engine.RecapClosed()
	}
	m.deck = nil
}

// showSlide shows slide i as the list's rows, with the deck's place and state in the title.
func (m *Model) showSlide(i int) {
	d := m.deck
	d.at, d.left = i, slideLength(d.slides[i])
	if d.opened { // the slide's music, on the engine's second player (the same sound plays on)
		engine.SetRecapSoundMuted(d.muted)
		go engine.PlayRecapSound(d.slides[i].Sound)
	}
	chapter := 1
	for c, start := range d.chapter {
		if i >= start {
			chapter = c + 1
		}
	}
	state := []string{fmt.Sprintf("%d/%d", i+1, len(d.slides)), fmt.Sprintf("%d/%d", chapter, len(d.chapter))}
	if d.paused {
		state = append(state, engine.Text("recapPause", ""))
	}
	if d.muted {
		state = append(state, engine.Text("recapMute", ""))
	}
	title := i18n.T("My Deezer Year") + " · " + strings.Join(state, " · ")
	d.title = title
	_, _ = m.showMenuList(title, slideRows(d.slides[i], false))
	m.status = "← → · space " + engine.Text("recapPause", "") + " · m " + engine.Text("recapMute", "") + " · esc " + engine.Text("recapClose", "")
}

func info(s string) list.Item { return row{kind: rowInfo, title: s} }

// slideRows are a slide's lines and rows; playable keeps a month's tracks and artists as their rows.
func slideRows(s engine.Slide, playable bool) []list.Item {
	var out []list.Item
	add := func(texts ...string) {
		for _, t := range texts {
			if strings.TrimSpace(t) != "" {
				out = append(out, info(t))
			}
		}
	}
	add(s.Surtitle, s.Title, s.Subtitle)
	add(s.Lines...)
	for _, r := range s.Rows {
		switch {
		case playable && r.Kind == "track" && r.Track != nil:
			t := deezer.Track{ID: r.ID, Name: r.Title, Artists: []deezer.Artist{{Name: r.Subtitle}}}
			tr := trackRow(t)
			tr.right = r.Value
			out = append(out, tr)
			continue
		case playable && r.Kind == "artist":
			ar := artistRow(deezer.ArtistInfo{ID: r.ID, Name: r.Title})
			ar.desc = r.Value
			out = append(out, ar)
			continue
		}
		add(r.Line())
		for _, it := range r.Items {
			add("  " + it)
		}
	}
	if len(s.Chips) > 0 {
		add(strings.Join(s.Chips, " · "))
	}
	add(s.CalendarLine())
	add(s.Caption)
	if s.Share != nil {
		add(s.Share.Message, s.Share.Link)
	}
	if s.Open != nil {
		// The slide's button: a channel opens here, any other link in the browser.
		label := s.Open.Label
		if label == "" {
			label = engine.Text("recapOpenWeb", "")
		}
		if s.Open.Kind == "channel" {
			out = append(out, row{kind: rowMenu, title: label, action: actChannel, id: s.Open.ID})
		} else {
			out = append(out, row{kind: rowMenu, title: label, action: actLink, text: s.Open.Link})
		}
	}
	return out
}

// monthRows are a month's sections under their headings; its playlist's tracks follow it.
func monthRows(sections []engine.Slide) []list.Item {
	var out []list.Item
	for _, s := range sections {
		if s.Heading != "" {
			out = append(out, row{kind: rowSection, title: s.Heading})
		}
		out = append(out, slideRows(s, true)...)
		for _, t := range s.Tracks {
			out = append(out, trackRow(deezer.Track{ID: t.ID, Name: t.Name, DurationMS: t.DurationMS, Artists: []deezer.Artist{{Name: t.ArtistLine}}}))
		}
	}
	return out
}

type channelMsg struct {
	ch  *deezer.Channel
	err error
}

func channelCmd(page string) tea.Cmd {
	return func() tea.Msg {
		ch, err := engine.Channel(page)
		return channelMsg{ch, err}
	}
}

// channelRows are a channel's sections under their titles: its items as the rows of their kind,
// the year's story as the deck, a link elsewhere for the browser, View all as another channel.
func channelRows(ch *deezer.Channel) []list.Item {
	var out []list.Item
	for _, s := range ch.Sections {
		if s.Title != "" {
			out = append(out, row{kind: rowSection, title: s.Title})
		}
		for _, it := range s.Items {
			switch it.Kind {
			case "playlist":
				out = append(out, row{kind: rowPlaylist, title: it.Title, desc: it.Subtitle, playlist: deezer.Playlist{ID: it.ID, Name: it.Title}})
			case "album":
				out = append(out, row{kind: rowAlbum, title: it.Title, desc: it.Subtitle, album: deezer.Album{ID: it.ID, Name: it.Title}})
			case "artist":
				out = append(out, row{kind: rowArtist, title: it.Title, desc: it.Subtitle, artist: deezer.ArtistInfo{ID: it.ID, Name: it.Title}})
			case "podcast":
				out = append(out, row{kind: rowPodcast, title: it.Title, desc: it.Subtitle, podcast: deezer.Podcast{ID: it.ID, Name: it.Title}})
			case "track": // plays, as on the other apps
				out = append(out, row{kind: rowTrack, title: it.Title, desc: it.Subtitle, track: deezer.Track{ID: it.ID, Name: it.Title, ArtworkURL: it.Picture}})
			case "live":
				out = append(out, row{kind: rowStation, title: it.Title, desc: it.Subtitle, station: deezer.Station{ID: it.ID, Name: it.Title, Picture: it.Picture, Playable: true}})
			case "channel":
				out = append(out, row{kind: rowMenu, title: it.Title, desc: it.Subtitle, action: actChannel, id: it.ID})
			case "story":
				if it.ID == "mdy" || it.ID == "mdy-recap" {
					out = append(out, row{kind: rowMenu, title: it.Title, desc: it.Subtitle, action: actRecap})
					continue
				}
				fallthrough
			default:
				if it.Link != "" {
					out = append(out, row{kind: rowMenu, title: it.Title, desc: it.Subtitle, action: actLink, text: it.Link})
				}
			}
		}
		if s.More != "" {
			out = append(out, row{kind: rowMenu, title: i18n.T("Show all"), action: actChannel, id: s.More})
		}
	}
	return out
}

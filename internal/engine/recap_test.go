package engine

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

func resetRecap(t *testing.T) {
	clear := func() {
		recap.Lock()
		recap.user, recap.lang, recap.cards, recap.checked = "", "", nil, time.Time{}
		recap.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// A request that got no answer is not kept: the next call asks again and gets the story; no
// story is "none".
func TestRecapErrorIsAskedAgain(t *testing.T) {
	fd := offlineEngine(t, "1001")
	resetRecap(t)
	fd.mu.Lock()
	fd.pipeFails, fd.story = 1, `[{"id":"mdy26-intro","meta":[{"type":"texts","value":["Hi"]}],"template":{}}]`
	fd.mu.Unlock()
	if RecapAvailable() {
		t.Fatal("a story from a failed request")
	}
	if !RecapAvailable() {
		t.Fatal("the story was not asked for again after a failed request")
	}
	var deck RecapDeck
	if err := json.Unmarshal(RecapYearJSON(), &deck); err != nil || len(deck.Slides) != 1 || deck.Web != RecapWeb {
		t.Fatalf("deck = %+v, %v", deck, err)
	}
	resetRecap(t)
	fd.mu.Lock()
	fd.story = ""
	fd.mu.Unlock()
	var reply map[string]string
	_ = json.Unmarshal(RecapYearJSON(), &reply)
	if reply["kind"] != "none" {
		t.Fatalf("no story: %v, want kind none", reply)
	}
}

func card(id string, kv ...any) deezer.RecapCard {
	c := deezer.RecapCard{ID: id, Sound: "77"}
	for i := 0; i+1 < len(kv); i += 2 {
		switch v := kv[i+1].(type) {
		case string:
			c.Meta = append(c.Meta, deezer.RecapMeta{Key: kv[i].(string), Value: []string{v}})
		case []string:
			c.Meta = append(c.Meta, deezer.RecapMeta{Key: kv[i].(string), Value: v})
		}
	}
	return c
}

func list(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + string(rune('A'+i))
	}
	return out
}

// Every card of the story's table gets its layout by its keys; unavailable cards, cards with
// nothing to show and a top 5 that starts the top 10 go; a list that goes on keeps its ranks.
func TestYearSlides(t *testing.T) {
	share := deezer.RecapCTA{Type: "SHARE", Message: "My year #mydeezeryear", ShareLink: "https://www.deezer.com/track/1"}
	firstTrack := card("first-track-of-year", "cover", "https://c/1.jpg", "surtitle", "First", "title", "Song", "subtitle", "Artist", "caption", "Jan 1", "available", "true")
	firstTrack.CTA = share
	quiz := card("quiz-share", "title", "Quiz", "subtitle", "Play with friends", "cardTitles", []string{"Q1", "Q2"}, "longSharingLink", "https://link.deezer.com/x")
	quiz.CTA = deezer.RecapCTA{Type: "GET_STARTED", Link: "https://link.deezer.com/x", Message: "Try my quiz"}
	playlists := card("top-playlists", "title", "Your channel", "subtitle", "Three playlists", "covers", list("p", 3), "coversTitles", list("P", 3))
	playlists.CTA = deezer.RecapCTA{Type: "GET_STARTED", Label: "Open", Link: "deezer://www.deezer.com/channels/mydeezeryear"}
	days := make([]string, 334)
	for i := range days {
		days[i] = "0"
	}
	days[3], days[234] = "1", "2"
	cards := []deezer.RecapCard{
		card("mdy26-logo", "title", "2026", "covers", list("c", 6)),
		card("mdy26-intro", "texts", []string{"Your year", "in music"}),
		firstTrack,
		card("minutes-streamed", "title", []string{"You listened", "3 596 minutes"}, "caption", "More than last year", "currentYear", "3596", "lastYear", "3000", "difference", "596"),
		card("top-listeners", "title", "Top 5%", "surtitle", "You are in the"),
		card("routine-calendar", "surtitle", "Days", "title", "35 days", "caption", "August 23", "monthNames", list("M", 11), "daysPlayed", days),
		card("routine-recap", "title", "Your routine", "time", []string{"Evening", "7 pm", "4"}, "day", []string{"Sunday", "Sun", "7"}, "month", []string{"August", "Aug", "8"}),
		card("total-genres", "title", "30 genres", "genres", []string{"Pop", "Rock"}),
		card("top-genre", "surtitle", "Top genre", "title", "Pop"),
		card("trendsetter-track", "surtitle", "Trendsetter", "title", "Early", "trackName", "Tune", "artistName", "Band", "cover", "https://c/t.jpg"),
		card("top5-tracks", "title", "Top 5", "covers", list("c", 5), "trackNames", list("T", 5), "artistNames", list("a", 5), "nbPlays", list("n", 5)),
		card("top10-tracks", "title", "Top 10", "covers", list("c", 10), "trackNames", list("T", 10), "artistNames", list("a", 10), "nbPlays", list("n", 10)),
		card("top-albums", "title", "Albums", "covers", list("c", 5), "albumNames", list("B", 5), "artistNames", list("a", 5), "timePlayed", list("h", 5), "caption", "x"),
		card("total-artists", "title", []string{"You played", "120 artists"}),
		card("trendsetter-artist", "cover", "https://a/1.jpg", "surtitle", "Trendsetter", "title", "Band", "subtitle", "Before it was cool"),
		card("artist-discovery-recap", "surtitle", "Discovery", "title", "Explorer", "discovery", []string{"Discovered", "40"}, "favorites", []string{"Favorites", "10"}, "trendsetter", []string{"Trendsetter", "2"}, "covers", list("c", 3)),
		card("artist-podium", "title", "Podium", "covers", list("c", 5), "artistsNames", list("X", 3), "timePlayed", list("h", 3)),
		card("top-artist", "surtitle", "Top", "title", "Band", "artistCover", "https://a/2.jpg", "listeningTime", []string{"Time", "40 h"}, "albumCover", "https://al.jpg", "topAlbum", []string{"Album", "Best"}, "trackCover", "https://tr.jpg", "topTrack", []string{"Track", "Hit"}),
		card("artist-top10", "title", "Top 10", "covers", list("c", 7), "artistsNames", list("K", 7), "timePlayed", list("h", 7)),
		card("superfan-artist", "surtitle", "Superfan", "title", "Band", "artistCover", "https://a/3.jpg", "listeningTime", []string{"Time", "9 h"}, "topPercent", []string{"Top", "1%"}, "fanRanking", []string{"Rank", "#12"}),
		card("new-entry-artist", "cover", "https://a/4.jpg", "title", "New entry"),
		card("grid-recap", "covers", list("g", 25)),
		card("final-recap", "covers", list("c", 7), "topArtists", []string{"Top artists", "A1", "A2"}, "topTracks", []string{"Top tracks", "T1"}, "minuteListened", []string{"Minutes", "3596"}, "topGenre", []string{"Genre", "Pop"}),
		quiz,
		playlists,
		card("looped-track", "available", "false", "cover", "https://x.jpg", "title", "Hidden"),
		card("niche-track", "available", "true"),
		card("weird", "foo", "bar"),
		card("mdy99-new-card", "cover", "https://n.jpg", "title", "Known keys"),
	}
	slides := yearSlides(cards)
	var got []string
	for _, s := range slides {
		got = append(got, s.Layout)
	}
	want := "mosaic text hero text text calendar figures chips text hero list list text hero figures list figures list figures hero mosaic figures text list hero"
	if strings.Join(got, " ") != want {
		t.Fatalf("layouts\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	at := func(i int) Slide { return slides[i] }
	if !at(1).Chapter || at(0).Chapter || at(1).Lines[1] != "in music" {
		t.Errorf("intro = %+v", at(1))
	}
	if s := at(2); s.Picture != "https://c/1.jpg" || s.Round || s.Share == nil || s.Share.Message != share.Message || s.Share.Link != share.ShareLink || s.Sound != "77" {
		t.Errorf("first track = %+v", s)
	}
	if s := at(3); strings.Join(s.Lines, "|") != "You listened|3 596 minutes|More than last year" {
		t.Errorf("minutes = %+v", s.Lines)
	}
	if s := at(4); strings.Join(s.Lines, "|") != "You are in the|Top 5%" {
		t.Errorf("top listeners = %+v", s.Lines)
	}
	if s := at(5); len(s.Months) != 11 || len(s.Days) != 334 || s.Days[234] != 2 || s.Days[3] != 1 || s.Caption != "August 23" {
		t.Errorf("calendar = %d months, %d days", len(s.Months), len(s.Days))
	}
	if r := at(6).Rows; len(r) != 3 || r[0].Place != 0 || r[1].Place != 7 || r[1].Of != 7 || r[2].Place != 8 || r[2].Of != 12 || r[2].Value != "Aug" {
		t.Errorf("routine = %+v", r)
	}
	if s := at(9); s.Subtitle != "Tune" || s.Caption != "Band" {
		t.Errorf("trendsetter track = %+v", s)
	}
	if r := at(10).Rows; len(r) != 10 || r[0].Rank != 1 || r[9].Title != "TJ" || r[2].Subtitle != "aC" || r[2].Value != "nC" {
		t.Errorf("top 10 (the top 5 dropped) = %+v", r)
	}
	if r := at(11).Rows; r[0].Title != "BA" || r[0].Value != "hA" {
		t.Errorf("albums = %+v", r)
	}
	if s := at(13); s.Round || s.Picture != "https://a/1.jpg" {
		t.Errorf("trendsetter artist = %+v", s)
	}
	if s := at(14); len(s.Rows) != 3 || len(s.Pictures) != 3 {
		t.Errorf("discovery = %+v", s)
	}
	if r := at(15).Rows; len(r) != 3 || !r[0].Round || r[0].Rank != 1 {
		t.Errorf("podium = %+v", r)
	}
	if s := at(16); !s.Round || s.Picture != "https://a/2.jpg" || s.Rows[1].Picture != "https://al.jpg" || s.Rows[2].Picture != "https://tr.jpg" {
		t.Errorf("top artist = %+v", s)
	}
	if r := at(17).Rows; r[0].Rank != 4 || r[6].Rank != 10 {
		t.Errorf("top 10 after the podium goes on from 4: %+v", r)
	}
	if r := at(21).Rows; strings.Join(r[0].Items, ",") != "A1,A2" || r[0].Title != "Top artists" || r[2].Value != "3596" {
		t.Errorf("final recap = %+v", r)
	}
	if s := at(22); s.Share == nil || s.Share.Message != "Try my quiz" || s.Share.Link != "https://link.deezer.com/x" || !strings.Contains(strings.Join(s.Lines, "|"), "Q2") {
		t.Errorf("quiz = %+v", s)
	}
	if s := at(23); s.Open == nil || s.Open.Link != "https://www.deezer.com/channels/mydeezeryear" || s.Open.Kind != "channel" || s.Open.ID != "channels/mydeezeryear" || s.Share != nil || s.Rows[2].Title != "PC" {
		t.Errorf("playlists = %+v", s)
	}
	if s := at(24); s.Title != "Known keys" || s.Picture != "https://n.jpg" {
		t.Errorf("unknown card = %+v", s)
	}
	b, _ := json.Marshal(slides)
	for _, never := range []string{"currentYear", "longSharingLink", "3000"} {
		if strings.Contains(string(b), never) {
			t.Errorf("the deck shows %s", never)
		}
	}
}

func monthFixture() *deezer.MonthStats {
	tr := func(id, name string) deezer.Track {
		return deezer.Track{ID: id, Name: name, Artists: []deezer.Artist{{ID: "5", Name: "Ann"}}, ArtworkURL: "https://c/" + id + ".jpg"}
	}
	ann := deezer.RecapArtist{ID: "5", Name: "Ann", Picture: "https://p/5.jpg"}
	return &deezer.MonthStats{Year: 2026, Month: 11, Streams: 400, Minutes: 1200, MinutesPrev: 1000, AverageMinutes: 900,
		Artists: 40, ArtistsPrev: 30, Tracks: 120, TracksPrev: 130, NewTracks: 70,
		TopTracks:  []deezer.RecapTrackCount{{Track: tr("1", "One"), Plays: 30}, {Track: tr("2", "Two"), Plays: 1}},
		TopArtists: []deezer.RecapArtistMinutes{{Artist: ann, Minutes: 90}, {Artist: deezer.RecapArtist{ID: "6", Name: "Bo"}, Minutes: 45}},
		Genres:     []deezer.RecapGenre{{Genre: "Pop", Minutes: 300, Artists: []deezer.RecapArtist{ann}}},
		Evolution:  []deezer.RecapGenre{{Genre: "Pop", Minutes: 300, Months: []deezer.RecapGenreMonth{{Year: 2026, Month: 10, Minutes: 100}, {Year: 2026, Month: 11, Minutes: 200}, {Year: 2026, Month: 12, Minutes: 40}}}},
		Periods:    []string{"evening"},
		Moods:      []deezer.RecapMood{{Mood: "chill", Title: "Chillout", Percent: 40.4, Top: []deezer.RecapTrackCount{{Track: tr("1", "One"), Plays: 3}}}},
		Opposite:   &deezer.RecapMood{Mood: "unknown_mood", Title: "Deezer's name", Percent: 3.6},
		Discovered: []deezer.RecapDiscovered{{Artist: deezer.RecapArtist{ID: "8", Name: "Cy"}, Minutes: 20, Date: "2026-11-03"}, {Artist: ann, Minutes: 61, Date: "2026-11-09"}},
		Fandom:     []deezer.RecapFandom{{Artist: ann, TotalFans: 1000, Rank: 12}},
		Featured:   []deezer.RecapFeatured{{Track: tr("1", "One"), New: true}, {Track: tr("2", "Two")}},
		Women:      &deezer.RecapWomen{Streams: 200, WomenStreams: 50, Artists: 20, WomenArtists: 5, AvgStreams: 100, AvgWomenStreams: 30, AvgArtists: 10, AvgWomenArtists: 4, Top: []deezer.RecapArtist{ann}},
		Playlist:   &deezer.RecapPlaylist{ID: "monthly-top-202611", Title: "Top of November", Cover: "https://s.jpg", Tracks: []deezer.Track{tr("1", "One")}},
	}
}

func headings(ss []Slide) string {
	var h []string
	for _, s := range ss {
		h = append(h, s.Heading)
	}
	return strings.Join(h, "|")
}

// The month's sections, in order, with the engine's sentences for each case.
func TestMonthSections(t *testing.T) {
	i18n.SetLocale("en")
	s := monthFixture()
	ss := monthSections(s)
	if got := headings(ss); got != "|Listening time|Top artists|Top tracks|Top genres|New this month|When you listen|New or familiar|Your place among fans|Genres over the year|Women artists|Moods|Playlist" {
		t.Fatalf("sections %s", got)
	}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %q, want %q", what, got, want)
		}
	}
	check("header", ss[0].Title, "November 2026")
	check("minutes", ss[1].Title, "1200 minutes")
	check("more minutes", ss[1].Subtitle, "200 minutes more than in October")
	check("bar label", ss[1].Rows[1].Title, "October")
	if ss[1].Rows[0].Fraction != 1 || ss[1].Rows[1].Fraction <= 0.8 {
		t.Errorf("bars %+v", ss[1].Rows)
	}
	check("artists", ss[2].Title, "40 artists")
	check("more artists", ss[2].Subtitle, "10 more than in October")
	check("artist time", ss[2].Rows[0].Value, "2 hours")
	check("artist minutes", ss[2].Rows[1].Value, "45 minutes")
	check("fewer tracks", ss[3].Subtitle, "10 fewer than in October")
	check("plays", ss[3].Rows[0].Value, "30 plays")
	check("one play", ss[3].Rows[1].Value, "1 play")
	if r := ss[3].Rows[0]; r.Kind != "track" || r.Track == nil || r.Track.ID != "1" || r.Subtitle != "Ann" {
		t.Errorf("track row %+v", r)
	}
	check("genre artists", ss[4].Rows[0].Subtitle, "Ann")
	check("new artist", ss[5].Title, "Ann")
	check("first played", ss[5].Subtitle, "First played on November 9")
	check("period", ss[6].Lines[0], "Mostly in the evening")
	check("explorer", ss[7].Title, "58% of your tracks were new to you")
	check("new mark", ss[7].Rows[0].Value, "New")
	check("known mark", ss[7].Rows[1].Value, "Known")
	check("fan", ss[8].Title, "Fan #12 of 1000 of Ann")
	check("evolution", strings.Join(ss[9].Rows[0].Items, ","), "Oct 2 hours,Nov 3 hours,Dec 40 minutes")
	check("women", ss[10].Title, "25% of your streams were by women artists")
	check("women average", ss[10].Subtitle, "Average listener: 30%")
	check("mood", ss[11].Rows[0].Title, "40% Chill")
	check("mood unknown", ss[11].Rows[1].Title, "4% Deezer's name")
	check("mood tracks", ss[11].Rows[0].Items[0], "One · 3 plays")
	check("playlist", ss[12].Title, "Your top tracks of November")
	if len(ss[12].Tracks) != 1 {
		t.Errorf("playlist tracks %d", len(ss[12].Tracks))
	}

	// The other cases of each sentence.
	s.MinutesPrev, s.Minutes = 0, 800
	check("less than average", monthSections(s)[1].Subtitle, "100 minutes less than the average listener")
	check("average bar", monthSections(s)[1].Rows[1].Title, "Average listener")
	s.Minutes = 900
	check("same as average", monthSections(s)[1].Subtitle, "The same as the average listener")
	s.MinutesPrev, s.Minutes = 1000, 999
	check("one minute less", monthSections(s)[1].Subtitle, "1 minute less than in October")
	s.Minutes = 1000
	check("same minutes", monthSections(s)[1].Subtitle, "The same as in October")
	s.Minutes, s.MinutesPrev = 12000, 0
	check("hours", monthSections(s)[1].Title, "200 hours")
	s.ArtistsPrev = 0
	check("no previous month", monthSections(s)[2].Subtitle, "")
	s.ArtistsPrev = 40
	check("same artists", monthSections(s)[2].Subtitle, "The same as in October")
	s.NewTracks = 30
	check("loyal", findSection(monthSections(s), "New or familiar").Title, "75% of your tracks were ones you already knew")
	s.Women.Streams = 100 // 25 % of the month's streams: artists instead
	check("women artists", findSection(monthSections(s), "Women artists").Title, "25% of the artists you played were women")
	s.Women.Artists = 5
	if findSection(monthSections(s), "Women artists").Heading != "" {
		t.Error("the women share shows below 30 % coverage")
	}
	for value, want := range map[string]string{"earlyMorning": "Mostly in the early morning", "morning": "Mostly in the morning", "lunchBreak": "Mostly at lunchtime",
		"afternoon": "Mostly in the afternoon", "night": "Mostly at night", "lateNight": "Mostly late at night"} {
		s.Periods = []string{value}
		check("period "+value, findSection(monthSections(s), "When you listen").Lines[0], want)
	}
	for value, want := range map[string]string{"focus": "Focus", "melancholy": "Sad", "happy": "Happy", "motivation": "Motivation", "party": "Party", "you_and_me": "Love"} {
		s.Moods[0].Mood = value
		check("mood "+value, findSection(monthSections(s), "Moods").Rows[0].Title, "40% "+want)
	}

	// Every optional part absent: the header and listening time only.
	bare := &deezer.MonthStats{Year: 2026, Month: 1, Minutes: 30, Periods: []string{"teatime"}}
	if got := headings(monthSections(bare)); got != "|Listening time" {
		t.Errorf("bare month: %s", got)
	}
	if h := monthSections(bare)[0]; h.Layout != LayoutText || h.Lines[0] != "January 2026" {
		t.Errorf("bare header %+v", h)
	}
	if _, err := RecapMonth(2026, 11); !errors.Is(err, errNotReady) && err == nil {
		t.Errorf("RecapMonth without a client: %v", err)
	}
}

func findSection(ss []Slide, heading string) Slide {
	for _, s := range ss {
		if s.Heading == heading {
			return s
		}
	}
	return Slide{}
}

// The story's sounds: a URL as it comes, nothing to play for what is neither a URL nor a track id,
// and no request without a network client.
func TestRecapSound(t *testing.T) {
	for in, want := range map[string]string{
		"https://cdnt-preview.dzcdn.net/a.mp3": "https://cdnt-preview.dzcdn.net/a.mp3",
		"":                                     "",
		"file:///etc/passwd":                   "",
		"12ab":                                 "",
	} {
		if got := RecapSound(in); got != want {
			t.Errorf("RecapSound(%q) = %q, want %q", in, got, want)
		}
	}
}

// The frame page (quizzes and the AI playlist) hands back what the page asks.
func TestRecapActions(t *testing.T) {
	for _, c := range []struct{ uri, action, link string }{
		{"purpledisc-recap:close", "close", ""},
		{"purpledisc-recap:open?deezer%3A%2F%2Fwww.deezer.com%2Fchannels%2Fmydeezeryear", "open", "https://www.deezer.com/channels/mydeezeryear"},
		{"purpledisc-recap:like?https%3A%2F%2Fwww.deezer.com%2Ftrack%2F3135556", "like", "https://www.deezer.com/track/3135556"},
		{"purpledisc-recap:open", "", ""},
		{"purpledisc-recap:delete?x", "", ""},
		{"https://www.deezer.com/track/1", "", ""},
	} {
		if a, l := RecapAction(c.uri); a != c.action || l != c.link {
			t.Errorf("RecapAction(%q) = %q, %q; want %q, %q", c.uri, a, l, c.action, c.link)
		}
	}
	if page := framePage("https://x.deezer.com/q?a=1&b=2", true); !strings.Contains(page, "a=1&amp;b=2") || !strings.Contains(page, "background:#000") {
		t.Error("frame page")
	}
}

// The sentences in another language, plural forms by its rule.
func TestMonthSectionsRussian(t *testing.T) {
	i18n.SetLocale("ru")
	t.Cleanup(func() { i18n.SetLocale("en") })
	ss := monthSections(monthFixture())
	if got := ss[2].Title; got != "40 исполнителей" {
		t.Errorf("artists = %q", got)
	}
	if got := ss[1].Subtitle; !strings.HasPrefix(got, "На 200 минут больше") {
		t.Errorf("minutes = %q", got)
	}
	if got := ss[3].Rows[1].Value; got == "" || strings.Contains(got, "%!") {
		t.Errorf("plays = %q", got)
	}
}

// A month's banner closed stays closed (playback.json), another month's still shows, and a
// second close keeps one key.
func TestMonthBannerDismissed(t *testing.T) {
	cacheProfile(t)
	if MonthBannerClosed(2026, 11) {
		t.Fatal("closed before any close")
	}
	DismissMonthBanner(2026, 11)
	DismissMonthBanner(2026, 11)
	if !MonthBannerClosed(2026, 11) || MonthBannerClosed(2026, 10) {
		t.Fatalf("closed: november %v, october %v", MonthBannerClosed(2026, 11), MonthBannerClosed(2026, 10))
	}
	if pb, _ := config.LoadPlayback(); strings.Count(pb.RecapDismissed, "2026-11") != 1 {
		t.Fatalf("kept %q, want the key once", pb.RecapDismissed)
	}
}

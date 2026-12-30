package deezer

import (
	"errors"
	"testing"
	"time"
)

// My Deezer Year: the story's cards with their values, CTA and sound; the language asked for
// (English where Deezer mixes languages); ErrNoRecap without a story. The Deezer links the story
// opens read back as items.
func TestYearRecapAndLinks(t *testing.T) {
	story := `{"data":{"me":{"id":"7","personalStats":{"campaignTitle":"mdy","cards":[
		{"id":"mdy26-intro","audioTrackId":"11","meta":[{"type":"available","value":["true"]},{"type":"texts","value":["Hello","2026"]}],"template":{}},
		{"id":"top-track","audioTrackId":"12","meta":[{"type":"cover","value":["https://e-cdns-images.dzcdn.net/x.jpg"]},{"type":"title","value":["Song"]}],
		 "template":{"cta":{"type":"SHARE","link":"","label":"Share","sharingAssets":{"system":{"message":"My song #mydeezeryear","socialLink":{"link":"https://www.deezer.com/track/12"}}}}}}]}}}}`
	f := &pipeFake{ttl: time.Hour, reply: func(_ string, vars map[string]any) string {
		if vars["campaign"] != RecapCampaign {
			return `{"data":{"me":{"id":"7","personalStats":null}}}`
		}
		return story
	}}
	c := f.client()
	cards, err := c.YearRecap("de-DE")
	if err != nil || len(cards) != 2 {
		t.Fatalf("YearRecap = %d cards, %v", len(cards), err)
	}
	if got := cards[0].Get("texts"); len(got) != 2 || cards[0].Sound != "11" || cards[0].Has("cover") {
		t.Fatalf("card 0 = %+v", cards[0])
	}
	if a := cards[1].CTA; a.Type != "SHARE" || a.Message != "My song #mydeezeryear" || a.ShareLink != "https://www.deezer.com/track/12" {
		t.Fatalf("card 1 CTA = %+v", a)
	}
	for lang, want := range map[string]string{"he": "en", "zh-Hans": "en", "sq_AL": "en", "hi": "en", "fr": "fr", "": ""} {
		f.langs = nil
		_, _ = c.YearRecap(lang)
		if len(f.langs) != 1 || f.langs[0] != want {
			t.Errorf("YearRecap(%q) asked in %v, want %q", lang, f.langs, want)
		}
	}
	// Every other Pipe request asks in the app's language.
	SetLanguage("de")
	t.Cleanup(func() { SetLanguage("") })
	f.langs = nil
	_ = c.pipe("Me", `query Me { me { id } }`, nil, nil)
	if len(f.langs) != 1 || f.langs[0] != "de" {
		t.Errorf("pipe asked in %v, want de", f.langs)
	}
	story = `{"data":{"me":{"id":"7","personalStats":null}}}`
	if _, err := c.YearRecap("en"); !errors.Is(err, ErrNoRecap) {
		t.Fatalf("no story: %v, want ErrNoRecap", err)
	}
	story = `{"data":{"me":{"id":"7","personalStats":{"campaignTitle":"mdy","cards":[]}}}}`
	if _, err := c.YearRecap("en"); !errors.Is(err, ErrNoRecap) {
		t.Fatalf("no cards: %v, want ErrNoRecap", err)
	}
	for link, want := range map[string]string{
		"deezer://www.deezer.com/track/3412534581":    "track:3412534581",
		"https://www.deezer.com/fr/album/12":          "album:12",
		"https://www.deezer.com/pt-br/show/5":         "podcast:5",
		"https://www.deezer.com/livestream/9":         "live:9",
		"https://www.deezer.com/fr/channels/explore":  "channel:channels/explore",
		"https://www.deezer.com/channels/module/8b51": "channel:channels/module/8b51",
		"https://www.deezer.com/story/mdy":            "story:mdy",
		"https://example.com/track/1":                 ":",
		ShareURL("playlist", "77"):                    "playlist:77",
	} {
		if k, id := ParseLink(link); k+":"+id != want {
			t.Errorf("ParseLink(%q) = %s:%s, want %s", link, k, id, want)
		}
	}
}

// My Deezer Month: the month's stats and its playlist read from Pipe; a locked month is
// ErrNoRecap.
func TestMonthRecapStats(t *testing.T) {
	reply := `{"data":{"me":{"id":"7","usageStats":{"month":{"nbStreams":400,"listenedMinutes":1200,"globalAverageListenedMinutes":900,"listenedMinutesPreviousMonth":0,
		"nbStreamedArtists":40,"nbStreamedTracks":120,"nbDiscoveredTracks":70,
		"mostStreamedTracks":[{"track":{"id":"1","title":"One","duration":200,"contributors":{"edges":[{"node":{"id":"5","name":"Ann"}}]},"album":{"id":"9","displayTitle":"A","cover":{"urls":["https://c/1.jpg"]}}},"nbStreams":30}],
		"mostStreamedArtists":[{"artist":{"id":"5","name":"Ann","picture":{"urls":["https://p/5.jpg"]}},"listenedMinutes":90}],
		"mostStreamedGenres":[{"genre":"Pop","listenedMinutes":300,"artists":[{"id":"5","name":"Ann"}]}],
		"mostStreamedGenresEvolution":null,"mostStreamedPeriods":[{"period":"evening"}],
		"mostStreamedMoods":[{"mood":"chill","title":"Chill","listenedMinutes":100,"totalPercentage":40.5,"topTracks":[],"oppositeMood":{"mood":"party","title":"Party","listenedMinutes":10,"totalPercentage":4,"topTracks":[]}}],
		"discoveredArtists":null,"fandom":[{"artist":{"id":"5","name":"Ann"},"totalFans":1000,"rankInFanbase":12}],
		"featuredTracks":[{"track":{"id":"1","title":"One"},"tags":["DISCOVERED"]}],"womenListening":null}}},
		"smartTracklist":{"id":"monthly-top-202611","title":"Top","subTitle":"November","cover":{"urls":["https://s.jpg"]},"tracks":{"edges":[{"node":{"id":"1","title":"One"}}]}}}}`
	f := &pipeFake{ttl: time.Hour, reply: func(_ string, vars map[string]any) string {
		if vars["smartTracklistId"] != "monthly-top-202611" {
			return `{"data":{"me":{"id":"7","usageStats":{"month":null}},"smartTracklist":null}}`
		}
		return reply
	}}
	c := f.client()
	s, err := c.MonthRecapStats(2026, 11)
	if err != nil {
		t.Fatal(err)
	}
	if s.Minutes != 1200 || s.MinutesPrev != 0 || len(s.TopTracks) != 1 || s.TopTracks[0].Track.ArtistLine() != "Ann" || s.TopTracks[0].Track.ArtworkURL != "https://c/1.jpg" ||
		s.TopTracks[0].Plays != 30 || s.TopArtists[0].Artist.Picture != "https://p/5.jpg" || s.Genres[0].Artists[0].Name != "Ann" || s.Evolution != nil ||
		s.Periods[0] != "evening" || s.Moods[0].Mood != "chill" || s.Opposite == nil || s.Opposite.Mood != "party" || s.Discovered != nil ||
		s.Fandom[0].Rank != 12 || !s.Featured[0].New || s.Women != nil || s.Playlist == nil || len(s.Playlist.Tracks) != 1 {
		t.Fatalf("stats = %+v", s)
	}
	if _, err := c.MonthRecapStats(2026, 12); !errors.Is(err, ErrNoRecap) {
		t.Fatalf("locked month: %v, want ErrNoRecap", err)
	}
}

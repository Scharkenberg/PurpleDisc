package deezer

// My Deezer Year and My Deezer Month as Pipe data (measured 2026-12-07): the year is the
// story's cards (personalStats, campaign "mdy"), each a list of keyed values; the month is
// usageStats.month with its smart tracklist beside it. No web page is needed for either.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

// RecapCampaign is the story campaign of My Deezer Year, as Deezer's app names it.
const RecapCampaign = "mdy"

// ErrNoRecap says that Deezer has no recap for this account right now (outside the season, too
// little listening, or a month not yet unlocked).
var ErrNoRecap = errors.New("no recap")

var language atomic.Pointer[string]

// SetLanguage sets the language Pipe requests ask for (Accept-Language), as "de" or "en-US";
// "" asks for none (Deezer's default, English).
func SetLanguage(lang string) { language.Store(&lang) }

// Language is the language set with SetLanguage.
func Language() string {
	if p := language.Load(); p != nil {
		return *p
	}
	return ""
}

// RecapMeta is one of a story card's values: its key and its strings.
type RecapMeta struct {
	Key   string   `json:"type"`
	Value []string `json:"value"`
}

// RecapCTA is a card's call to action: SHARE (a message and a link) or GET_STARTED (a link).
type RecapCTA struct {
	Type      string
	Link      string
	Label     string
	Message   string // SHARE: Deezer's ready message
	ShareLink string // SHARE: the link the message goes with
}

// RecapCard is one card of the year's story in story order: Sound is the track it plays
// ("" none).
type RecapCard struct {
	ID    string
	Sound string
	Meta  []RecapMeta
	CTA   RecapCTA
}

// Get is the card's value under key, nil when it has none.
func (c RecapCard) Get(key string) []string {
	for _, m := range c.Meta {
		if m.Key == key {
			return m.Value
		}
	}
	return nil
}

// Has reports whether the card has a value under key.
func (c RecapCard) Has(key string) bool { return c.Get(key) != nil }

const yearQuery = `query Campaign($campaign: String!) { me { id personalStats(campaignTitle: $campaign) { campaignTitle cards { id audioTrackId meta { type value } template { ... on Story { cta { type link label sharingAssets { system { message socialLink { link } } } } } } } } } }`

// yearLanguage is the language the year's story is asked in: Deezer translates it fully in a
// few languages and mixes English into the others (he, sq, hi, zh measured), so those get English.
func yearLanguage(lang string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(lang, "_", "-")), "-")
	switch base {
	case "he", "iw", "sq", "hi", "zh":
		return "en"
	}
	return lang
}

// YearRecap is the year's story cards, every card as Deezer sends it (the engine drops the
// unavailable ones), or ErrNoRecap. lang is the app's language.
func (c *Client) YearRecap(lang string) ([]RecapCard, error) {
	var r struct {
		Me struct {
			PersonalStats *struct {
				Cards []struct {
					ID           string      `json:"id"`
					AudioTrackID string      `json:"audioTrackId"`
					Meta         []RecapMeta `json:"meta"`
					Template     struct {
						CTA *struct {
							Type          string `json:"type"`
							Link          string `json:"link"`
							Label         string `json:"label"`
							SharingAssets *struct {
								System *struct {
									Message    string `json:"message"`
									SocialLink *struct {
										Link string `json:"link"`
									} `json:"socialLink"`
								} `json:"system"`
							} `json:"sharingAssets"`
						} `json:"cta"`
					} `json:"template"`
				} `json:"cards"`
			} `json:"personalStats"`
		} `json:"me"`
	}
	if err := c.pipeDo("Campaign", yearQuery, map[string]any{"campaign": RecapCampaign}, &r, true, yearLanguage(lang)); err != nil {
		return nil, err
	}
	ps := r.Me.PersonalStats
	if ps == nil || len(ps.Cards) == 0 {
		return nil, ErrNoRecap
	}
	out := make([]RecapCard, 0, len(ps.Cards))
	for _, x := range ps.Cards {
		card := RecapCard{ID: x.ID, Sound: x.AudioTrackID, Meta: x.Meta}
		if a := x.Template.CTA; a != nil {
			card.CTA = RecapCTA{Type: a.Type, Link: a.Link, Label: a.Label}
			if s := a.SharingAssets; s != nil && s.System != nil {
				card.CTA.Message = s.System.Message
				if s.System.SocialLink != nil {
					card.CTA.ShareLink = s.System.SocialLink.Link
				}
			}
		}
		out = append(out, card)
	}
	return out, nil
}

// RecapArtist is an artist in a month's stats.
type RecapArtist struct {
	ID, Name, Picture string
}

// RecapTrackCount is a track with a count (plays) in a month's stats.
type RecapTrackCount struct {
	Track Track
	Plays int
}

// RecapArtistMinutes is an artist with minutes listened.
type RecapArtistMinutes struct {
	Artist  RecapArtist
	Minutes int
}

// RecapGenre is a genre (Deezer's name) with minutes and its artists.
type RecapGenre struct {
	Genre   string
	Minutes int
	Artists []RecapArtist
	Months  []RecapGenreMonth // the evolution's breakdown, oldest first
}

// RecapGenreMonth is a genre's minutes in one month.
type RecapGenreMonth struct {
	Year, Month, Minutes int
}

// RecapMood is a mood of the month: Mood is Deezer's value (chill, focus, ...), Title its name.
type RecapMood struct {
	Mood, Title string
	Minutes     int
	Percent     float64
	Top         []RecapTrackCount
}

// RecapDiscovered is an artist first played this month.
type RecapDiscovered struct {
	Artist  RecapArtist
	Minutes int
	Date    string // YYYY-MM-DD
}

// RecapFandom is the account's place among an artist's fans.
type RecapFandom struct {
	Artist          RecapArtist
	TotalFans, Rank int
}

// RecapFeatured is a featured track: New when Deezer tags it DISCOVERED.
type RecapFeatured struct {
	Track Track
	New   bool
}

// RecapWomen is the women-artists share of the month.
type RecapWomen struct {
	Streams, WomenStreams, Artists, WomenArtists int
	AvgStreams, AvgWomenStreams                  int
	AvgArtists, AvgWomenArtists                  int
	Top                                          []RecapArtist
}

// RecapPlaylist is the month's top-tracks playlist (a smart tracklist).
type RecapPlaylist struct {
	ID, Title, Subtitle, Cover string
	Tracks                     []Track
}

// MonthStats is one month of My Deezer Month. A count Deezer leaves out reads 0.
type MonthStats struct {
	Year, Month                                         int
	Streams                                             int
	Minutes, MinutesPrev, AverageMinutes                int
	Artists, ArtistsPrev, Tracks, TracksPrev, NewTracks int
	TopTracks                                           []RecapTrackCount
	TopArtists                                          []RecapArtistMinutes
	Genres                                              []RecapGenre
	Evolution                                           []RecapGenre
	Periods                                             []string // most listened first
	Moods                                               []RecapMood
	Opposite                                            *RecapMood // the top mood's opposite
	Discovered                                          []RecapDiscovered
	Fandom                                              []RecapFandom
	Featured                                            []RecapFeatured
	Women                                               *RecapWomen
	Playlist                                            *RecapPlaylist
}

// The Pipe shapes the month is read with.
const (
	recapArtistFields = `id name picture { ` + pictureField + ` }`
	recapTrackFields  = `id title duration contributors { edges { node { ... on Artist { id name } } } } album { id displayTitle cover { ` + pictureField + ` } }`
)

type pipeRecapArtist struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Picture *pipePicture `json:"picture"`
}

func (a *pipeRecapArtist) artist() RecapArtist {
	if a == nil {
		return RecapArtist{}
	}
	return RecapArtist{ID: a.ID, Name: a.Name, Picture: a.Picture.url()}
}

func artists(in []*pipeRecapArtist) []RecapArtist {
	out := make([]RecapArtist, 0, len(in))
	for _, a := range in {
		if a != nil {
			out = append(out, a.artist())
		}
	}
	return out
}

type pipeRecapTrack struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Duration     int64  `json:"duration"`
	Contributors struct {
		Edges []struct {
			Node struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"contributors"`
	Album *struct {
		ID           string       `json:"id"`
		DisplayTitle string       `json:"displayTitle"`
		Cover        *pipePicture `json:"cover"`
	} `json:"album"`
}

func (p *pipeRecapTrack) track() Track {
	if p == nil {
		return Track{}
	}
	t := Track{ID: p.ID, Name: p.Title, DurationMS: p.Duration * 1000}
	for _, e := range p.Contributors.Edges {
		if e.Node.Name != "" {
			t.Artists = append(t.Artists, Artist{ID: e.Node.ID, Name: e.Node.Name})
		}
	}
	if a := p.Album; a != nil {
		t.AlbumID, t.AlbumName, t.ArtworkURL = a.ID, a.DisplayTitle, a.Cover.url()
	}
	return t
}

type pipeTrackCount struct {
	Track     *pipeRecapTrack `json:"track"`
	NbStreams int             `json:"nbStreams"`
}

func trackCounts(in []*pipeTrackCount) []RecapTrackCount {
	var out []RecapTrackCount
	for _, x := range in {
		if x != nil && x.Track != nil {
			out = append(out, RecapTrackCount{Track: x.Track.track(), Plays: x.NbStreams})
		}
	}
	return out
}

type pipeMood struct {
	Mood            string            `json:"mood"`
	Title           string            `json:"title"`
	ListenedMinutes int               `json:"listenedMinutes"`
	TotalPercentage float64           `json:"totalPercentage"`
	TopTracks       []*pipeTrackCount `json:"topTracks"`
	OppositeMood    *pipeMood         `json:"oppositeMood"`
}

func (m *pipeMood) mood() RecapMood {
	return RecapMood{Mood: m.Mood, Title: m.Title, Minutes: m.ListenedMinutes, Percent: m.TotalPercentage, Top: trackCounts(m.TopTracks)}
}

func monthQuery() string {
	t, a := recapTrackFields, recapArtistFields
	mood := `mood title listenedMinutes totalPercentage topTracks(first: 3) { track { ` + t + ` } nbStreams }`
	return `query MonthlyUsageStats($month: Int!, $year: Int!, $smartTracklistId: String!) { me { id usageStats { month(month: $month, year: $year) {` +
		` year month nbStreams listenedMinutes globalAverageListenedMinutes listenedMinutesPreviousMonth` +
		` nbStreamedArtists nbStreamedArtistsPreviousMonth nbStreamedTracks nbStreamedTracksPreviousMonth nbDiscoveredTracks` +
		` mostStreamedTracks(first: 10) { track { ` + t + ` } nbStreams }` +
		` mostStreamedArtists(first: 10) { artist { ` + a + ` } listenedMinutes }` +
		` mostStreamedGenres(first: 5) { genre listenedMinutes artists { ` + a + ` } }` +
		` mostStreamedGenresEvolution(first: 5) { genre listenedMinutes monthlyBreakdown { year month listenedMinutes } }` +
		` mostStreamedPeriods(first: 1) { period }` +
		` mostStreamedMoods(first: 1) { ` + mood + ` oppositeMood { ` + mood + ` } }` +
		` discoveredArtists(first: 10) { artist { ` + a + ` } listenedMinutes discoveryDate }` +
		` fandom { artist { ` + a + ` } totalFans rankInFanbase }` +
		` featuredTracks(first: 6) { track { ` + t + ` } tags }` +
		` womenListening { nbStreams womenNbStreams nbArtistsListened nbWomenArtistsListened globalAverageNbStreams globalAverageWomenNbStreams globalAverageNbArtistsListened globalAverageNbWomenArtistsListened topWomenArtists { ` + a + ` } }` +
		` } } }` +
		` smartTracklist(smartTracklistId: $smartTracklistId) { id title subTitle cover { ` + pictureField + ` } tracks(first: 50) { edges { node { ` + t + ` } } } } }`
}

// MonthRecapStats is one month's stats, ErrNoRecap for a month Deezer has not unlocked.
func (c *Client) MonthRecapStats(year, month int) (*MonthStats, error) {
	type num = int
	var r struct {
		Me struct {
			UsageStats struct {
				Month *struct {
					NbStreams                      num               `json:"nbStreams"`
					ListenedMinutes                num               `json:"listenedMinutes"`
					GlobalAverageListenedMinutes   num               `json:"globalAverageListenedMinutes"`
					ListenedMinutesPreviousMonth   num               `json:"listenedMinutesPreviousMonth"`
					NbStreamedArtists              num               `json:"nbStreamedArtists"`
					NbStreamedArtistsPreviousMonth num               `json:"nbStreamedArtistsPreviousMonth"`
					NbStreamedTracks               num               `json:"nbStreamedTracks"`
					NbStreamedTracksPreviousMonth  num               `json:"nbStreamedTracksPreviousMonth"`
					NbDiscoveredTracks             num               `json:"nbDiscoveredTracks"`
					MostStreamedTracks             []*pipeTrackCount `json:"mostStreamedTracks"`
					MostStreamedArtists            []*struct {
						Artist          *pipeRecapArtist `json:"artist"`
						ListenedMinutes int              `json:"listenedMinutes"`
					} `json:"mostStreamedArtists"`
					MostStreamedGenres []*struct {
						Genre           string             `json:"genre"`
						ListenedMinutes int                `json:"listenedMinutes"`
						Artists         []*pipeRecapArtist `json:"artists"`
					} `json:"mostStreamedGenres"`
					MostStreamedGenresEvolution []*struct {
						Genre            string `json:"genre"`
						ListenedMinutes  int    `json:"listenedMinutes"`
						MonthlyBreakdown []struct {
							Year            int `json:"year"`
							Month           int `json:"month"`
							ListenedMinutes int `json:"listenedMinutes"`
						} `json:"monthlyBreakdown"`
					} `json:"mostStreamedGenresEvolution"`
					MostStreamedPeriods []*struct {
						Period string `json:"period"`
					} `json:"mostStreamedPeriods"`
					MostStreamedMoods []*pipeMood `json:"mostStreamedMoods"`
					DiscoveredArtists []*struct {
						Artist          *pipeRecapArtist `json:"artist"`
						ListenedMinutes int              `json:"listenedMinutes"`
						DiscoveryDate   string           `json:"discoveryDate"`
					} `json:"discoveredArtists"`
					Fandom []*struct {
						Artist        *pipeRecapArtist `json:"artist"`
						TotalFans     int              `json:"totalFans"`
						RankInFanbase int              `json:"rankInFanbase"`
					} `json:"fandom"`
					FeaturedTracks []*struct {
						Track *pipeRecapTrack `json:"track"`
						Tags  []string        `json:"tags"`
					} `json:"featuredTracks"`
					WomenListening *struct {
						NbStreams                           int                `json:"nbStreams"`
						WomenNbStreams                      int                `json:"womenNbStreams"`
						NbArtistsListened                   int                `json:"nbArtistsListened"`
						NbWomenArtistsListened              int                `json:"nbWomenArtistsListened"`
						GlobalAverageNbStreams              int                `json:"globalAverageNbStreams"`
						GlobalAverageWomenNbStreams         int                `json:"globalAverageWomenNbStreams"`
						GlobalAverageNbArtistsListened      int                `json:"globalAverageNbArtistsListened"`
						GlobalAverageNbWomenArtistsListened int                `json:"globalAverageNbWomenArtistsListened"`
						TopWomenArtists                     []*pipeRecapArtist `json:"topWomenArtists"`
					} `json:"womenListening"`
				} `json:"month"`
			} `json:"usageStats"`
		} `json:"me"`
		SmartTracklist *pipeSmartTracklist `json:"smartTracklist"`
	}
	vars := map[string]any{"month": month, "year": year, "smartTracklistId": fmt.Sprintf("monthly-top-%04d%02d", year, month)}
	if err := c.pipePartial("MonthlyUsageStats", monthQuery(), vars, &r); err != nil {
		return nil, err
	}
	m := r.Me.UsageStats.Month
	if m == nil {
		return nil, ErrNoRecap
	}
	s := &MonthStats{Year: year, Month: month, Streams: m.NbStreams, Minutes: m.ListenedMinutes, MinutesPrev: m.ListenedMinutesPreviousMonth,
		AverageMinutes: m.GlobalAverageListenedMinutes, Artists: m.NbStreamedArtists, ArtistsPrev: m.NbStreamedArtistsPreviousMonth,
		Tracks: m.NbStreamedTracks, TracksPrev: m.NbStreamedTracksPreviousMonth, NewTracks: m.NbDiscoveredTracks,
		TopTracks: trackCounts(m.MostStreamedTracks)}
	for _, x := range m.MostStreamedArtists {
		if x != nil && x.Artist != nil {
			s.TopArtists = append(s.TopArtists, RecapArtistMinutes{Artist: x.Artist.artist(), Minutes: x.ListenedMinutes})
		}
	}
	for _, x := range m.MostStreamedGenres {
		if x != nil && x.Genre != "" {
			s.Genres = append(s.Genres, RecapGenre{Genre: x.Genre, Minutes: x.ListenedMinutes, Artists: artists(x.Artists)})
		}
	}
	for _, x := range m.MostStreamedGenresEvolution {
		if x == nil || x.Genre == "" {
			continue
		}
		g := RecapGenre{Genre: x.Genre, Minutes: x.ListenedMinutes}
		for _, b := range x.MonthlyBreakdown {
			g.Months = append(g.Months, RecapGenreMonth{Year: b.Year, Month: b.Month, Minutes: b.ListenedMinutes})
		}
		s.Evolution = append(s.Evolution, g)
	}
	for _, x := range m.MostStreamedPeriods {
		if x != nil && x.Period != "" {
			s.Periods = append(s.Periods, x.Period)
		}
	}
	for _, x := range m.MostStreamedMoods {
		if x == nil {
			continue
		}
		s.Moods = append(s.Moods, x.mood())
		if s.Opposite == nil && x.OppositeMood != nil {
			o := x.OppositeMood.mood()
			s.Opposite = &o
		}
	}
	for _, x := range m.DiscoveredArtists {
		if x != nil && x.Artist != nil {
			s.Discovered = append(s.Discovered, RecapDiscovered{Artist: x.Artist.artist(), Minutes: x.ListenedMinutes, Date: x.DiscoveryDate})
		}
	}
	for _, x := range m.Fandom {
		if x != nil && x.Artist != nil {
			s.Fandom = append(s.Fandom, RecapFandom{Artist: x.Artist.artist(), TotalFans: x.TotalFans, Rank: x.RankInFanbase})
		}
	}
	for _, x := range m.FeaturedTracks {
		if x != nil && x.Track != nil {
			s.Featured = append(s.Featured, RecapFeatured{Track: x.Track.track(), New: slices.Contains(x.Tags, "DISCOVERED")})
		}
	}
	if w := m.WomenListening; w != nil {
		s.Women = &RecapWomen{Streams: w.NbStreams, WomenStreams: w.WomenNbStreams, Artists: w.NbArtistsListened, WomenArtists: w.NbWomenArtistsListened,
			AvgStreams: w.GlobalAverageNbStreams, AvgWomenStreams: w.GlobalAverageWomenNbStreams,
			AvgArtists: w.GlobalAverageNbArtistsListened, AvgWomenArtists: w.GlobalAverageNbWomenArtistsListened, Top: artists(w.TopWomenArtists)}
	}
	if p := r.SmartTracklist; p != nil && p.ID != "" {
		pl := &RecapPlaylist{ID: p.ID, Title: p.Title, Subtitle: p.SubTitle, Cover: p.Cover.url()}
		for _, e := range p.Tracks.Edges {
			if e.Node != nil {
				pl.Tracks = append(pl.Tracks, e.Node.track())
			}
		}
		s.Playlist = pl
	}
	return s, nil
}

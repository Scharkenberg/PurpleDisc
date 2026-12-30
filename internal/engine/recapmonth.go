package engine

// My Deezer Month as one page of sections, made here from the month's stats with the engine's own
// sentences (internal/i18n), so no host holds a string for them. Every section whose data is there
// shows, in a fixed order; the rules are the ones Deezer's page uses (a previous month of 0 is no
// previous month, minutes above 9,999 read as hours, explorer from 50 % new tracks, the women share
// from 30 % coverage).

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// MonthPage is one month of My Deezer Month for a host.
type MonthPage struct {
	Year     int     `json:"year"`
	Month    int     `json:"month"`
	Sections []Slide `json:"sections,omitempty"` // left out when none: never null on the wire
	Web      string  `json:"web"`
}

// RecapMonth is a month's page, deezer.ErrNoRecap for a month Deezer has not unlocked. Opening it
// marks the month seen, as Deezer's app does.
func RecapMonth(year, month int) (*MonthPage, error) {
	c, err := Online()
	if err != nil {
		return nil, err
	}
	s, err := c.MonthRecapStats(year, month)
	if err != nil {
		return nil, err
	}
	go func() { _ = c.MarkMonthRecapSeen(year, month) }()
	return &MonthPage{Year: year, Month: month, Sections: monthSections(s), Web: RecapWeb}, nil
}

// RecapMonthJSON is RecapMonth as JSON, or {error, kind}.
func RecapMonthJSON(year, month int) []byte {
	p, err := RecapMonth(year, month)
	return ReplyJSON(p, err)
}

// The moods Deezer names by value; another value keeps Deezer's own title.
var moodNames = map[string]string{"chill": "Chill", "focus": "Focus", "melancholy": "Sad", "happy": "Happy", "motivation": "Motivation", "party": "Party", "you_and_me": "Love"}

// The periods of the day Deezer names by value.
var periodTexts = map[string]string{
	"earlyMorning": "Mostly in the early morning", "morning": "Mostly in the morning", "lunchBreak": "Mostly at lunchtime",
	"afternoon": "Mostly in the afternoon", "evening": "Mostly in the evening", "night": "Mostly at night", "lateNight": "Mostly late at night",
}

// listenTime is minutes as "{n} minutes", or "{h} hours" from hoursFrom minutes on.
func listenTime(minutes, hoursFrom int) string {
	if minutes >= hoursFrom {
		h := int(math.Round(float64(minutes) / 60))
		return i18n.Tn("%d hour", "%d hours", h)
	}
	return i18n.Tn("%d minute", "%d minutes", minutes)
}

// compare is this month against the previous one (prev above 0) or else the average listener
// (avg above 0, minutes only); "" when there is nothing to compare with.
func compareMinutes(cur, prev, avg int, monthName string) string {
	switch {
	case prev > 0:
		return compareText(cur-prev, "%d minute more than in %s", "%d minutes more than in %s", "%d minute less than in %s", "%d minutes less than in %s", "The same as in %s", monthName)
	case avg > 0:
		return compareText(cur-avg, "%d minute more than the average listener", "%d minutes more than the average listener", "%d minute less than the average listener", "%d minutes less than the average listener", "The same as the average listener", "")
	}
	return ""
}

func compareCount(cur, prev int, monthName string) string {
	if prev <= 0 {
		return ""
	}
	return compareText(cur-prev, "%d more than in %s", "%d more than in %s", "%d fewer than in %s", "%d fewer than in %s", "The same as in %s", monthName)
}

func compareText(d int, more1, more, less1, less, same, monthName string) string {
	args := []any{}
	if monthName != "" {
		args = append(args, monthName)
	}
	switch {
	case d > 0:
		return i18n.Tn(more1, more, d, args...)
	case d < 0:
		return i18n.Tn(less1, less, -d, args...)
	}
	return fmt.Sprintf(i18n.T(same), args...)
}

func artistRow(a deezer.RecapArtist, value string) SlideRow {
	return SlideRow{Picture: a.Picture, Round: true, Title: a.Name, Value: value, Kind: "artist", ID: a.ID}
}

func trackRow(t deezer.Track, value string) SlideRow {
	bt := bridge.FromTrack(t)
	return SlideRow{Picture: t.ArtworkURL, Title: t.Name, Subtitle: t.ArtistLine(), Value: value, Kind: "track", ID: t.ID, Track: &bt}
}

func percent(part, whole int) int {
	if whole <= 0 {
		return 0
	}
	return int(math.Round(float64(part) * 100 / float64(whole)))
}

// monthSections are the month's sections in their fixed order, each only when its data is there.
func monthSections(s *deezer.MonthStats) []Slide {
	name := MonthName(s.Month)
	prevName := MonthName(s.Month - 1)
	var out []Slide

	// Header: the month and year over the top artists' pictures and top tracks' covers.
	head := Slide{Layout: LayoutMosaic, Title: fmt.Sprintf("%s %d", name, s.Year)}
	for i := 0; i < 4; i++ {
		if i < len(s.TopArtists) && s.TopArtists[i].Artist.Picture != "" {
			head.Pictures = append(head.Pictures, s.TopArtists[i].Artist.Picture)
		}
		if i < len(s.TopTracks) && s.TopTracks[i].Track.ArtworkURL != "" {
			head.Pictures = append(head.Pictures, s.TopTracks[i].Track.ArtworkURL)
		}
	}
	if len(head.Pictures) == 0 {
		head.Layout = LayoutText
		head.Lines = []string{head.Title}
		head.Title = ""
	}
	out = append(out, head)

	// Listening time, with a bar for this month and one for what it is compared with.
	if s.Minutes > 0 {
		sec := Slide{Layout: LayoutFigures, Heading: i18n.T("Listening time"), Title: listenTime(s.Minutes, 10000)}
		other, otherLabel := s.MinutesPrev, prevName
		if other <= 0 {
			other, otherLabel = s.AverageMinutes, i18n.T("Average listener")
		}
		sec.Subtitle = compareMinutes(s.Minutes, s.MinutesPrev, s.AverageMinutes, prevName)
		if other > 0 {
			top := float64(max(s.Minutes, other))
			sec.Rows = []SlideRow{
				{Title: name, Value: listenTime(s.Minutes, 10000), Fraction: float64(s.Minutes) / top},
				{Title: otherLabel, Value: listenTime(other, 10000), Fraction: float64(other) / top},
			}
		}
		out = append(out, sec)
	}

	// Top artists and top tracks, with their counts against the previous month.
	if len(s.TopArtists) > 0 {
		sec := Slide{Layout: LayoutList, Heading: i18n.T("Top artists"), Subtitle: compareCount(s.Artists, s.ArtistsPrev, prevName)}
		if s.Artists > 0 {
			sec.Title = i18n.Tn("%d artist", "%d artists", s.Artists)
		}
		for i, a := range s.TopArtists {
			r := artistRow(a.Artist, listenTime(a.Minutes, 60))
			r.Rank = i + 1
			sec.Rows = append(sec.Rows, r)
		}
		out = append(out, sec)
	}
	if len(s.TopTracks) > 0 {
		sec := Slide{Layout: LayoutList, Heading: i18n.T("Top tracks"), Subtitle: compareCount(s.Tracks, s.TracksPrev, prevName)}
		if s.Tracks > 0 {
			sec.Title = i18n.Tn("%d track", "%d tracks", s.Tracks)
		}
		for i, t := range s.TopTracks {
			r := trackRow(t.Track, i18n.Tn("%d play", "%d plays", t.Plays))
			r.Rank = i + 1
			sec.Rows = append(sec.Rows, r)
		}
		out = append(out, sec)
	}

	// Top genres: Deezer's names, the time and the genre's artists.
	if len(s.Genres) > 0 {
		sec := Slide{Layout: LayoutList, Heading: i18n.T("Top genres")}
		for i, g := range s.Genres {
			names := make([]string, 0, len(g.Artists))
			for _, a := range g.Artists {
				names = append(names, a.Name)
			}
			r := SlideRow{Rank: i + 1, Title: g.Genre, Subtitle: strings.Join(names, ", "), Value: listenTime(g.Minutes, 60)}
			if len(g.Artists) > 0 {
				r.Picture, r.Round = g.Artists[0].Picture, true
			}
			sec.Rows = append(sec.Rows, r)
		}
		out = append(out, sec)
	}

	// New this month: the discovered artist with the most minutes.
	if len(s.Discovered) > 0 {
		best := s.Discovered[0]
		for _, d := range s.Discovered[1:] {
			if d.Minutes > best.Minutes {
				best = d
			}
		}
		sec := Slide{Layout: LayoutHero, Heading: i18n.T("New this month"), Picture: best.Artist.Picture, Round: true, Title: best.Artist.Name,
			Caption: listenTime(best.Minutes, 60)}
		if d, err := time.Parse("2006-01-02", best.Date); err == nil {
			sec.Subtitle = i18n.Tf("First played on %s", dayMonth(d.Day(), int(d.Month())))
		}
		sec.Rows = []SlideRow{artistRow(best.Artist, "")}
		out = append(out, sec)
	}

	// When you listen.
	for _, p := range s.Periods {
		if text, ok := periodTexts[p]; ok {
			out = append(out, Slide{Layout: LayoutText, Heading: i18n.T("When you listen"), Lines: []string{i18n.T(text)}})
			break
		}
	}

	// New or familiar: the larger share of the month's tracks, and the featured tracks marked.
	if s.Tracks > 0 {
		p := percent(s.NewTracks, s.Tracks)
		line := i18n.Tf("%d%% of your tracks were new to you", p)
		if p < 50 {
			line = i18n.Tf("%d%% of your tracks were ones you already knew", 100-p)
		}
		sec := Slide{Layout: LayoutList, Heading: i18n.T("New or familiar"), Title: line}
		for _, f := range s.Featured {
			mark := i18n.T("Known")
			if f.New {
				mark = i18n.T("New")
			}
			sec.Rows = append(sec.Rows, trackRow(f.Track, mark))
		}
		if len(sec.Rows) == 0 {
			sec.Layout, sec.Lines, sec.Title = LayoutText, []string{line}, ""
		}
		out = append(out, sec)
	}

	// Your place among fans.
	if len(s.Fandom) > 0 && s.Fandom[0].Artist.Name != "" && s.Fandom[0].Rank > 0 {
		f := s.Fandom[0]
		out = append(out, Slide{Layout: LayoutHero, Heading: i18n.T("Your place among fans"), Picture: f.Artist.Picture, Round: true,
			Title: fanTitle(f.Rank, f.TotalFans, f.Artist.Name), Rows: []SlideRow{artistRow(f.Artist, "")}})
	}

	// Genres over the year: each genre's minutes per month.
	if len(s.Evolution) > 0 {
		sec := Slide{Layout: LayoutFigures, Heading: i18n.T("Genres over the year")}
		for _, g := range s.Evolution {
			r := SlideRow{Title: g.Genre, Value: listenTime(g.Minutes, 60)}
			for _, m := range g.Months {
				r.Items = append(r.Items, shortMonth(m.Month)+" "+listenTime(m.Minutes, 60))
			}
			sec.Rows = append(sec.Rows, r)
		}
		out = append(out, sec)
	}

	// Women artists: streams when they cover 30 % of the month's streams, else artists when they
	// cover 30 % of them; nothing below.
	if w := s.Women; w != nil {
		var line, avg string
		switch {
		case s.Streams > 0 && percent(w.Streams, s.Streams) >= 30 && w.Streams > 0:
			line = i18n.Tf("%d%% of your streams were by women artists", percent(w.WomenStreams, w.Streams))
			avg = i18n.Tf("Average listener: %d%%", percent(w.AvgWomenStreams, w.AvgStreams))
		case s.Artists > 0 && percent(w.Artists, s.Artists) >= 30 && w.Artists > 0:
			line = i18n.Tf("%d%% of the artists you played were women", percent(w.WomenArtists, w.Artists))
			avg = i18n.Tf("Average listener: %d%%", percent(w.AvgWomenArtists, w.AvgArtists))
		}
		if line != "" {
			sec := Slide{Layout: LayoutList, Heading: i18n.T("Women artists"), Title: line, Subtitle: avg}
			for i, a := range w.Top {
				r := artistRow(a, "")
				r.Rank = i + 1
				sec.Rows = append(sec.Rows, r)
			}
			out = append(out, sec)
		}
	}

	// Moods: the top mood and its opposite, each with its top tracks.
	if len(s.Moods) > 0 && s.Opposite != nil {
		sec := Slide{Layout: LayoutFigures, Heading: i18n.T("Moods")}
		for _, m := range []deezer.RecapMood{s.Moods[0], *s.Opposite} {
			label := m.Title
			if n, ok := moodNames[m.Mood]; ok {
				label = i18n.T(n)
			}
			r := SlideRow{Title: i18n.Tf("%d%% %s", int(math.Round(m.Percent)), label)}
			for i, t := range m.Top {
				if i == 3 {
					break
				}
				r.Items = append(r.Items, t.Track.Name+" · "+i18n.Tn("%d play", "%d plays", t.Plays))
			}
			sec.Rows = append(sec.Rows, r)
		}
		out = append(out, sec)
	}

	// The month's playlist: Play queues its tracks.
	if p := s.Playlist; p != nil && len(p.Tracks) > 0 {
		out = append(out, Slide{Layout: LayoutHero, Heading: i18n.T("Playlist"), Picture: p.Cover,
			Title: i18n.Tf("Your top tracks of %s", name), Subtitle: p.Title, Tracks: bridge.FromTracks(p.Tracks)})
	}
	return out
}

// shortMonth is a month's name cut to three letters in a Latin or Cyrillic script, where that
// reads as its abbreviation; in Arabic, Hebrew, Hindi or Chinese it is the whole name.
func shortMonth(m int) string {
	r := []rune(MonthName(m))
	for _, c := range r {
		if c > 0x04FF {
			return string(r)
		}
	}
	if len(r) > 3 {
		r = r[:3]
	}
	return string(r)
}

// dayMonth is a day of a month in the language's order ("November 9", "9 novembre").
func dayMonth(day, month int) string { return i18n.Tf("%[1]d %[2]s", day, MonthName(month)) }

// fanTitle is the account's place among an artist's fans, the total only when Deezer gives it.
func fanTitle(rank, total int, artist string) string {
	if total <= 0 {
		return i18n.Tf("Fan #%d of %s", rank, artist)
	}
	return i18n.Tf("Fan #%d of %d of %s", rank, total, artist)
}

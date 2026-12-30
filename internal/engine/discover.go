package engine

// My Deezer Month, the notification center, Deezer's web features (music quizzes, the AI
// playlist) and the rest of deezer/discover.go, for every host.

import (
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// MonthRecaps is the last n months of My Deezer Month, newest first (one for the banner, twelve
// for the list).
func MonthRecaps(n int) ([]deezer.MonthRecap, error) {
	all, err := online(func(c *deezer.Client) ([]deezer.MonthRecap, error) { return c.MonthRecaps(n) })
	if err != nil {
		return nil, err
	}
	// Only the months Deezer unlocked: a month it has no recap for (too little listening, or the
	// month still running) never opens (its stats read null), so it is not shown.
	out := all[:0]
	for _, m := range all {
		if m.Available {
			out = append(out, m)
		}
	}
	return out, nil
}

// WebPage is one of Deezer's web features for a host (deezer.WebPage kinds); "" when Deezer
// offers none.
func WebPage(kind, id, platform, lang string, dark bool) string {
	u, err := online(func(c *deezer.Client) (string, error) { return c.WebPage(kind, id) })
	if err != nil {
		return ""
	}
	return webPage(u, platform, lang, dark)
}

// Notifications is the notification center, newest first, with whether each came after the
// last look (Unseen); NotificationsSeen marks them all looked at.
type Notifications struct {
	Items  []deezer.Notification `json:"items"`
	Unseen int                   `json:"unseen"`
}

// seenOf is uid's date in a playback.json NotificationsSeen field ("<uid>=<date>" by spaces).
func seenOf(field, uid string) string {
	for _, f := range strings.Fields(field) {
		if u, date, _ := strings.Cut(f, "="); u == uid {
			return date
		}
	}
	return ""
}

// newestRead is the newest notification of the last read, per account: what "" marks seen.
var newestRead struct {
	sync.Mutex
	uid, date string
}

// PeekedNotifications is an account's notification center read without a session.
type PeekedNotifications struct {
	User  string                `json:"user"`
	Items []deezer.Notification `json:"items"`
}

// PeekNotifications reads arl's notification center with a login of its own and nothing else:
// a background check in a process with no session starts no services, sockets or fetches.
func PeekNotifications(arl string) (PeekedNotifications, error) {
	deezer.SetWebRelease(config.LoadWebRelease())
	c := deezer.New(arl)
	if err := c.Login(); err != nil {
		return PeekedNotifications{}, err
	}
	items, err := c.Notifications(30)
	if err != nil {
		return PeekedNotifications{}, err
	}
	return PeekedNotifications{User: c.UserID(), Items: items}, nil
}

// ReadNotifications reads the notification center.
func ReadNotifications() (Notifications, error) {
	items, err := online(func(c *deezer.Client) ([]deezer.Notification, error) { return c.Notifications(30) })
	if err != nil {
		return Notifications{}, err
	}
	uid := UserID()
	pb, _ := config.LoadPlayback()
	seen := seenOf(pb.NotificationsSeen, uid)
	n := Notifications{Items: items}
	newest := ""
	for _, it := range items {
		if !it.Read && it.Date > seen { // RFC 3339 in one zone: ordered as text
			n.Unseen++
		}
		newest = max(newest, it.Date)
	}
	newestRead.Lock()
	newestRead.uid, newestRead.date = uid, newest
	newestRead.Unlock()
	return n, nil
}

// NotificationsSeen records that the notifications up to date were seen; "" is the newest of the
// last read, so a host need not find it. Read and written in one edit of playback.json.
func NotificationsSeen(date string) {
	uid := UserID()
	if date == "" {
		newestRead.Lock()
		if newestRead.uid == uid {
			date = newestRead.date
		}
		newestRead.Unlock()
	}
	if uid == "" || date == "" {
		return
	}
	savePlayback(func(pb *config.Playback) {
		if date <= seenOf(pb.NotificationsSeen, uid) {
			return
		}
		kept := []string{uid + "=" + date}
		for _, f := range strings.Fields(pb.NotificationsSeen) {
			if !strings.HasPrefix(f, uid+"=") {
				kept = append(kept, f)
			}
		}
		pb.NotificationsSeen = strings.Join(kept, " ")
	})
}

// NewReleases is the account's new releases, at most 30.
func NewReleases() ([]deezer.Album, error) {
	return online(func(c *deezer.Client) ([]deezer.Album, error) { return c.NewReleases(30) })
}

// AlbumVersions is an album's other versions.
func AlbumVersions(id string) ([]deezer.Album, error) {
	return online(func(c *deezer.Client) ([]deezer.Album, error) { return c.AlbumVersions(id) })
}

// ArtistAbout is an artist's biography and next concerts.
func ArtistAbout(id string) (deezer.ArtistAbout, error) {
	return online(func(c *deezer.Client) (deezer.ArtistAbout, error) { return c.ArtistAbout(id) })
}

// AIFilter reports whether AI-generated music is kept out of the recommendations.
func AIFilter() (bool, error) {
	return online(func(c *deezer.Client) (bool, error) { return c.AIFilter() })
}

// SetAIFilter turns the AI-content filter on or off.
func SetAIFilter(on bool) error {
	return doOnline(func(c *deezer.Client) error { return c.SetAIFilter(on) })
}

// TrackProblem is one problem a track report names: Deezer's code and the sentence Deezer's app
// shows for it.
type TrackProblem struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

var trackProblems = [][2]string{
	{"WRONG_ARTIST", "This track wasn't recorded by the artist shown."},
	{"AUDIO", "There's an audio problem."},
	{"EXPLICIT_CONTENT", "Undesirable content."},
	{"MISSING_LYRICS", "The lyrics are missing."},
	{"OTHER", "Other"},
}

// TrackProblems are the problems a track report names, as Deezer's app offers them, in the
// language of locale ("" the engine's own).
func TrackProblems(locale string) []TrackProblem {
	out := make([]TrackProblem, len(trackProblems))
	for i, p := range trackProblems {
		label := i18n.T(p[1])
		if locale != "" {
			label = i18n.TIn(locale, p[1])
		}
		out[i] = TrackProblem{Code: p[0], Label: label}
	}
	return out
}

var monthNames = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// MonthName is month m (1 to 12) in the engine's language, for the Go hosts.
func MonthName(m int) string { return i18n.T(monthNames[(m+11)%12]) }

// eqPresetLabels name audio.EQPresetNames for the menus, translated.
var eqPresetLabels = map[string]string{"flat": "Flat", "bass-boost": "Bass boost", "bass-reducer": "Bass reducer",
	"treble-boost": "Treble boost", "vocal": "Vocal", "rock": "Rock", "pop": "Pop", "jazz": "Jazz",
	"classical": "Classical", "electronic": "Electronic"}

// EQPresetLabel is an equalizer preset's name in the engine's language ("custom" too).
func EQPresetLabel(name string) string {
	if l, ok := eqPresetLabels[name]; ok {
		return i18n.T(l)
	}
	if name == "custom" {
		return i18n.T("Custom")
	}
	return name
}

// DateText is t's date in the engine's language ("Dec 10, 2026", "10. Dezember 2026").
func DateText(t time.Time) string {
	return i18n.Tf("%[1]s %[2]d, %[3]d", MonthName(int(t.Month())), t.Day(), t.Year())
}

// LikedOn says when a track was liked or added ("Liked on 3 March 2024"), from its AddedAt
// (unix s) in the engine's language; "" when the list does not say.
func LikedOn(at int64) string {
	if at <= 0 {
		return ""
	}
	t := time.Unix(at, 0).Local()
	return i18n.Tf("Liked on %s", i18n.Tf("%[1]d %[2]s %[3]d", t.Day(), MonthName(int(t.Month())), t.Year()))
}

// ReportTrack reports a problem with a track (a code of TrackProblems).
func ReportTrack(id, problem string) error {
	return doOnline(func(c *deezer.Client) error { return c.ReportTrack(id, problem) })
}

// FlowTuning is the genres one Flow draws from.
func FlowTuning(flow string) ([]deezer.FlowCluster, error) {
	return online(func(c *deezer.Client) ([]deezer.FlowCluster, error) { return c.FlowTuning(flow) })
}

// SetFlowTuning turns genres of a Flow on or off; reset gives it Deezer's own genres back.
func SetFlowTuning(flow string, set map[string]bool, reset bool) error {
	return doOnline(func(c *deezer.Client) error {
		if reset {
			return c.ResetFlowTuning(flow)
		}
		return c.SetFlowTuning(flow, set)
	})
}

// Groups is the account's Music Together groups.
func Groups() ([]deezer.Group, error) {
	return online(func(c *deezer.Client) ([]deezer.Group, error) { return c.Groups() })
}

// CreateGroup makes a Music Together group ("" for a name Deezer makes up).
func CreateGroup(name string) (deezer.Group, error) {
	return online(func(c *deezer.Client) (deezer.Group, error) { return c.CreateGroup(name) })
}

// GroupChange joins ("join": id or its link), leaves ("leave") or asks a new mix for ("refresh") a group.
func GroupChange(action, group string) error {
	return doOnline(func(c *deezer.Client) error {
		switch action {
		case "join":
			if id := deezer.GroupFromLink(group); id != "" {
				group = id
			}
			return c.JoinGroup(group)
		case "leave":
			return c.LeaveGroup(group)
		}
		return c.RefreshGroupMix(group)
	})
}

// GroupMix is a group's mix, empty until Deezer made it.
func GroupMix(id string) ([]deezer.Track, error) {
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.GroupMix(id) })
}

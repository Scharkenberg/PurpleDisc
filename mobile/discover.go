package pdmobile

import (
	"encoding/json"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// MonthRecapsJSON is My Deezer Month's last n months (1 for a banner, 12 for the list):
// [{year, month, available, seen, message?, picture?}], newest first.
func MonthRecapsJSON(n int) string { return jstr(engine.MonthRecaps(n)) }

// MonthBannerClosed reports whether the banner of a month (1-12) was closed; DismissMonthBanner
// closes it for the account, kept across runs.
func MonthBannerClosed(year, month int) bool { return engine.MonthBannerClosed(year, month) }
func DismissMonthBanner(year, month int)     { engine.DismissMonthBanner(year, month) }

// WebPage is Deezer's page for kind "quiz" (id: a playlist, or "" for the quizzes) or
// "aiplaylist", for the app's bridge; "" when none.
func WebPage(kind, id, platform, lang string, dark bool) string {
	return engine.WebPage(kind, id, platform, lang, dark)
}

// NotificationsJSON is the notification center: {items: [{id, title, subtitle?, footer?,
// picture?, kind?, itemId?, date, read}], unseen}.
func NotificationsJSON() string { return jstr(engine.ReadNotifications()) }

// PeekNotificationsJSON reads arl's notification center without signing the engine in, for a
// background check: {user, items: [as NotificationsJSON]}.
func PeekNotificationsJSON(arl string) string { return jstr(engine.PeekNotifications(arl)) }

// NotificationsSeen records that the notifications up to date were seen ("" the newest of the
// last read).
func NotificationsSeen(date string) { engine.NotificationsSeen(date) }

// NewReleasesJSON is the account's new releases, as LibraryJSON("album").
func NewReleasesJSON() string {
	as, err := engine.NewReleases()
	return jstr(bridge.Library("album", as, nil, nil, err))
}

// AlbumVersionsJSON is an album's other versions, as LibraryJSON("album").
func AlbumVersionsJSON(id string) string {
	as, err := engine.AlbumVersions(id)
	return jstr(bridge.Library("album", as, nil, nil, err))
}

// ArtistAboutJSON is {bio?, concerts: [{id, name, date, venue?, city?, country?}]}.
func ArtistAboutJSON(id string) string { return jstr(engine.ArtistAbout(id)) }

// AIFilter is 1 when AI-generated music is kept out of recommendations, 0 when not, -1 unknown.
func AIFilter() int {
	on, err := engine.AIFilter()
	switch {
	case err != nil:
		return -1
	case on:
		return 1
	}
	return 0
}

func SetAIFilter(on bool) bool { return ok(engine.SetAIFilter(on)) }

// ReportTrack reports a problem with a track: WRONG_ARTIST, AUDIO, EXPLICIT_CONTENT,
// MISSING_LYRICS or OTHER.
func ReportTrack(id, problem string) bool { return ok(engine.ReportTrack(id, problem)) }

// FlowTuningJSON is a Flow's genres: [{id, title, artists, on}].
func FlowTuningJSON(flow string) string { return jstr(engine.FlowTuning(flow)) }

// SetFlowTuning turns a Flow's genres on or off from {"<cluster id>": bool}; reset gives the
// Flow Deezer's own genres back.
func SetFlowTuning(flow, setJSON string, reset bool) bool {
	var set map[string]bool
	if !reset && json.Unmarshal([]byte(setJSON), &set) != nil {
		return false
	}
	return ok(engine.SetFlowTuning(flow, set, reset))
}

// GroupsJSON is the account's Music Together groups: [{id, name, ready, members, playlist?, link}].
func GroupsJSON() string { return jstr(engine.Groups()) }

// CreateGroupJSON makes a group ("" for a made-up name): the group, or {"error"}.
func CreateGroupJSON(name string) string { return jstr(engine.CreateGroup(name)) }

// GroupChange joins ("join", the id or its link), leaves ("leave") or refreshes the mix of ("refresh") a group.
func GroupChange(action, group string) bool { return ok(engine.GroupChange(action, group)) }

// GroupMixJSON is a group's mix, as the other track lists ({"tracks": [...]}).
func GroupMixJSON(id string) string { return jstr(bridge.Tracks(engine.GroupMix(id))) }

package main

// Exports for what Deezer's app offers beside the catalog: My Deezer Month and Deezer's other
// web pages in a desktop frame, the notification center, new releases, an album's versions, an
// artist's biography and concerts, the AI-music filter, track reports, Flow's tuner and Music
// Together. Every returned string is released with DZFree.

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// DZWebFrameJSON is the frame page for one of Deezer's web pages (kind "quiz" with a playlist id
// or "", "aiplaylist") as {"page","at"}: the page,
// and the address to serve it at; both "" when there is none. Read actions with DZRecapAction.
//
//export DZWebFrameJSON
func DZWebFrameJSON(kind, id, lang *C.char, dark C.int) *C.char {
	page, at := engine.WebFrame(C.GoString(kind), C.GoString(id), C.GoString(lang), dark != 0)
	return jsonStr(map[string]string{"page": page, "at": at}, nil)
}

// DZMonthRecapsJSON is My Deezer Month's last n months (1 for a banner, 12 for the list):
// [{year, month, available, seen, message?, picture?}], newest first.
//
//export DZMonthRecapsJSON
func DZMonthRecapsJSON(n C.int) *C.char { return jsonStr(engine.MonthRecaps(int(n))) }

// DZNotificationsJSON is the notification center: {items: [{id, title, subtitle?, footer?,
// picture?, kind?, itemId?, date, read}], unseen}.
//
//export DZNotificationsJSON
func DZNotificationsJSON() *C.char { return jsonStr(engine.ReadNotifications()) }

// DZNotificationsSeen records that the notifications up to date were seen ("" the newest of the
// last read).
//
//export DZNotificationsSeen
func DZNotificationsSeen(date *C.char) { engine.NotificationsSeen(C.GoString(date)) }

// DZNewReleasesJSON is the account's new releases, as DZLibraryJSON("album").
//
//export DZNewReleasesJSON
func DZNewReleasesJSON() *C.char {
	as, err := engine.NewReleases()
	return jsonStr(bridge.Library("album", as, nil, nil, err))
}

// DZAlbumVersionsJSON is an album's other versions, as DZLibraryJSON("album").
//
//export DZAlbumVersionsJSON
func DZAlbumVersionsJSON(id *C.char) *C.char {
	as, err := engine.AlbumVersions(C.GoString(id))
	return jsonStr(bridge.Library("album", as, nil, nil, err))
}

// DZArtistAboutJSON is {bio?, concerts: [{id, name, date, venue?, city?, country?}]}.
//
//export DZArtistAboutJSON
func DZArtistAboutJSON(id *C.char) *C.char { return jsonStr(engine.ArtistAbout(C.GoString(id))) }

// DZAIFilter is 1 when AI-generated music is hidden from search results, 0 when not, -1 unknown.
//
//export DZAIFilter
func DZAIFilter() C.int {
	on, err := engine.AIFilter()
	if err != nil {
		return -1
	}
	return cBool(on)
}

// DZSetAIFilter turns the AI-music filter on (1) or off: 1 when done.
//
//export DZSetAIFilter
func DZSetAIFilter(on C.int) C.int { return cBool(engine.SetAIFilter(on != 0) == nil) }

// DZReportTrack reports a problem with a track (WRONG_ARTIST, AUDIO, EXPLICIT_CONTENT,
// MISSING_LYRICS, OTHER): 1 when sent.
//
//export DZReportTrack
func DZReportTrack(id, problem *C.char) C.int {
	return cBool(engine.ReportTrack(C.GoString(id), C.GoString(problem)) == nil)
}

// DZFlowTuningJSON is a Flow's genres: [{id, title, artists, on}].
//
//export DZFlowTuningJSON
func DZFlowTuningJSON(flow *C.char) *C.char { return jsonStr(engine.FlowTuning(C.GoString(flow))) }

// DZSetFlowTuning turns a Flow's genres on or off from {"<cluster id>": bool}; reset 1 gives the
// Flow Deezer's own genres back. 1 when done.
//
//export DZSetFlowTuning
func DZSetFlowTuning(flow, setJSON *C.char, reset C.int) C.int {
	var set map[string]bool
	if reset == 0 && json.Unmarshal([]byte(C.GoString(setJSON)), &set) != nil {
		return 0
	}
	return cBool(engine.SetFlowTuning(C.GoString(flow), set, reset != 0) == nil)
}

// DZGroupsJSON is the account's Music Together groups: [{id, name, ready, members, playlist?, link}].
//
//export DZGroupsJSON
func DZGroupsJSON() *C.char { return jsonStr(engine.Groups()) }

// DZCreateGroupJSON makes a group ("" for a made-up name): the group, or {"error"}.
//
//export DZCreateGroupJSON
func DZCreateGroupJSON(name *C.char) *C.char { return jsonStr(engine.CreateGroup(C.GoString(name))) }

// DZGroupChange joins ("join": the id or its link), leaves ("leave") or asks a new mix for
// ("refresh") a group: 1 when done.
//
//export DZGroupChange
func DZGroupChange(action, group *C.char) C.int {
	return cBool(engine.GroupChange(C.GoString(action), C.GoString(group)) == nil)
}

// DZGroupMixJSON is a group's mix as {tracks:[...]}, empty until Deezer made it.
//
//export DZGroupMixJSON
func DZGroupMixJSON(id *C.char) *C.char {
	return jsonStr(bridge.Tracks(engine.GroupMix(C.GoString(id))))
}

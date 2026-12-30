package main

// Exports for the private session, filter and sort in a track list, smart downloads,
// exclusive mode, scrobbling, Clear queue, My Deezer Year, the poll snapshot and the queue's rules. Every returned string is released with DZFree.

/*
#include <stdlib.h>
*/
import "C"

import (
	"strings"
	"time"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// DZSetPrivate turns the private session on (1) or off (0): nothing played is recorded.
//
//export DZSetPrivate
func DZSetPrivate(on C.int) { engine.SetPrivate(on != 0) }

// DZPrivate is 1 while the private session is on.
//
//export DZPrivate
func DZPrivate() C.int { return cBool(engine.Private()) }

// DZFilterTextsJSON returns the indexes of the texts in textsJSON (a JSON array of strings) that
// match query as every list filter matches (case, accents, and across scripts): plain matches
// first, then those across scripts, each in the list's order.
//
//export DZFilterTextsJSON
func DZFilterTextsJSON(query, textsJSON *C.char) *C.char {
	return cJSON(engine.FilterTextsJSON(C.GoString(query), C.GoString(textsJSON)))
}

// DZFilterListIDs is the ids of the rows of list as last fetched ("liked", "playlist:<id>",
// "album:<id>", "offline:track:", "offline:liked:smart", "history") whose title, artist or album
// matches text, sorted by sort ("", "title", "artist", "album", "added", "length"), as a JSON array
// in the order to show (a history row's track id); [] when the list was not fetched. The host
// shows its own rows in that order.
//
//export DZFilterListIDs
func DZFilterListIDs(list, text, sort *C.char) *C.char {
	return cJSON(engine.FilterIDsJSON(C.GoString(list), C.GoString(text), C.GoString(sort)))
}

// DZSmartDownloads returns how many newest liked tracks are kept offline (0 off).
//
//export DZSmartDownloads
func DZSmartDownloads() C.int {
	n, _ := engine.SmartDownloads()
	return C.int(n)
}

// DZSetSmartDownloads sets that count (0, 50, 100, 250, 500); desktops have no metered network.
//
//export DZSetSmartDownloads
func DZSetSmartDownloads(count C.int) {
	_, wifiOnly := engine.SmartDownloads()
	engine.SetSmartDownloads(int(count), wifiOnly)
}

// DZSetExclusive turns exclusive mode on (1) or off (0).
//
//export DZSetExclusive
func DZSetExclusive(on C.int) { engine.SetExclusive(on != 0) }

// DZExclusive is 0 while exclusive mode is off, 1 while it is on, 2 while it is on and the open
// device runs shared because Windows refused it.
//
//export DZExclusive
func DZExclusive() C.int {
	on, shared := engine.Exclusive()
	if shared {
		return 2
	}
	return cBool(on)
}

// DZScrobbleJSON returns ListenBrainz's row, {name, error, lastfm}: name the connected account
// ("" none), error its last refusal, lastfm the Deezer page where the account connects Last.fm.
//
//export DZScrobbleJSON
func DZScrobbleJSON() *C.char { return jsonStr(engine.ScrobbleState(), nil) }

// DZScrobbleConnect checks a ListenBrainz user token and keeps it; {"error":""} ("token" when
// refused).
//
//export DZScrobbleConnect
func DZScrobbleConnect(token *C.char) *C.char {
	return errorReply(engine.ScrobbleConnect(C.GoString(token)))
}

// DZScrobbleDisconnect forgets the ListenBrainz session; {"error":""}.
//
//export DZScrobbleDisconnect
func DZScrobbleDisconnect() *C.char { return errorReply(engine.ScrobbleDisconnect()) }

// DZClearQueue keeps the playing track and removes what follows it.
//
//export DZClearQueue
func DZClearQueue() { engine.ClearQueue() }

// DZRecapAvailable is 1 when Deezer has a My Deezer Year story for this account (asked from
// the network at most every few hours: call it off the UI thread).
//
//export DZRecapAvailable
func DZRecapAvailable() C.int { return cBool(engine.RecapAvailable()) }

// DZRecapBanner is 1 when the Library shows the My Deezer Year banner (as DZRecapAvailable).
//
//export DZRecapBanner
func DZRecapBanner() C.int { return cBool(engine.RecapBanner()) }

// DZDismissRecapBanner closes that banner for this account and year.
//
//export DZDismissRecapBanner
func DZDismissRecapBanner() { engine.DismissRecapBanner() }

// DZMonthBannerClosed reports whether the banner of a month (1-12) was closed for this account.
//
//export DZMonthBannerClosed
func DZMonthBannerClosed(year, month C.int) C.int {
	return cBool(engine.MonthBannerClosed(int(year), int(month)))
}

// DZDismissMonthBanner closes the banner of a month for this account, kept across runs.
//
//export DZDismissMonthBanner
func DZDismissMonthBanner(year, month C.int) { engine.DismissMonthBanner(int(year), int(month)) }

// DZRecapYear is the year the recap covers.
//
//export DZRecapYear
func DZRecapYear() C.int { return C.int(engine.RecapYear()) }

// DZRecapYearJSON is My Deezer Year as slides ({year, slides, web}), or {error, kind} ("none":
// no story). It reads the network: call it off the UI thread.
//
//export DZRecapYearJSON
func DZRecapYearJSON() *C.char { return C.CString(string(engine.RecapYearJSON())) }

// DZRecapMonthJSON is one month of My Deezer Month as sections ({year, month, sections, web}),
// or {error, kind} ("none": not unlocked); opening it marks it seen.
//
//export DZRecapMonthJSON
func DZRecapMonthJSON(year, month C.int) *C.char {
	return C.CString(string(engine.RecapMonthJSON(int(year), int(month))))
}

// DZChannelJSON is one of Deezer's channels ("channels/mydeezeryear", a section's "View all"
// "channels/module/<id>") as {page, title, background, picture, sections}, or {error, kind}.
//
//export DZChannelJSON
func DZChannelJSON(page *C.char) *C.char {
	return C.CString(string(engine.ChannelJSON(C.GoString(page))))
}

// DZRecapSound is the address of a slide's sound (its track's 30-second preview), "" none.
//
//export DZRecapSound
func DZRecapSound(content *C.char) *C.char { return C.CString(engine.RecapSound(C.GoString(content))) }

// DZRecapMuted is 1 when the deck's music is muted; DZSetRecapMuted keeps the choice.
//
//export DZRecapMuted
func DZRecapMuted() C.int { return cBool(engine.RecapMuted()) }

//export DZSetRecapMuted
func DZSetRecapMuted(on C.int) { engine.SetRecapMuted(on != 0) }

// DZSetLanguage sets the language Deezer's texts are asked in and the engine's sentences are
// written in ("de", "en-US"): call it at start and when the app's language changes.
//
//export DZSetLanguage
func DZSetLanguage(locale *C.char) { engine.SetLanguage(C.GoString(locale)) }

// DZRecapAction reads a navigation from the frame page: "close", "open <link>", "like <link>", or ""
// for any other address (the host's own rules apply).
//
//export DZRecapAction
func DZRecapAction(uri *C.char) *C.char {
	action, link := engine.RecapAction(C.GoString(uri))
	return C.CString(strings.TrimSpace(action + " " + link))
}

// DZFavoriteLink likes the item a Deezer link names: 1 when done.
//
//export DZFavoriteLink
func DZFavoriteLink(link *C.char) C.int { return cBool(engine.FavoriteLink(C.GoString(link))) }

// DZRecapOpened pauses playback while the story shows; DZRecapClosed resumes it if it was playing.
//
//export DZRecapOpened
func DZRecapOpened() { engine.RecapOpened() }

//export DZRecapClosed
func DZRecapClosed() { engine.RecapClosed() }

// DZParseLink is the item a Deezer link names, as "kind:id" ("" none).
//
//export DZParseLink
func DZParseLink(link *C.char) *C.char {
	kind, id := engine.ParseLink(C.GoString(link))
	if kind == "" {
		return C.CString("")
	}
	return C.CString(kind + ":" + id)
}

// DZPoll writes the poll's fast fields into out (n of them at most, in engine order: finished,
// state, position ms, duration ms, queue index, queue version, now-playing version, settings
// version, favorites version, elsewhere version) and returns how many it wrote.
//
//export DZPoll
func DZPoll(out *C.longlong, n C.int) C.int {
	p := engine.PollSnapshot()
	k := min(int(n), len(p))
	dst := unsafe.Slice(out, k)
	for i := range k {
		dst[i] = C.longlong(p[i])
	}
	return C.int(k)
}

// DZWaitChange blocks until the player state, now-playing or the control state changes, or
// timeoutMS passes, and returns the change generation to pass next time: a hidden window waits
// here instead of polling.
//
//export DZWaitChange
func DZWaitChange(gen C.longlong, timeoutMS C.int) C.longlong {
	return C.longlong(engine.WaitChange(int64(gen), time.Duration(timeoutMS)*time.Millisecond))
}

// DZWakeChange releases a DZWaitChange at once.
//
//export DZWakeChange
func DZWakeChange() { engine.WakeChange() }

// DZSetBackground tells the engine whether the window is out of sight (hidden or minimized):
// the player then renders the audio ahead, which the device plays without entering the engine,
// and the engine runs on one thread (engine.SetBackground).
//
//export DZSetBackground
func DZSetBackground(on C.int) { engine.SetBackground(on != 0) }

// DZSettingsVersion moves when the format, repeat, shuffle, preview, volume, episode speed,
// Connect device, private session or the session's end changes: read those only then.
//
//export DZSettingsVersion
func DZSettingsVersion() C.longlong { return C.longlong(engine.SettingsVersion()) }

// DZQueueNext is the queue row after index (rows: one mark per row, "." playable, "u" streamed
// nowhere, "e" an episode, "l" a station; repeat 0 off, 1 all, 2 one; preload 1 for the row
// that plays next for certain, 0 to advance), or -1.
//
//export DZQueueNext
func DZQueueNext(rows *C.char, index, repeat, preload C.int) C.int {
	return C.int(engine.QueueNext(C.GoString(rows), int(index), int(repeat), preload != 0))
}

// DZQueuePrev is the queue row Previous goes to from index (rows and repeat as DZQueueNext's):
// the nearest one before it Deezer streams, wrapping with repeat all; -1 for none.
//
//export DZQueuePrev
func DZQueuePrev(rows *C.char, index, repeat C.int) C.int {
	return C.int(engine.QueuePrev(C.GoString(rows), int(index), int(repeat)))
}

// DZPreviousRestarts is 1 when Previous at positionMS restarts the track.
//
//export DZPreviousRestarts
func DZPreviousRestarts(positionMS C.longlong) C.int {
	return cBool(engine.PreviousRestarts(int64(positionMS)))
}

// DZGiveUp is 1 when failures tracks failing in a row stop playback.
//
//export DZGiveUp
func DZGiveUp(failures C.int) C.int { return cBool(engine.GiveUp(int(failures))) }

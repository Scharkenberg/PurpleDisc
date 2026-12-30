package pdmobile

// Calls for the private session, filter and sort in a track list, smart downloads,
// ListenBrainz scrobbling (the app keeps the session in its secure store), Clear queue and My Deezer Year.

import (
	"strconv"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
)

// SetPrivateSession turns the private session on or off: nothing played is recorded.
func SetPrivateSession(on bool) { engine.SetPrivate(on) }

// PrivateSession reports whether the private session is on.
func PrivateSession() bool { return engine.Private() }

// FilterTextsJSON returns the indexes of the texts in textsJSON (a JSON array of strings) that
// match query as every list filter matches: plain matches first, then those across scripts.
func FilterTextsJSON(query, textsJSON string) string {
	return string(engine.FilterTextsJSON(query, textsJSON))
}

// FilterListIDs is the ids of the rows of list as last fetched ("liked", "playlist:<id>",
// "album:<id>", "offline:track:", "offline:liked:smart", "history") that match text, sorted by
// sort ("", "title", "artist", "album", "added", "length"), as a JSON array in the order to show;
// [] when not fetched. The app shows its own rows in that order.
func FilterListIDs(list, text, sort string) string {
	return string(engine.FilterIDsJSON(list, text, sort))
}

// SmartDownloadsCount is how many newest liked tracks are kept offline (0 off).
func SmartDownloadsCount() int {
	n, _ := engine.SmartDownloads()
	return n
}

// SmartDownloadsWifiOnly reports Only on Wi-Fi (on by default).
func SmartDownloadsWifiOnly() bool {
	_, w := engine.SmartDownloads()
	return w
}

// SetSmartDownloads sets the count (0, 50, 100, 250, 500) and Only on Wi-Fi.
func SetSmartDownloads(count int, wifiOnly bool) { engine.SetSmartDownloads(count, wifiOnly) }

// SetNetworkMetered is the platform's report of the network (its network callback).
func SetNetworkMetered(on bool) { engine.SetNetworkMetered(on) }

// AddressesChanged is the platform's report that the device's network addresses may have
// changed: the Connect host's discovery joins its group again on the new interfaces (Android
// gives an app no notice of its own).
func AddressesChanged() { engine.AddressesChanged() }

// SetScrobbleSession hands over the ListenBrainz session the app keeps in its secure store (as
// ScrobbleSession gave it; "" none). Call it at startup, before Init.
func SetScrobbleSession(js string) { engine.SetScrobbleSession(js) }

// ScrobbleSession is the session to keep after a connect or a disconnect.
func ScrobbleSession() string { return engine.ScrobbleSession() }

// ScrobbleJSON returns ListenBrainz's row, {name, error, lastfm} (see DZScrobbleJSON).
func ScrobbleJSON() string { return jstr(engine.ScrobbleState(), nil) }

// ScrobbleConnect checks a ListenBrainz user token and keeps it; {"error":""} ("token" when
// refused).
func ScrobbleConnect(token string) string { return errorReply(engine.ScrobbleConnect(token)) }

// ScrobbleDisconnect forgets the ListenBrainz session; {"error":""}.
func ScrobbleDisconnect() string { return errorReply(engine.ScrobbleDisconnect()) }

// ClearQueue keeps the playing track and removes what follows it.
func ClearQueue() { engine.ClearQueue() }

// RecapAvailable reports whether Deezer has a My Deezer Year story for this account (asked
// from the network at most every few hours: call it off the main thread).
func RecapAvailable() bool { return engine.RecapAvailable() }

// RecapBanner reports whether the Library shows the My Deezer Year banner.
func RecapBanner() bool { return engine.RecapBanner() }

// DismissRecapBanner closes that banner for this account and year.
func DismissRecapBanner() { engine.DismissRecapBanner() }

// RecapYear is the year the recap covers.
func RecapYear() int { return engine.RecapYear() }

// RecapYearJSON is My Deezer Year as slides ({year, slides, web}), or {error, kind} ("none": no
// story). It reads the network: call it off the main thread.
func RecapYearJSON() string { return string(engine.RecapYearJSON()) }

// RecapMonthJSON is one month of My Deezer Month as sections, or {error, kind}; opening it marks
// it seen.
func RecapMonthJSON(year, month int) string { return string(engine.RecapMonthJSON(year, month)) }

// ChannelJSON is one of Deezer's channels (a page as "channels/mydeezeryear") as JSON, or
// {error, kind}.
func ChannelJSON(page string) string { return string(engine.ChannelJSON(page)) }

// RecapMuted reports whether the deck's music is muted; SetRecapMuted keeps the choice.
func RecapMuted() bool { return engine.RecapMuted() }

func SetRecapMuted(on bool) { engine.SetRecapMuted(on) }

// SetLanguage sets the language Deezer's texts are asked in and the engine's sentences are written
// in ("de", "en-US"): call it at start and when the app's language changes.
func SetLanguage(locale string) { engine.SetLanguage(locale) }

// RecapOpened pauses playback while the story shows; RecapClosed resumes it if it was playing.
func RecapOpened() { engine.RecapOpened() }

func RecapClosed() { engine.RecapClosed() }

// ParseLink is the item a Deezer link names, as "kind:id" ("" none).
func ParseLink(link string) string {
	kind, id := engine.ParseLink(link)
	if kind == "" {
		return ""
	}
	return kind + ":" + id
}

// RecapSound is the URL to play for a slide's sound (a URL, or a track id: its preview), "" for
// none. It may ask the network: call it off the main thread.
func RecapSound(content string) string { return engine.RecapSound(content) }

// FavoriteLink likes the item a Deezer link names (a quiz page's setContentAsFavorite).
func FavoriteLink(link string) bool { return engine.FavoriteLink(link) }

// PollSnapshot is the poll's fast fields, comma-separated in engine order: finished, state,
// position ms, duration ms, queue index, queue version, now-playing version, settings version,
// favorites version, elsewhere version.
func PollSnapshot() string {
	p := engine.PollSnapshot()
	b := make([]byte, 0, 128)
	for i, v := range p {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendInt(b, v, 10)
	}
	return string(b)
}

// WaitChange blocks until the player state, now-playing or the control state changes, or
// timeoutMS passes, and returns the change generation to pass next time (engine.WaitChange).
func WaitChange(gen, timeoutMS int64) int64 {
	return engine.WaitChange(gen, time.Duration(timeoutMS)*time.Millisecond)
}

// WakeChange releases a WaitChange at once.
func WakeChange() { engine.WakeChange() }

// SettingsVersion moves when a setting the player shows changes (engine.SettingsVersion).
func SettingsVersion() int64 { return engine.SettingsVersion() }

// QueueNext is the queue row after index, or -1 (engine.QueueNext: rows one mark per row,
// "." playable, "u" streamed nowhere, "e" an episode, "l" a station; repeat 0 off, 1 all, 2 one).
func QueueNext(rows string, index, repeat int, preload bool) int {
	return engine.QueueNext(rows, index, repeat, preload)
}

// QueuePrev is the queue row Previous goes to from index, or -1 (engine.QueuePrev: the
// nearest row before it Deezer streams, wrapping with repeat all).
func QueuePrev(rows string, index, repeat int) int { return engine.QueuePrev(rows, index, repeat) }

// PreviousRestarts reports whether Previous at positionMS restarts the track.
func PreviousRestarts(positionMS int64) bool { return engine.PreviousRestarts(positionMS) }

// GiveUp reports whether failures tracks failing in a row stop playback.
func GiveUp(failures int) bool { return engine.GiveUp(failures) }

// ConnectNeedsPairing reports whether the last ConnectDevice failed because that device
// requires pairing: ask for its 6-digit code and call PairDevice.
func ConnectNeedsPairing() bool { return engine.ConnectNeedsPairing() }

// PairDevice trades the 6-digit code the device at addr shows for a session kept for
// later ConnectDevice calls. Blocks for the request.
func PairDevice(addr, code string) bool { return engine.PairDevice(addr, code) }

// PairingHostJSON makes a new code that lets one other device control this one and returns
// {"text","forget"} in the language of locale: text is all a dialog titled Text("pairDevice")
// shows, forget the label of a button for ForgetPairedDevices ("" with none paired).
func PairingHostJSON(locale string) string { return engine.PairingHostJSON(locale) }

// ForgetPairedDevices ends every pairing with this device, the web remote's too.
func ForgetPairedDevices() { engine.ForgetPairedDevices() }

// RequirePairing reports whether other machines must pair with a code (or send the
// control token) before they control this one. Off by default.
func RequirePairing() bool { return engine.RequirePairing() }

// SetRequirePairing keeps that setting and applies it to the running server.
func SetRequirePairing(on bool) bool { return engine.SetRequirePairing(on) }

package main

// Purple Disc Connect exports: discover other Purple Disc instances on the LAN
// and route this client's playback to a chosen one. While a device is
// connected the playback exports forward to it.

/*
#include <stdlib.h>
*/
import "C"

import (
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/pagetrackers"
)

// DZSetClientInfo overrides the client id and device label this instance reports over
// discovery and /whoami (e.g. "macos", "Purple Disc for macOS"). Call it before DZInit.
//
//export DZSetClientInfo
func DZSetClientInfo(client, device *C.char) {
	engine.SetClientInfo(C.GoString(client), C.GoString(device))
}

// DZNowPlayingJSON returns the playing track as a wire track: the Connect device's
// track when routed, else the local one (control API starts included). "{}" when
// nothing plays.
//
//export DZNowPlayingJSON
func DZNowPlayingJSON() *C.char { return C.CString(engine.NowPlayingJSON()) }

// DZNowPlayingVersion returns a counter that changes exactly when DZNowPlayingJSON's
// payload changes, so a host fetches DZNowPlayingJSON only then.
//
//export DZNowPlayingVersion
func DZNowPlayingVersion() C.longlong { return C.longlong(engine.NowPlayingVersion()) }

// DZElsewhereJSON returns what another session of the account plays, as {"track",
// "sinceMs", "untilMs"} (untilMs: when it counts as ended). No "track" when that
// session played an unnamed track; "{}" when nothing was announced since login.
//
//export DZElsewhereJSON
func DZElsewhereJSON() *C.char { return C.CString(engine.ElsewhereJSON()) }

// DZElsewhereVersion returns a counter that moves exactly when the payload of
// DZElsewhereJSON changes.
//
//export DZElsewhereVersion
func DZElsewhereVersion() C.longlong { return C.longlong(engine.ElsewhereVersion()) }

// DZDiscoverDevices probes the LAN and the configured peers and returns the Purple Disc
// devices found as a JSON array of {name, addr}. timeoutMS bounds the wait (~600ms).
//
//export DZDiscoverDevices
func DZDiscoverDevices(timeoutMS C.int) *C.char {
	ms := int(timeoutMS)
	if ms <= 0 {
		ms = 600
	}
	return jsonStr(engine.DiscoverDevices(time.Duration(ms)*time.Millisecond), nil)
}

// DZConnectDevice routes playback to the device at addr (host:port). Local
// playback is stopped (audio moves to the device). Returns 1 on success.
//
//export DZConnectDevice
func DZConnectDevice(addr *C.char) C.int { return cBool(engine.ConnectDevice(C.GoString(addr))) }

// DZTakeOverJSON finds the Purple Disc host of the account on the LAN that plays trackID and
// returns its queue ({"tracks","index","positionMs","shuffle","repeat"}), for playing it on
// here; "" when no host plays it. Blocks for discovery (under a second) and up to 2 s for each
// host found that does not answer. Free with DZFree.
//
//export DZTakeOverJSON
func DZTakeOverJSON(trackID *C.char) *C.char {
	return C.CString(engine.TakeOverJSON(C.GoString(trackID)))
}

// DZDisconnectDevice returns control to local playback. It stops the remote
// device (so it doesn't keep playing unattended) before clearing the connection.
//
//export DZDisconnectDevice
func DZDisconnectDevice() { engine.DisconnectDevice() }

// DZConnectedDevice returns the connected device's address ("" if local).
//
//export DZConnectedDevice
func DZConnectedDevice() *C.char { return C.CString(engine.ConnectedDevice()) }

// DZProfilesJSON lists the Family plan's members this sign-in may enter, as
// [{"userId","name","picture","isKid","isAdmin","current"}]; "[]" without a Family plan.
// Free the result with DZFree.
//
//export DZProfilesJSON
func DZProfilesJSON() *C.char { return C.CString(engine.ProfilesJSON()) }

// DZTrackerBlocked is 1 when url, asked for by one of Deezer's pages in the app (mainFrame 0: not
// navigated to), goes to an advertising, analytics, A/B testing or survey service.
//
//export DZTrackerBlocked
func DZTrackerBlocked(url *C.char, mainFrame C.int) C.int {
	return cBool(pagetrackers.Blocked(C.GoString(url), mainFrame != 0))
}

// DZTrackerFiltersJSON is the requests worth asking DZTrackerBlocked about, as wildcard URL
// filters (a JSON array of strings).
//
//export DZTrackerFiltersJSON
func DZTrackerFiltersJSON() *C.char { return jsonStr(pagetrackers.URLPatterns(), nil) }

// DZTrackerRulesJSON is the same list as WebKit content-blocker rules.
//
//export DZTrackerRulesJSON
func DZTrackerRulesJSON() *C.char { return C.CString(pagetrackers.ContentRules()) }

// DZSwitchProfile signs in again as the Family profile userID ("" = the account's own) and
// keeps the choice; 1 on success, 0 when it failed (the session before it is back).
//
//export DZSwitchProfile
func DZSwitchProfile(userID *C.char) C.int {
	if engine.SwitchProfile(C.GoString(userID)) {
		return 1
	}
	return 0
}

// DZConnectNeedsPairing is 1 when the last DZConnectDevice failed because that device
// requires pairing: ask for its 6-digit code and call DZPairDevice.
//
//export DZConnectNeedsPairing
func DZConnectNeedsPairing() C.int { return cBool(engine.ConnectNeedsPairing()) }

// DZPairDevice trades the 6-digit code the device at addr (host:port) shows for a session
// kept for later DZConnectDevice calls; 1 when paired. Blocks for the request: call it off
// the UI thread.
//
//export DZPairDevice
func DZPairDevice(addr, code *C.char) C.int {
	return cBool(engine.PairDevice(C.GoString(addr), C.GoString(code)))
}

// DZPairingHostJSON makes a new code that lets one other device control this one and returns
// {"text","forget"} in the language of locale: text is all a dialog titled DZText("pairDevice")
// shows, forget the label of a button for DZForgetPairedDevices ("" with none paired). Free it
// with DZFree.
//
//export DZPairingHostJSON
func DZPairingHostJSON(locale *C.char) *C.char {
	return C.CString(engine.PairingHostJSON(C.GoString(locale)))
}

// DZForgetPairedDevices ends every pairing with this device, the web remote's too.
//
//export DZForgetPairedDevices
func DZForgetPairedDevices() { engine.ForgetPairedDevices() }

// DZRequirePairing is 1 when other machines must pair with a code (or send the control
// token) before they control this one. Off by default.
//
//export DZRequirePairing
func DZRequirePairing() C.int { return cBool(engine.RequirePairing()) }

// DZSetRequirePairing keeps that setting and applies it to the running server; 1 when
// saved. While off, a device on the network that knows the Deezer account id controls
// this one.
//
//export DZSetRequirePairing
func DZSetRequirePairing(on C.int) C.int { return cBool(engine.SetRequirePairing(on != 0)) }

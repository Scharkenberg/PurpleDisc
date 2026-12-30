package engine

// Smart downloads: the account's newest liked tracks kept offline as one pin, kind "liked"
// (smartKind), through the pin and job code of offline.go. It is brought in step on sign-in,
// when the favorites set changes, when the count changes and when the phone reports an
// unmetered network; with Only on Wi-Fi (the default) nothing is fetched while the network is
// metered. Nothing runs while it is off.

import (
	"slices"
	"sync/atomic"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/discovery"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

// The smart pin's kind and id, and the counts hosts offer (0 off, the default).
const (
	smartKind = "liked"
	smartID   = "smart"
)

// SmartDownloadCounts is the choice of the setting, in order.
var SmartDownloadCounts = []int{0, 50, 100, 250, 500}

// metered is the phone's network as its platform last reported it (desktops never do).
var metered atomic.Bool

// One smart run at a time: a sync asked while one runs makes it run once more after.
var smartRunning, smartAgain atomic.Bool

// spawn runs a background run (a smart pin, the scrobble sends) on its own goroutine; tests swap
// it for one they wait on.
var spawn = func(f func()) { go f() }

// SmartDownloads is how many newest liked tracks are kept offline (0 off) and whether only on
// an unmetered network.
func SmartDownloads() (count int, wifiOnly bool) {
	pb, _ := config.LoadPlayback()
	return pb.SmartDownloads, !pb.SmartAnyNetwork
}

// SetSmartDownloads sets and saves the count and Only on Wi-Fi, and brings the pin in step;
// Only on Wi-Fi switched on while metered stops the pin's fetch.
func SetSmartDownloads(count int, wifiOnly bool) {
	savePlayback(func(pb *config.Playback) { pb.SmartDownloads, pb.SmartAnyNetwork = count, !wifiOnly })
	if wifiOnly && metered.Load() {
		dropSmartJobs()
	}
	syncSmart()
}

// AddressesChanged is a host's report that the device's addresses may have changed (Android's
// network callback): the discovery responder joins its group again on the new interfaces.
func AddressesChanged() { discovery.AddressesChanged() }

// SetNetworkMetered is the platform's report of the network: metered or not. A metered one
// stops the pin's fetch under Only on Wi-Fi; a change to unmetered brings the pin in step.
func SetNetworkMetered(on bool) {
	was := metered.Swap(on)
	if count, wifiOnly := SmartDownloads(); on && count > 0 && wifiOnly {
		dropSmartJobs()
	} else if was && !on {
		syncSmart()
	}
}

func dropSmartJobs() { dropJobs(func(j *offlineJob) bool { return j.Kind == smartKind }) }

// syncSmart pins the newest liked tracks as the smart pin (fetching what is missing,
// unpinning what fell out) or, when the setting is off, removes the pin.
func syncSmart() {
	count, wifiOnly := SmartDownloads()
	if count == 0 {
		offMu.Lock()
		pinned := findCollLocked(offlineUser(), smartKind, smartID) >= 0
		offMu.Unlock()
		if pinned {
			if err := UnpinOffline(smartKind, smartID); err != nil {
				pdlog.Warn("smart downloads: %v", err)
			}
		}
		return
	}
	if netClient() == nil || wifiOnly && metered.Load() {
		return
	}
	if smartRunning.Swap(true) {
		smartAgain.Store(true)
		return
	}
	spawn(func() {
		for {
			smartAgain.Store(false)
			if !smartInStep(count) {
				if err := PinOffline(smartKind, smartID); err != nil {
					pdlog.Warn("smart downloads: %v", err)
				}
			}
			if !smartAgain.Load() {
				smartRunning.Store(false)
				// A sync that came after the check and found the flag still taken runs here.
				if !smartAgain.Load() || smartRunning.Swap(true) {
					return
				}
			}
			count, _ = SmartDownloads()
		}
	})
}

// smartInStep reports whether the smart pin already holds the newest count liked tracks, in
// order: the liked ids are one cheap read (Deezer answers "not modified" while they are
// unchanged), where a pin fetches the whole liked list and writes offline.json and the index.
func smartInStep(count int) bool {
	c := netClient()
	if c == nil {
		return false
	}
	ids, err := c.FavoriteIDs()
	if err != nil {
		return false
	}
	ids = ids[:min(count, len(ids))]
	offMu.Lock()
	defer offMu.Unlock()
	i := findCollLocked(offlineUser(), smartKind, smartID)
	return i >= 0 && slices.Equal(offlineLocked().Collections[i].Tracks, ids)
}

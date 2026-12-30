package engine

// Purple Disc Connect: discover Purple Disc instances on the LAN and route playback to
// one. While a device is connected, playback calls forward to its control API and read
// its status.

import (
	"context"
	"encoding/json"
	"net"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/discovery"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

// selfControlPort is this instance's control API port (0 if disabled), used to
// filter our own responder out of discovery results.
func selfControlPort() int {
	// Capture the shared server pointer under mu (every other reader/writer of
	// ctrlSrv does): reading it unlocked races the settings-toggle writers.
	mu.Lock()
	srv := ctrlSrv
	mu.Unlock()
	if srv == nil {
		return 0
	}
	_, port, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		return 0
	}
	p, _ := strconv.Atoi(port)
	return p
}

var (
	remoteCli  *control.Client // non-nil => playback routed to a remote device
	remoteSt   control.State
	remoteAddr string
	remoteStop chan struct{}
)

// routedRemote returns the connected device's client (nil if playing locally).
func routedRemote() *control.Client {
	mu.Lock()
	defer mu.Unlock()
	return remoteCli
}

func remoteSnapshot() control.State {
	mu.Lock()
	defer mu.Unlock()
	return remoteSt
}

// NowPlaying returns the playing track: the remote's when routed to a device, else the
// local one (control API starts included). ok is false when nothing plays.
func NowPlaying() (t bridge.Track, ok bool) {
	if routedRemote() != nil {
		rs := remoteSnapshot()
		if rt := rs.Track; rt != nil {
			t := bridge.Track{
				ID: rt.ID, Name: rt.Title, ArtistLine: rt.Artist, ArtistID: rt.ArtistID,
				AlbumName: rt.Album, Explicit: rt.Explicit, DurationMS: rt.DurationMS, ArtworkURL: rt.ArtworkURL,
			}
			if rt.Kind == "live" || rs.Live {
				t.Kind, t.Live, t.Station, t.Reconnecting = "live", true, rt.Album, rs.Reconnecting
			}
			return t, true
		}
		return bridge.Track{}, false
	}
	curMu.Lock()
	cur, kind, gen := curTrack, curKind, curGen
	curMu.Unlock()
	if cur.ID == "" {
		return bridge.Track{}, false
	}
	t = bridge.FromTrack(cur)
	if kind == history.KindLive {
		// Line one is what the station plays now, line two its artist; the station's
		// name stays in Station.
		song, reconnecting := liveSong(gen)
		t.Kind, t.Live, t.Station, t.Reconnecting = "live", true, cur.Name, reconnecting
		t.AlbumName = cur.Name
		if song.Name != "" {
			t.Name = song.Name
			t.Artists = bridge.FromArtists(song.Artists)
			t.ArtistLine = song.ArtistLine()
			t.SongID = song.ID
			if song.ArtworkURL != "" {
				t.ArtworkURL = song.ArtworkURL
			}
		}
	}
	return t, true
}

// NowPlayingJSON is NowPlaying as a wire track, "{}" when nothing plays: encoded once per
// change, the same bytes until the next.
func NowPlayingJSON() string {
	npUpdate()
	np.Lock()
	defer np.Unlock()
	if np.js == "" {
		np.js = "{}"
		if np.ok {
			b, _ := json.Marshal(np.t)
			np.js = string(b)
		}
	}
	return np.js
}

var (
	// np is the now-playing NowPlayingVersion stands for, and its encoding once asked for.
	np struct {
		sync.Mutex
		t        bridge.Track
		ok, seen bool
		js       string
		format   string
	}
	npVersion atomic.Int64
	npFormat  atomic.Int64 // the audio.FormatGen npUpdate last saw
)

// NowPlayingVersion returns a counter that moves exactly when NowPlayingJSON's payload or
// Format changes, so a host fetches them only then.
func NowPlayingVersion() int64 {
	if g := audio.FormatGen(); npFormat.Swap(g) != g {
		npUpdate()
	}
	return npVersion.Load()
}

// npUpdate compares now-playing and its format with the last ones and moves the version when
// either differs.
func npUpdate() {
	t, ok := NowPlaying()
	f := Format()
	np.Lock()
	moved := !np.seen || ok != np.ok || f != np.format || !reflect.DeepEqual(t, np.t)
	if moved {
		np.t, np.ok, np.seen, np.js, np.format = t, ok, true, "", f
		npVersion.Add(1)
	}
	np.Unlock()
	if moved {
		signalChange()
	}
}

// DiscoverDevices returns the LAN devices and the configured peers
// (discovery.ProbePeers) within timeout. A peer without metadata can still be
// connected: ConnectDevice checks it with an authenticated status call.
func DiscoverDevices(timeout time.Duration) []discovery.Device {
	devs, err := discovery.ProbePeers(timeout, selfControlPort())
	if err != nil {
		// A discovery error is expected/partial (e.g. no multicast on a VPN); the
		// configured unicast peers still fill the picker.
		pdlog.Debug("discover: %v", err)
	}
	return devs
}

// remoteTrack is the now-playing track of a remote status.
func remoteTrack(t *control.Track) deezer.Track {
	return deezer.Track{
		ID: t.ID, Name: t.Title, DurationMS: t.DurationMS,
		Artists:   []deezer.Artist{{ID: t.ArtistID, Name: t.Artist}},
		AlbumName: t.Album, Explicit: t.Explicit, ArtworkURL: t.ArtworkURL,
	}
}

// TakeOverJSON finds the Purple Disc host of the account on the LAN that plays trackID
// and returns its queue, for playing it on here where it stands:
// {"tracks":[...],"index":i,"positionMs":n,"shuffle":b,"repeat":"off|all|one"}.
// "" when no host plays it (another Deezer app, or one out of reach).
func TakeOverJSON(trackID string) string {
	c := Client()
	if c == nil || trackID == "" {
		return ""
	}
	var bases []string
	for _, d := range DiscoverDevices(700 * time.Millisecond) {
		if base, _ := config.NormalizePeer(d.Addr); base != "" {
			bases = append(bases, base)
		}
	}
	return takeOver(trackID, c.UserID(), bases)
}

// takeOverWait bounds each host's status answer: a host on the LAN answers at once.
const takeOverWait = 2 * time.Second

// takeOver asks each host at bases, with the account id as Connect does, until one plays
// trackID.
func takeOver(trackID, userID string, bases []string) string {
	for _, base := range bases {
		rc := control.PeerClient(base, "", userID)
		rc.HTTP.Timeout = takeOverWait
		st, err := rc.Status()
		if err != nil || st.Track == nil || st.Track.ID != trackID {
			continue
		}
		tracks := make([]deezer.Track, 0, len(st.Queue))
		index := -1
		for i := range st.Queue {
			if index < 0 && st.Queue[i].ID == trackID {
				index = i
			}
			tracks = append(tracks, remoteTrack(&st.Queue[i]))
		}
		if index < 0 {
			tracks, index = []deezer.Track{remoteTrack(st.Track)}, 0
		}
		b, _ := json.Marshal(map[string]any{
			"tracks": bridge.FromTracks(tracks), "index": index, "positionMs": st.PositionMS,
			"shuffle": st.Shuffle, "repeat": st.Repeat,
		})
		return string(b)
	}
	return ""
}

// connectNeedsPairing: the last ConnectDevice failed because the host only takes paired
// devices.
var connectNeedsPairing atomic.Bool

// ConnectNeedsPairing reports whether the last ConnectDevice failed because that device
// requires pairing, so an app asks for its code instead of showing a plain failure.
func ConnectNeedsPairing() bool { return connectNeedsPairing.Load() }

// PairDevice trades the 6-digit code the device at addr shows (PairingHost's) for a
// session kept for later ConnectDevice calls, and reports whether it paired. It blocks
// for the request.
func PairDevice(addr, code string) bool {
	_, device := clientInfo()
	if err := control.PairPeer(addr, code, device); err != nil {
		pdlog.Warn("pair %s: %v", addr, err)
		return false
	}
	return true
}

// RequirePairing reports whether other machines must pair with a code (or send the
// token) before they control this one. Off by default.
func RequirePairing() bool { return config.LoadControl().RequirePairing }

// SetRequirePairing keeps that setting and applies it to the running server; false when
// it could not be saved. $PURPLEDISC_CONTROL_REQUIRE_PAIRING wins over it.
func SetRequirePairing(on bool) bool {
	ctrlMu.Lock() // not between a rebuild's read of the setting and its publish
	defer ctrlMu.Unlock()
	if err := config.SaveRequirePairing(on); err != nil {
		pdlog.Warn("save the pairing setting: %v", err)
		return false
	}
	mu.Lock()
	srv := ctrlSrv
	mu.Unlock()
	if srv != nil {
		srv.SetRequirePairing(RequirePairing())
	}
	return true
}

// ConnectDevice routes playback to the device at addr ("host", "host:port" or a URL;
// port 7654 by default), stopping local playback, and reports whether it is routed.
func ConnectDevice(addr string) bool {
	connectNeedsPairing.Store(false)
	base, hp := config.NormalizePeer(addr)
	c := Client()
	if c == nil || base == "" {
		return false
	}
	// Authenticate to discovered devices with the (non-secret) account id only:
	// never the control token: a discovery reply is unauthenticated and spoofable,
	// so sending the shared token would leak it to an attacker's fake device.
	// The session of an earlier PairDevice goes along: it opens only the device that
	// issued it.
	rc := control.PeerClient(base, "", c.UserID())
	// /whoami is unauthenticated, so require an authenticated /status before stopping
	// local playback: a peer that rejects our auth would leave dead audio and a UI that
	// drives nothing.
	st, err := rc.Status()
	connectNeedsPairing.Store(rc.NeedsPairing(err))
	if err != nil {
		pdlog.Warn("connect %s: %v", hp, err)
		return false
	}
	// Set the host's repeat to "off" once: repeat stays local here (a forwarded Repeat-All
	// would loop the host's single-item queue). A failure is ignored.
	if _, e := rc.SetRepeat("off"); e != nil {
		pdlog.Debug("connect %s: normalize repeat: %v", hp, e)
	}
	// Audio moves to the device: stop local playback, the peer being proven
	// controllable.
	withPlayer(func(p *audio.Player) { p.Stop() })

	// Set the engine's current track to the remote's, so now-playing, Discord RP and
	// lyrics follow the remote at once.
	if st.Track != nil {
		setCurrentTrack(remoteTrack(st.Track))
	}

	mu.Lock()
	oldRc, oldAddr := remoteCli, remoteAddr // switching A->B: capture A to stop it below
	if remoteStop != nil {
		close(remoteStop)
	}
	remoteStop = make(chan struct{})
	stop := remoteStop
	remoteCli = rc
	remoteSt, remoteAt = st, time.Now()
	remoteAddr = hp
	mu.Unlock()

	// Switching devices A->B: stop the old device on its own goroutine (a network round
	// trip) so the connect returns at once. Re-selecting the same device keeps it playing.
	if oldRc != nil && oldAddr != hp {
		go func() { _, _ = oldRc.Stop() }()
	}

	npUpdate()
	go remotePoller(rc, stop)
	pdlog.Info("connected to device %s", hp)
	return true
}

// DisconnectDevice returns control to local playback. It stops the remote
// device (so it doesn't keep playing unattended) before clearing the
// connection.
func DisconnectDevice() {
	mu.Lock()
	rc, stop := clearRemoteLocked() // rc.Stop is a network call: done outside the lock
	mu.Unlock()
	npUpdate()
	if stop != nil {
		close(stop)
	}
	if rc != nil {
		// Halt the remote off the caller's thread: Stop can wait out the control
		// client's 15 s timeout on a dead device.
		go func() { _, _ = rc.Stop() }()
	}
}

// clearRemoteLocked forgets the Connect route and returns its client and its
// poller's stop channel for the caller to close. Caller holds mu.
func clearRemoteLocked() (rc *control.Client, stop chan struct{}) {
	rc, stop = remoteCli, remoteStop
	remoteCli, remoteStop, remoteSt, remoteAddr = nil, nil, control.State{}, ""
	return rc, stop
}

// ConnectedDevice returns the connected device's host:port ("" if local).
func ConnectedDevice() string {
	mu.Lock()
	defer mu.Unlock()
	return remoteAddr
}

// remoteLostAfter is how long a routed device may not answer before it shows as failed.
const remoteLostAfter = 5 * time.Second

// remoteLost marks the routed device rc as failed, once.
func remoteLost(rc *control.Client) {
	mu.Lock()
	changed := remoteCli == rc && remoteSt.State != "error"
	if changed {
		remoteSt.State = "error"
	}
	mu.Unlock()
	if changed {
		pdlog.Warn("connect: the device stopped answering")
		npUpdate()
	}
}

// remoteQuietCheck is how long a Connect device's event stream may stay silent before the
// device is asked whether it is still there (its keepalives come every 25 s, below this level).
const remoteQuietCheck = 30 * time.Second

// remotePoller follows the routed device's state until stopped, also syncing the engine's
// current track with the remote's: through the device's event stream, which sends a frame only
// when something changes (the position is counted here, remotePosition), else by asking once
// a second (a device without the stream, or while it reconnects).
func remotePoller(rc *control.Client, stop chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	lastOK := time.Now()
	for {
		if states, err := rc.Events(ctx); err == nil {
			quiet := time.NewTimer(remoteQuietCheck)
		stream:
			for {
				select {
				case st, ok := <-states:
					if !ok {
						break stream
					}
					lastOK = time.Now()
					applyRemoteStatus(rc, st)
					quiet.Reset(remoteQuietCheck)
				case <-quiet.C:
					if _, err := rc.Status(); err != nil {
						remoteLost(rc)
					} else {
						lastOK = time.Now()
					}
					quiet.Reset(remoteQuietCheck)
				}
			}
			quiet.Stop()
		}
		select {
		case <-stop:
			return
		case <-time.After(time.Second):
		}
		st, err := rc.Status()
		if err != nil {
			// A device gone for good shows as failed (no frozen "playing" position);
			// it comes back by itself when it answers again.
			if time.Since(lastOK) > remoteLostAfter {
				remoteLost(rc)
			}
			continue
		}
		lastOK = time.Now()
		applyRemoteStatus(rc, st)
	}
}

// applyRemoteStatus takes a state the routed device reported.
func applyRemoteStatus(rc *control.Client, st control.State) {
	mu.Lock()
	active := remoteCli == rc // still the active device?
	if active {
		// The remote plays single tracks we send and this device owns the queue. A remote
		// going playing -> stopped near the end bumps the finished counter to auto-advance;
		// the position guard ignores a mid-track stop.
		if remoteSt.State == "playing" && st.State == "stopped" &&
			remoteSt.DurationMS > 0 && remotePositionLocked() >= remoteSt.DurationMS-2000 {
			finished++
		}
		remoteSt, remoteAt = st, time.Now()
	}
	mu.Unlock()
	// A new track becomes the current one outside the lock (setCurrentTrack takes its own);
	// the same track again only refreshes now-playing.
	cur, _ := currentTrackSnapshot()
	if active && st.Track != nil && st.Track.ID != cur.ID {
		setCurrentTrack(remoteTrack(st.Track))
	} else if active {
		npUpdate()
	}
}

// remoteAt is when remoteSt was taken; mu guards it.
var remoteAt time.Time

// remotePositionLocked is the routed device's position now: what it last said, plus the time
// since while it plays, up to the track's end. Caller holds mu.
func remotePositionLocked() int64 {
	pos := remoteSt.PositionMS
	if remoteSt.State == "playing" && !remoteAt.IsZero() {
		pos += time.Since(remoteAt).Milliseconds()
		if remoteSt.DurationMS > 0 {
			pos = min(pos, remoteSt.DurationMS)
		}
	}
	return pos
}

// remotePosition is remotePositionLocked for a caller without mu.
func remotePosition() int64 {
	mu.Lock()
	defer mu.Unlock()
	return remotePositionLocked()
}

// setRemoteState caches a status returned by a command to rc, so the UI updates
// before the next poll, only while rc is the current remote client.
func setRemoteState(rc *control.Client, st control.State) {
	mu.Lock()
	if remoteCli != nil && remoteCli == rc {
		// A command's response may be the first to see the remote's track end (playing ->
		// stopped near the end), so bump finished here too; the next poll would only see
		// stopped -> stopped. The position guard ignores a user stop.
		if remoteSt.State == "playing" && st.State == "stopped" &&
			remoteSt.DurationMS > 0 && remotePositionLocked() >= remoteSt.DurationMS-2000 {
			finished++
		}
		remoteSt, remoteAt = st, time.Now()
	}
	mu.Unlock()
	npUpdate()
}

// remoteStateInt maps a control State string to the audio.State int the hosts use.
func remoteStateInt(s string) int {
	switch s {
	case "playing":
		return int(audio.Playing)
	case "paused":
		return int(audio.Paused)
	case "loading":
		return int(audio.Loading)
	case "error":
		return int(audio.Errored)
	default:
		return int(audio.Stopped)
	}
}

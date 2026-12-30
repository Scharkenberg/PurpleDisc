// Package engine is the Purple Disc engine hosted by corelib (C ABI) and mobile
// (gomobile): client, player, queue, media cache, history, control server, phone
// remote and Connect. The shells only convert arguments and results.
package engine

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/mediacache"
)

var errNotReady = errors.New("not logged in")

var (
	mu       sync.Mutex
	client   *deezer.Client
	player   *audio.Player
	finished int // bumped whenever a track ends naturally and the engine queue does not advance itself
)

// lastLoginKind records why the most recent Init failed (LoginErrorKind).
var lastLoginKind atomic.Int32

// loginNoAudio is the LoginErrorKind for a missing audio output device; Init
// sets it before any login.
const loginNoAudio = 4

// loginKind maps a Login error to the stable code the hosts branch on: 0 = ok,
// 1 = ARL expired/invalid (send to re-auth), 2 = no internet (show the
// No-Internet screen + Retry), 3 = other (generic failure).
func loginKind(err error) int32 {
	switch {
	case err == nil:
		return 0
	case deezer.IsNoNetwork(err):
		return 2
	case deezer.IsARLExpired(err):
		return 1
	default:
		return 3
	}
}

// Init logs in with arl and starts the engine services; the first call also cleans up
// leftovers and opens the player and media cache. Another account drops the Connect
// route and rebuilds the control server; a network failure turns offline mode on.
func Init(arl string) bool {
	forgetMarks() // another account's, or read before this login
	forgetLyrics()
	forgetOwn()
	// Login is a network round-trip (up to 30s): it runs beside the local setup (the player alone
	// takes 200 to 500 ms) and without holding mu, so it blocks no other engine call meanwhile.
	deezer.SetWebRelease(config.LoadWebRelease())
	c := deezer.New(arl)
	chooseProfile(c, arl) // the Family profile kept for this sign-in (family.go)
	loggedIn := make(chan error, 1)
	go func() { loggedIn <- profileLoginErr(arl, c.Login()) }()
	// One-time, non-network setup under the lock.
	mu.Lock()
	first := player == nil
	if first {
		audio.RemoveTempFiles() // stream files a crash left behind
		mediacache.RemoveOldCaches()
		config.TightenPermissions()
		p, err := audio.NewPlayer()
		if err != nil {
			mu.Unlock()
			lastLoginKind.Store(loginNoAudio)
			pdlog.Warn("audio output: %v", err)
			return false
		}
		player = p
		player.SetOnFinish(onNaturalFinish)
		player.SetOnListenEnd(listenEnded)
		player.OnStateChange(signalChange)
		preloads.Attach(p)
		applyPlayback(p, nil)
		p.SetBackground(inBackground.Load())
	}
	mu.Unlock()
	if first {
		// media.json with its defaults, there to edit after a first start.
		if err := config.EnsureMedia(); err != nil {
			pdlog.Warn("media.json: %v", err)
		}
		// The on-disk raw-stream cache (media.json: mediaCacheMB > 0, or anything pinned). A
		// cache failure is logged and playback runs uncached.
		if err := caches.Open(); err != nil {
			pdlog.Warn("media cache: %v", err)
		} else if caches.Current() != nil {
			pdlog.Info("media cache on (%d MB)", config.LoadMedia().MediaCacheMB)
		}
	}

	if err := <-loggedIn; err != nil {
		kind := loginKind(err)
		lastLoginKind.Store(kind)
		pdlog.Warn("login failed: %v", err)
		if kind == 2 && !offlineOn.Load() {
			offlineOn.Store(true)
			offlineAuto.Store(true)
			stopNetJobs()
			stopElsewhere()
		}
		return false
	}
	lastLoginKind.Store(0)
	signInMu.Lock()
	signInARL = arl
	signInMu.Unlock()
	if offlineAuto.Load() {
		offlineOn.Store(false)
		offlineAuto.Store(false)
	}
	rememberUser(c.UserID())
	defer restoreQueue(c.UserID())             // once the client is in place
	c.SetAdsDisabled(config.LoadAdsDisabled()) // free-tier ads opt-out (persisted)
	applyPlayback(nil, c)
	// Offline mode the host set stays on: nothing goes to the network until it ends.
	online := !offlineOn.Load()
	if online {
		go learnRelease(c)
	}
	// Another account: its queue is saved now, under its own name, before the client
	// changes; a save timer left running would write it under the new one.
	if prev := Client(); prev != nil && prev.UserID() != c.UserID() {
		saveQueueNow()
	}
	mu.Lock()
	// Another account: drop the Connect route, whose client carries the old
	// account's id.
	var stopRemote chan struct{}
	listenLog.SendEnded() // the listen that ended goes with the client that played it
	switched := client != nil && client.UserID() != c.UserID()
	if switched {
		_, stopRemote = clearRemoteLocked()
	}
	client = c
	mu.Unlock()
	if switched {
		forgetQueue() // the other account's queue; this one's is restored below
	}
	listenLog.Flush() // listens this account kept while offline, with its own client
	// The other accounts' fetches, after the client changed: none starts again
	// with the old one.
	dropJobs(func(j *offlineJob) bool { return j.user != c.UserID() })
	if stopRemote != nil {
		npUpdate()
		close(stopRemote)
	}
	resumeJobs() // pins a quit or a failure left half fetched

	pdlog.Info("logged in: %s (%s)", c.Account().Name, c.Account().Offer)
	// Start engine-hosted services (Discord RP + control API) once.
	startServices(c)
	// On a re-login, hand the control server the new client: a same-account
	// re-login swaps it into the running server, another account rebuilds the
	// server (startServices runs under a sync.Once and won't re-run).
	refreshControlServer(c)
	if online {
		watchElsewhere(c)
	}
	readFavorites()
	syncSmart()
	return true
}

// LoginErrorKind returns why the most recent Init failed: 0 = ok / logged in,
// 1 = ARL expired or invalid, 2 = no internet, 3 = other, 4 = no audio output
// device.
func LoginErrorKind() int { return int(lastLoginKind.Load()) }

// Logout ends the session: disconnects a Connect device, stops the live watch,
// playback and offline fetches, closes the control server and its advertiser, and
// forgets the client. The next Init restarts the services.
func Logout() { signOut(false) }

// signOut is Logout; samePerson keeps the pairings for the sign-in that follows, a switch
// to another Family profile of the same one.
func signOut(samePerson bool) {
	// The playing track goes to the local history and the listen log first, as Stop does,
	// while the session (and its private mode) is still the one that played it.
	saveQueueNow() // the account's queue, before its client goes
	withPlayer(func(p *audio.Player) { noteTrackTransition(p); p.Stop() })
	listenLog.SendEnded() // with the client still there
	privateOn.Store(false)
	signInMu.Lock()
	signInARL = ""
	signInMu.Unlock()
	forgetFavorites()
	forgetLists()
	forgetLyrics()
	forgetOwn()
	DisconnectDevice()
	if !samePerson {
		control.ForgetPeers() // the sessions other devices gave this account
		paired.Clear()        // and those it gave them
	}
	stopElsewhere()
	forgetMarks()
	ctrlMu.Lock()
	webRemotePrev = nil
	connectHost = false
	rebuildControlServer(control.Config{}, nil)
	ctrlMu.Unlock()
	mu.Lock()
	client = nil
	servicesOnce = sync.Once{} // startServices runs again on the next Init
	oldDP := dp                // its own presence and IPC connection, closed here
	dp = nil
	mu.Unlock()
	if oldDP != nil {
		oldDP.Close()
	}
	forgetQueue()                                    // after the client went: a late write finds no account
	dropJobs(func(*offlineJob) bool { return true }) // after the client went: none starts again with it
	cancelDownloads()
}

// Shutdown ends the services of a host process that exits: the live watch, the control server
// and its advertiser, Discord's presence. The account stays signed in for the next start.
func Shutdown() {
	saveQueueNow()
	stopElsewhere()
	ctrlMu.Lock()
	rebuildControlServer(control.Config{}, nil)
	ctrlMu.Unlock()
	mu.Lock()
	p := dp
	mu.Unlock()
	if p != nil {
		p.Close()
	}
}

// SessionExpired reports that Deezer refused the signed-in account's ARL since
// it signed in (a call's re-login failed): only a new sign-in brings the
// session back. ARLs are not renewed by use; Deezer ends them itself.
func SessionExpired() bool {
	c := Client()
	return c != nil && c.Refused()
}

// Client returns the logged-in client, nil before Init succeeded.
func Client() *deezer.Client {
	mu.Lock()
	defer mu.Unlock()
	return client
}

// inBackground is what the host last said of its window (SetBackground).
var inBackground atomic.Bool

// SetBackground tells the engine whether the app is out of sight (a hidden or minimized window,
// an app in the background). The player then renders the audio a few seconds ahead, which the
// device plays without entering the engine at every callback (audio.Player.SetBackground), and
// the engine runs its goroutines on one thread: a download, its decoder and the player hand work
// to each other on it instead of waking idle threads, and nothing it does then needs more. In
// sight it gets them all back.
func SetBackground(on bool) {
	if inBackground.Swap(on) == on {
		return
	}
	if on {
		runtime.GOMAXPROCS(1)
	} else {
		runtime.SetDefaultGOMAXPROCS()
	}
	if p := Player(); p != nil {
		p.SetBackground(on)
	}
	kickLive()
	if !on {
		wakeElsewhere() // reads another session's play again, which it skipped out of sight
	}
}

// Player returns the player, nil before Init made one.
func Player() *audio.Player {
	mu.Lock()
	defer mu.Unlock()
	return player
}

func withPlayer(fn func(*audio.Player)) {
	if p := Player(); p != nil {
		fn(p)
	}
}

// Caches is the media cache host (size, folder, maximum age, stats, clear).
func Caches() *mediacache.Host { return caches }

// DownloadDir is the download folder: the environment's, the saved one, or the default.
func DownloadDir() string { return config.LoadDownloadDir() }

// SetDownloadDir saves the download folder ("" the default again), made whole first ("~" and a
// relative path from the home folder). A path that is a file, not a folder, is refused; a
// folder that does not exist yet is made by the first download.
func SetDownloadDir(path string) error {
	p := config.ExpandDir(path)
	if p != "" {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return errors.New(i18n.Tf("%s is not a folder", p))
		}
	}
	return config.SaveDownloadDir(p)
}

// MediaCacheMB is the stream cache's budget in MB (0: off, the default).
func MediaCacheMB() int { return config.LoadMedia().MediaCacheMB }

// MediaCacheMaxAgeDays is how many days a cached track may go unplayed (0: any age).
func MediaCacheMaxAgeDays() int { return config.LoadMedia().MediaCacheMaxAgeDays }

// ---- playback ----

// PlayResult is what Play and PlayEpisode report.
type PlayResult int

const (
	// PlayFailed: the play could not start; the player's LastError says why.
	PlayFailed PlayResult = 0
	// PlayStarted: the play started.
	PlayStarted PlayResult = 1
	// PlaySuperseded: a newer play claimed the player before this one started;
	// nothing failed and no error is set.
	PlaySuperseded PlayResult = 2
)

// startResult is the PlayResult of startPlay's err.
func startResult(err error) PlayResult {
	switch {
	case err == nil:
		return PlayStarted
	case errors.Is(err, errSuperseded):
		return PlaySuperseded
	default:
		return PlayFailed
	}
}

// Play plays a track locally or on the routed Connect device; durationMS is the known
// length (0 unknown). A newer play wins (PlaySuperseded). Without a client only pinned
// or cached tracks play; on failure the player's LastError says why.
func Play(id string, durationMS int64) PlayResult {
	// A fresh user play supersedes any in-flight resolve (newest wins) and holds
	// off the engine's auto-advance while it resolves.
	seq, done := plays.beginUser()
	defer done()
	// Purple Disc Connect: when a device is selected, play there instead.
	if rc := routedRemote(); rc != nil {
		st, err := rc.PlayTrack(id)
		if err != nil {
			return PlayFailed
		}
		setRemoteState(rc, st)
		return PlayStarted
	}
	p := Player()
	if p == nil {
		return PlayFailed
	}
	c := netClient()
	plan, err := preparePlan(c, id)
	if err != nil {
		if plays.superseded(seq) {
			return PlaySuperseded
		}
		p.SetError(err)
		return PlayFailed
	}
	// Track the playing track for Discord RP and remote status. A cache-sourced plan has
	// no metadata (unless pinned), so title, artist and album are filled in asynchronously.
	t := plan.Track
	if t.ID == "" {
		t = deezer.Track{ID: id, DurationMS: durationMS}
	}
	var gen uint64
	if r := startResult(startPlay(p, plan, durationMS, seq, func() { gen = setCurrentTrack(t) })); r != PlayStarted {
		return r
	}
	if c == nil {
		return PlayStarted
	}
	if plan.Track.ID == "" {
		go fetchTrackMeta(c, id, gen)
	}
	return PlayStarted
}

// PlayEpisode plays a podcast episode (unencrypted) at the episode speed, from its
// bookmark unless heard. It is the current track at once; title, podcast name and
// artwork follow asynchronously. Reports as Play does.
func PlayEpisode(id string, durationMS int64) PlayResult {
	seq, done := plays.beginUser() // as in Play
	defer done()
	p := Player()
	if p == nil {
		return PlayFailed
	}
	// Episodes play here only: a Connect device takes tracks and stations, and a local
	// episode under a routed session would play beside it with the controls on the device.
	if routedRemote() != nil {
		p.SetError(errEpisodeRouted)
		return PlayFailed
	}
	t := deezer.Track{ID: id, DurationMS: durationMS, Episode: true}
	resolved, err := startEpisode(p, t, seq, true)
	switch {
	case err == nil:
		return PlayStarted
	case plays.superseded(seq):
		return PlaySuperseded
	case !resolved:
		p.SetError(err)
		return PlayFailed
	}
	return startResult(err)
}

// startEpisode resolves episode t's stream and starts it as play seq at its bookmark (unheard)
// and the episode speed; the listen is recorded as an episode, so history replays it as one.
// resolved is false when the stream could not be had (offline, Deezer refused).
func startEpisode(p *audio.Player, t deezer.Track, seq uint64, alone bool) (resolved bool, err error) {
	c, err := Online()
	if err != nil {
		return false, err
	}
	bookmark := make(chan deezer.EpisodeBookmark, 1)
	go func() { bookmark <- episodeMark(t.ID) }()
	plan, err := c.PodcastEpisodeStream(t.ID)
	if err != nil {
		pdlog.Warn("episode %s: %v", t.ID, err)
		return false, err
	}
	b := <-bookmark
	var gen uint64
	// Played alone, the episode becomes the queue (as a track played alone does) only once
	// it starts: a failed resolve or start leaves the user's queue as it was.
	if err := startPlay(p, plan, t.DurationMS, seq, func() {
		if alone {
			queueMu.Lock()
			engineQ.Set([]deezer.Track{t}, 0)
			queueMu.Unlock()
		}
		gen = setCurrentEpisode(t)
	}); err != nil {
		return true, err
	}
	notifyControlState()
	if b.OffsetS > 0 && !b.Heard {
		p.SeekMS(int64(b.OffsetS) * 1000)
	}
	p.SetSpeed(PlaybackSpeed())
	go fetchEpisodeMeta(c, t.ID, gen)
	return true, nil
}

// Pause pauses playback (on the routed device while it plays).
func Pause() {
	if rc := routedRemote(); rc != nil {
		if remoteSnapshot().State == "playing" {
			if st, err := rc.PlayPause(); err == nil {
				setRemoteState(rc, st)
			}
		}
		return
	}
	withPlayerNotify(func(p *audio.Player) { p.Pause() })
}

// Resume resumes playback (on the routed device while it is paused); a local
// resume is announced to the account's other sessions (announceLocal).
func Resume() {
	if rc := routedRemote(); rc != nil {
		if remoteSnapshot().State == "paused" {
			if st, err := rc.PlayPause(); err == nil {
				setRemoteState(rc, st)
			}
		}
		return
	}
	withPlayerNotify(func(p *audio.Player) { p.Resume(); announceIfPlaying(p) })
}

// TogglePause flips Playing and Paused only (a local resume is announced, as
// in Resume); from Stopped or Errored the host plays again.
func TogglePause() {
	if rc := routedRemote(); rc != nil {
		if st, err := rc.PlayPause(); err == nil {
			setRemoteState(rc, st)
		}
		return
	}
	withPlayerNotify(func(p *audio.Player) { p.TogglePause(); announceIfPlaying(p) })
}

// Stop stops playback, recording the listen so far.
func Stop() {
	if rc := routedRemote(); rc != nil {
		if st, err := rc.Stop(); err == nil {
			setRemoteState(rc, st)
		}
		return
	}
	// Record the in-progress listen before halting: the next Play sees the
	// player Stopped and skips recording, so this is the only chance.
	withPlayerNotify(func(p *audio.Player) { noteTrackTransition(p); p.Stop() })
}

// Seek jumps to ms in the current track.
func Seek(ms int64) {
	if refusedNow(ActSeek) {
		return // a station has no position
	}
	if rc := routedRemote(); rc != nil {
		if st, err := rc.SeekMS(ms); err == nil {
			setRemoteState(rc, st)
		}
		return
	}
	withPlayerNotify(func(p *audio.Player) { p.SeekMS(ms) })
}

// SetVolume sets the volume (0..1).
func SetVolume(v float64) {
	if rc := routedRemote(); rc != nil {
		if st, err := rc.SetVolume(v); err == nil {
			setRemoteState(rc, st)
		}
		return
	}
	withPlayerNotify(func(p *audio.Player) { p.SetVolume(v) })
	saveVolumeSoon()
}

// volumeSave writes the player's volume a second after the last change: a drag sets it many
// times a second.
var volumeSave struct {
	sync.Mutex
	timer *time.Timer
}

func saveVolumeSoon() {
	volumeSave.Lock()
	defer volumeSave.Unlock()
	if volumeSave.timer != nil {
		volumeSave.timer.Reset(time.Second)
		return
	}
	volumeSave.timer = time.AfterFunc(time.Second, func() {
		volumeSave.Lock()
		volumeSave.timer = nil
		volumeSave.Unlock()
		v := 1.0
		withPlayer(func(p *audio.Player) { v = p.Volume() })
		savePlayback(func(pb *config.Playback) { pb.Volume = &v })
	})
}

// Volume returns the volume (0..1; 1 before Init).
func Volume() float64 {
	if routedRemote() != nil {
		return remoteSnapshot().Volume
	}
	v := 1.0
	withPlayer(func(p *audio.Player) { v = p.Volume() })
	return v
}

// State returns the playback state as an audio.State int.
func State() int {
	if routedRemote() != nil {
		return remoteStateInt(remoteSnapshot().State)
	}
	v := 0
	withPlayer(func(p *audio.Player) { v = int(p.State()) })
	// The engine is starting the next track by itself: a host polling now sees it loading
	// and keeps its quick cadence instead of backing off as if playback had ended.
	if v == int(audio.Stopped) && advancingNow.Load() > 0 {
		v = int(audio.Loading)
	}
	return v
}

// PositionMS returns the playback position.
func PositionMS() int64 {
	if routedRemote() != nil {
		return remotePosition()
	}
	var v int64
	withPlayer(func(p *audio.Player) { v = p.PositionMS() })
	return v
}

// DurationMS returns the playing track's length: the player's, else (a play
// started without one) the current track's once its metadata has arrived.
func DurationMS() int64 {
	if routedRemote() != nil {
		return remoteSnapshot().DurationMS
	}
	var v int64
	withPlayer(func(p *audio.Player) { v = p.DurationMS() })
	if v == 0 {
		v = currentTrack().DurationMS
	}
	return v
}

// Format returns a label of the current stream's format ("FLAC · lossless",
// "MP3 · 320 kbps"), "" when nothing plays.
func Format() string {
	if routedRemote() != nil {
		return formatText(remoteSnapshot().Format)
	}
	f := ""
	withPlayer(func(p *audio.Player) { f = p.Format() })
	return formatText(f)
}

// FormatChip is the chip every app shows for the playing stream: its codec ("MP3", "FLAC",
// "AAC"), "" when nothing plays. Its panel (Details) has the rest.
func FormatChip() string { return chipOf(Format()) }

// chipOf is a format label's chip: the codec before the first " · ".
func chipOf(label string) string {
	c, _, _ := strings.Cut(label, " · ")
	return c
}

// FormatDetails is what a host's format panel shows, each fact once: the stream as it plays
// (its profile where the decoder names one, and its bitrate), what else the decoder found, and
// the quality setting only where it says something the stream does not: a track below it (one
// Deezer has in no higher quality). A station's stream is its own, so the setting is not shown
// for it, nor is LIVE, which the player already shows.
type FormatDetails struct {
	Label   string `json:"label"`   // "MP3 · 320 kbps", "HE-AAC v2 · 48 kbps"; "" when nothing plays
	Codec   string `json:"codec"`   // "MP3", "FLAC", "AAC": what a chip shows
	Detail  string `json:"detail"`  // "44.1 kHz · 16-bit"; "" before the decoder started or when routed
	Setting string `json:"setting"` // the quality setting when a track plays below it: "FLAC · lossless"
	Preview bool   `json:"preview,omitempty"`
	// Output is "exclusive" or "shared" while exclusive mode is on: what the device opened in.
	Output string `json:"output,omitempty"`
}

// Details reads FormatDetails; hosts call it when their panel opens.
func Details() FormatDetails {
	var s audio.StreamInfo
	live, preview, want, refused := false, false, false, false
	if routedRemote() == nil {
		withPlayer(func(p *audio.Player) {
			s, live, preview = p.Stream(), p.IsLive(), p.IsPreview()
			want, refused = p.Exclusive()
		})
	}
	// An episode has one stream whatever the quality setting: no Setting line, as for a station.
	if _, kind := currentTrackSnapshot(); kind == history.KindEpisode {
		live = true
	}
	d := detailsOf(Format(), formatText([]string{"MP3_128", "MP3_320", "FLAC"}[min(max(Quality(), 0), 2)]), s, live, preview)
	if want && d.Label != "" {
		d.Output = "exclusive"
		if refused {
			d.Output = "shared"
		}
	}
	return d
}

// detailsOf is FormatDetails of a stream labelled format ("AAC · 48 kbps") at the quality
// setting, with what its decoder found.
func detailsOf(format, setting string, s audio.StreamInfo, live, preview bool) FormatDetails {
	d := FormatDetails{Label: format, Codec: chipOf(format), Detail: streamDetail(s), Preview: preview}
	// "AAC · 48 kbps" with the profile known reads "HE-AAC v2 · 48 kbps".
	if s.Profile != "" && d.Codec != "" {
		d.Label = s.Profile + strings.TrimPrefix(format, d.Codec)
	}
	if format != "" && !live && setting != format {
		d.Setting = setting
	}
	return d
}

// streamDetail is "44.1 kHz · 16-bit" ("48 kHz" for MP3); "" when unknown. The profile is in
// the label.
func streamDetail(s audio.StreamInfo) string {
	if s.SampleRate <= 0 {
		return ""
	}
	out := strconv.FormatFloat(float64(s.SampleRate)/1000, 'f', -1, 64) + " kHz"
	if s.Bits > 0 {
		out += " · " + strconv.Itoa(s.Bits) + "-bit"
	}
	return out
}

// SetSleepTimer arms the sleep timer: pause after minutes (with a fade-out),
// or when the current track ends with endOfTrack (minutes ignored). minutes
// <= 0 without endOfTrack cancels it.
func SetSleepTimer(minutes int, endOfTrack bool) {
	withPlayerNotify(func(p *audio.Player) {
		p.SetSleepTimer(time.Duration(minutes)*time.Minute, endOfTrack)
	})
}

// CancelSleepTimer disarms the sleep timer.
func CancelSleepTimer() { withPlayerNotify(func(p *audio.Player) { p.CancelSleepTimer() }) }

// FinishedCount returns a count, never decreasing, of the natural finishes the
// host advances its own queue on: every one with SetHostAdvances, else those
// of tracks the engine queue does not advance itself.
func FinishedCount() int {
	mu.Lock()
	defer mu.Unlock()
	return finished
}

// FinishedState returns FinishedCount and State, the count read first.
func FinishedState() (finishedCount, state int) {
	finishedCount = FinishedCount()
	return finishedCount, State()
}

// IsPreview reports whether the current track is Deezer's 30-second preview
// (the free-account fallback) rather than the full stream.
func IsPreview() bool {
	p := Player()
	return p != nil && p.IsPreview()
}

// Preload records the track to follow the current one (gapless or crossfade); it is
// fetched once max(30 s, crossfade + 20 s) remain. A new request replaces it;
// durationMS 0 takes the queue's length. No-op when routed.
func Preload(id string, durationMS int64) {
	if routedRemote() != nil || refusedStation(id) || refusedNow(ActQueue) {
		return // remote playback: nothing to preload locally; a station is never preloaded, nor anything after one
	}
	if durationMS == 0 {
		durationMS = queuedDurationMS(id)
	}
	preloads.Request(id, durationMS)
}

// ClearPreload discards the recorded and the preloaded next track. Call it when the
// upcoming track changes, so a stale preload is not swapped in.
func ClearPreload() { preloads.Clear() }

// PreloadNext records the engine queue's next row to follow the playing song: nothing for a
// station or an episode, or when the next row depends on chance (shuffle).
func PreloadNext() {
	if _, kind := currentTrackSnapshot(); kind != "" {
		return
	}
	queueMu.Lock()
	t, ok := engineQ.PeekNext()
	queueMu.Unlock()
	if ok && !t.Live {
		Preload(t.ID, t.DurationMS)
	}
}

// autoPreload arms the queue's next row when the player swaps tracks seamlessly (gapless or
// crossfade): after each start and each edit of what follows, so no host has to ask.
func autoPreload() {
	if Gapless() || CrossfadeMS() > 0 {
		PreloadNext()
	}
}

// queuedDurationMS looks a track's duration up in the engine queue (0 when
// absent).
func queuedDurationMS(id string) int64 {
	queueMu.Lock()
	defer queueMu.Unlock()
	for _, t := range engineQ.Tracks() {
		if t.ID == id {
			return t.DurationMS
		}
	}
	return 0
}

// ---- equalizer + mono downmix ----

// EQState is the full equalizer snapshot shared by every host: the current
// settings plus the engine's band and preset tables, so no host hardcodes them.
type EQState struct {
	Enabled  bool      `json:"enabled"`
	Mono     bool      `json:"mono"`
	PreampDB float64   `json:"preampDb"`
	GainsDB  []float64 `json:"gainsDb"`
	Preset   string    `json:"preset"`
	Bands    []float64 `json:"bands"`
	Presets  []string  `json:"presets"`
}

// EQ returns the equalizer state; before Init made the player, ok is false and the state is the
// flat one, with every list present.
func EQ() (st EQState, ok bool) {
	p := Player()
	if p == nil {
		return EQState{GainsDB: make([]float64, len(audio.EQBands())), Preset: "flat", Bands: audio.EQBands(), Presets: audio.EQPresetNames}, false
	}
	return EQState{
		Enabled:  p.EQEnabled(),
		Mono:     p.MonoDownmix(),
		PreampDB: p.EQPreampDB(),
		GainsDB:  p.EQGains(),
		Preset:   p.EQPreset(),
		Bands:    p.EQBands(),
		Presets:  audio.EQPresetNames,
	}, true
}

// SetEQJSON applies a partial EQ update (optional keys enabled, mono, preampDb,
// gainsDb, preset, band). It returns false when js does not parse, there is no player,
// or a key fails to apply.
func SetEQJSON(js string) bool {
	var req struct {
		Enabled  *bool      `json:"enabled"`
		Mono     *bool      `json:"mono"`
		PreampDB *float64   `json:"preampDb"`
		GainsDB  *[]float64 `json:"gainsDb"`
		Preset   *string    `json:"preset"`
		Band     *struct {
			Index  int     `json:"index"`
			GainDB float64 `json:"gainDb"`
		} `json:"band"`
	}
	if err := json.Unmarshal([]byte(js), &req); err != nil {
		return false
	}
	p := Player()
	if p == nil {
		return false
	}
	ok := true
	if req.Enabled != nil {
		p.SetEQEnabled(*req.Enabled)
	}
	if req.Mono != nil {
		p.SetMonoDownmix(*req.Mono)
	}
	if req.PreampDB != nil {
		p.SetEQPreamp(*req.PreampDB)
	}
	if req.Preset != nil && p.SetEQPreset(*req.Preset) != nil {
		ok = false
	}
	if req.GainsDB != nil && p.SetEQGains(*req.GainsDB) != nil {
		ok = false
	}
	if req.Band != nil && p.SetEQGain(req.Band.Index, req.Band.GainDB) != nil {
		ok = false
	}
	return ok
}

// LastError is why the last play stopped, "" when nothing failed (here; a routed device keeps
// its own).
func LastError() string {
	s := ""
	withPlayer(func(p *audio.Player) { s = p.LastError() })
	return s
}

// SleepActive reports a sleep timer set; SleepEndOfTrack that it stops at the track's end;
// SleepRemainingMS what is left of a timed one.
func SleepActive() bool {
	on := false
	withPlayer(func(p *audio.Player) { on = p.SleepActive() })
	return on
}

func SleepEndOfTrack() bool {
	on := false
	withPlayer(func(p *audio.Player) { on = p.SleepEndOfTrack() })
	return on
}

func SleepRemainingMS() int64 {
	var ms int64
	withPlayer(func(p *audio.Player) { ms = p.SleepRemainingMS() })
	return ms
}

var errNoOutput = errors.New("no audio output")

// AudioDevices is the output devices this machine has.
func AudioDevices() ([]audio.Device, error) {
	p := Player()
	if p == nil {
		return nil, errNoOutput
	}
	return p.Devices()
}

// SetAudioDevice moves the output to device id ("" the system's default).
func SetAudioDevice(id string) error {
	p := Player()
	if p == nil {
		return errNoOutput
	}
	return p.SetDevice(id)
}

// CurrentAudioDevice is the output device in use, "" the system's default.
func CurrentAudioDevice() string {
	s := ""
	withPlayer(func(p *audio.Player) { s = p.CurrentDevice() })
	return s
}

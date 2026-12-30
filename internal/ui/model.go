// Package ui is the Bubble Tea terminal app for Purple Disc, a host of the engine: a
// menu/list browser with an always-visible now-playing footer. Network calls run as tea.Cmds.
package ui

import (
	"image"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/mpris"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// screen is the current top-level view.
type screen int

const (
	screenLoading screen = iota
	screenMenu
	screenList
	screenSearch
	screenNowPlaying
	screenCredits
	screenQueue
	screenLyrics
	screenHelp
	screenDevices
	screenRemote         // Connect: the devices found, and the one playback is routed to
	screenRemoteInput    // Connect: type a device's address by hand
	screenWebRemote      // phone web remote: QR + pairing code
	screenNoInternet     // transport-level connectivity loss: offer retry, don't log out
	screenPlaylistPick   // add-to-playlist picker (borrows m.list like the device picker)
	screenPlaylistPrompt // playlist title input (create / rename)
	screenSettings       // the settings list (see settings.go)
)

// plPromptKind says what the playlist-title prompt (screenPlaylistPrompt) is for.
type plPromptKind int

const (
	plNone            plPromptKind = iota
	plCreateWithTrack              // "New playlist…" from the add-to-playlist picker
	plCreateEmpty                  // 'N' on the playlists screen
	plRename                       // 'R' on the playlists screen
	plFilter                       // ctrl+f on a track list: the engine's filter (filterList)
	plScrobble                     // ListenBrainz's user token (settings)
	plDownloadDir                  // the folder downloads are saved to (settings)
	plJoinGroup                    // a Music Together group's link
	plDescribe                     // an own playlist's description (the actions picker)
	plSaveQueue                    // the title of a playlist made from the queue (S on the queue)
	plCacheDir                     // the stream cache's folder (settings)
	plSwitchAccount                // another account's ARL (settings)
	plImportCSV                    // the CSV file a playlist is made of ('I' on the playlists screen)
)

// Model is the root Bubble Tea model.
type Model struct {
	arl string // signs in (engine.Init)
	ev  engineView

	screen     screen
	prevScreen screen // to restore after now-playing / credits
	list       list.Model
	search     textinput.Model
	spinner    spinner.Model
	status     string // transient status / error line
	statusSeq  int    // counts status changes; an expiry for an older one does nothing
	// The playback another player of the account announced (engine.ElsewhereJSON), read
	// again when its version moves: what plays there and until when (unix ms).
	elseVer   int64
	elseTrack string
	elseID    string // the track playing there, which space takes over
	elseUntil int64
	theme     int  // index in palettes
	lightBg   bool // the terminal's background is light: the palettes' light variant
	sideFocus bool // the sidebar has the keyboard (tab)
	sideSel   int  // the sidebar's cursor (an index in sideEntries)
	sideAt    int  // the sidebar entry last opened, marked
	// The cover of the album or playlist shown (collhead.go): for which list, and drawn.
	collImg image.Image
	collFor string
	collArt string
	// compactHead: the header is its one-line form (a short window).
	compactHead bool
	// twoLine: the list's rows take two lines (framed albums, playlists, artists, ...).
	twoLine bool
	// The progress' blend from the accent to the tint (frame.go), for which pair.
	blend    []lipgloss.Style
	blendKey string
	// The page a picker opens over (its lines, plain, and its title), shown dimmed under it.
	under      []string
	underTitle string
	// The page last drawn and its title, for a picker to open over (capturePage).
	lastBody  []string
	lastTitle string
	// The progress' partial cells and track (frame.go), made with the blend.
	blendOn    []lipgloss.Style
	blendTrack lipgloss.Style
	// tilesFor: the plays Home's tiles' covers were asked for (their count and the newest);
	// homeFor: what Home's rows were made for (homeSig).
	tilesFor, homeFor string
	remoteRead        time.Time // when the web remote was last read (refresh)
	// The sidebar's entries, made again only when the language changes.
	sideCache []sideEntry
	sideLang  string
	pins      []deezer.SearchHistoryItem // what the account pinned to Home, for the sidebar
	// rowsMemo: what the list holds, kept while its rows are the same (layout reads it per frame).
	rowsMemo rowsMemo
	// Home's tiles' covers by address (nil while on their way) and drawn.
	tileImg    map[string]image.Image
	tileArt    map[string]string
	helpOffset int  // first keybinding shown on the scrollable help screen
	loading    bool // a network request is in flight
	sr         bool // screen-reader mode: a short plain-text frame (see screenreader.go)
	width      int
	height     int
	labels     struct { // labelWidths' answer for the list it measured
		first *list.Item
		n     int
		w     [2]int
	}

	// artwork for the current track
	curImg      image.Image
	curImgTrack string
	covers      map[[2]int]string // the cover rendered per size (see coverAt)
	tint        hexCol            // the cover's lifted mean color, "" before a render

	// browse holds the tracks of the list currently being browsed (album, liked songs,
	// search results, episodes). It becomes the engine queue only on an explicit play (see
	// activate), so browsing never clobbers the queue; browseCtx is its name for the listen log.
	browse    []deezer.Track
	browseCtx listens.Context

	// The episodes of a show playing: the one list the app keeps itself.
	episodeMode bool
	episodes    []deezer.Track
	epAt        int
	epFinished  int // the engine's FinishedCount when the episode started

	// device-picker snapshot: the list the picker temporarily replaced, restored
	// when the picker closes (the picker reuses m.list).
	devSavedItems []list.Item
	devSavedTitle string
	devSavedIndex int
	// The row the actions picker (.) acts on, its place, its list and an own playlist's details.
	pickRow     row
	pickIndex   int
	pickList    string
	pickDetails deezer.PlaylistDetails
	libRows     []list.Item // a favorites list's rows as read, for its filter and sort
	lastSearch  *searchMsg  // the search results shown, for F's kinds
	saveARL     bool        // Switch account: the new ARL is saved once it signs in
	searchKind  int         // an index in searchKinds
	// The list's engine key, title, filter and sort a picker borrowed the list from.
	devSavedKey, devSavedListTitle, devSavedFilter, devSavedSort string

	// lyrics for the current track (lazily fetched on the lyrics screen)
	lyrics      *deezer.Lyrics
	lyricsNote  string // under the lyrics: why there are none, or their source
	lyricsTrack string

	recent []history.Entry // the latest plays, for the idle side panel

	acct          deezer.Account // logged-in plan + entitlements
	searchPodcast bool           // search screen is in podcast mode
	searchReturn  screen         // screen restored when search is canceled
	searchHist    []string       // the account's recent queries, newest first (Up/Down in search)
	searchHistAt  int            // the query shown from searchHist, -1 for the typed one
	sleepStep     int            // sleep-timer cycle position (see cycleSleepTimer)
	dlJob         int64          // the engine download job the footer follows (D)

	// library write-ops state (add-to-playlist, playlist CRUD)
	ownPlaylists   bool         // current screenList shows the user's own playlists (enables N/R/X)
	pickTrack      deezer.Track // track pending add-to-playlist
	pickFrom       *row         // album or playlist row pending add-to-playlist (else the track)
	plPrompt       plPromptKind // what the playlist-title prompt is for
	plTarget       deezer.Playlist
	plConfirm      bool             // 'X' delete confirmation pending (y/n)
	cleanup        *cleanupAsk      // a playlist's clean-up waiting for y/n
	changeGen      int64            // the engine's change generation the last wait returned
	signOutConfirm bool             // Sign out device awaiting y/n
	profiles       []deezer.Profile // the Family plan's members; nil without one
	clearConfirm   bool             // Clear queue awaiting y/n
	signedOut      bool             // the program ended by signing out
	plReturn       screen           // screen restored when the title prompt closes
	// The track list shown as the engine keeps it (listKey, "" for none), its title, and the
	// filter and sort over it (ctrl+f, o).
	listKey, listTitle, filterText, sortKey string

	queueSel     int // queue-view cursor (row navigation on the 'u' screen)
	lyricsOffset int // manual wheel-scroll offset for plain (unsynced) lyrics

	nav      int  // navigation generation; results of older requests are dropped (navCmd)
	navReq   int  // generation of the latest navCmd request
	spinning bool // a spinner tick is scheduled
	ticking  bool // a UI tick is scheduled

	shutDown bool // Shutdown has run

	// pageArtist is the artist whose page screenList shows ("" ID for other lists), the
	// seed for the 'm' radio key when no track or artist row is selected.
	pageArtist deezer.ArtistInfo

	// GitHub release check (see updatecheck.go / internal/update). The startup check is
	// silent unless a newer version is found; a manual re-check (About screen) surfaces
	// feedback via m.status.
	updateInfo     update.Info
	updateChecking bool // manual re-check in flight
	updateChecked  bool // at least one check (startup or manual) has completed

	media mpris.Controller // OS media controls (MPRIS on Linux, no-op elsewhere)

	// phone web remote and control API, as the engine has them (webremote.go)
	webRemote     webRemoteState
	ctrlEditToken bool // Web Remote screen: editing the control-API token
	// pairAddr, pairName: the device whose pairing code the address entry's screen asks
	// for; "" while it asks for an address.
	pairAddr, pairName string

	// Home's news (discover.go): the notifications since the last look, the newest month
	// while it is unlocked and not opened, whether there is a My Deezer Year story, the
	// AI-music filter (nil unknown).
	unseen   int
	month    *deezer.MonthRecap
	recap    bool
	deck     *deck // My Deezer Year's deck while it shows
	aiFilter *bool

	tuneFlow, tuneTitle string        // the Flow whose genres show
	leaveGroup          *deezer.Group // the group to leave, awaiting y/n
}

// mediaCmdMsg is a media-key/overlay command received from the desktop.
type mediaCmdMsg struct {
	kind string // "playpause" | "next" | "prev" | "stop" | "seek" | "setpos"
	arg  int64  // microseconds for seek/setpos
}

// StartMedia wires OS media controls (MPRIS) to the running program. Commands
// from the desktop are delivered as mediaCmdMsg via the program's Send so they
// run on the Bubble Tea update loop. Call after tea.NewProgram, before Run.
func (m *Model) StartMedia(send func(tea.Msg)) {
	m.media = mpris.New(mpris.Commands{
		PlayPause:   func() { send(mediaCmdMsg{kind: "playpause"}) },
		Next:        func() { send(mediaCmdMsg{kind: "next"}) },
		Prev:        func() { send(mediaCmdMsg{kind: "prev"}) },
		Stop:        func() { send(mediaCmdMsg{kind: "stop"}) },
		Seek:        func(us int64) { send(mediaCmdMsg{kind: "seek", arg: us}) },
		SetPosition: func(us int64) { send(mediaCmdMsg{kind: "setpos", arg: us}) },
	})
}

// publishMedia pushes the now-playing state to the desktop.
func (m *Model) publishMedia() {
	if m.media == nil {
		return
	}
	var s mpris.State
	switch m.ev.state {
	case audio.Playing, audio.Loading: // loading: the next song starting
		s.Status = "Playing"
	case audio.Paused:
		s.Status = "Paused"
	default:
		s.Status = "Stopped"
	}
	if t := m.ev.np; m.ev.npOK {
		s.TrackID, s.Title, s.Artist, s.Album = t.ID, t.Name, t.ArtistLine, t.AlbumName
		s.ArtURL, s.LengthUS = t.ArtworkURL, t.DurationMS*1000
		if t.Live {
			s.Album, s.LengthUS, s.Live = t.Station, 0, true
		}
	}
	s.PositionUS = m.ev.posMS * 1000
	m.media.Update(s)
}

// sleepMinutes maps the sleep-timer cycle step to a duration (0 = off, -1 slot
// used for end-of-track). Steps: off → 5 → 10 → 20 → 30 → 45 → 60 → end-of-track → off.
var sleepMinutes = ints(engine.Choices("sleep"))

// ints is the engine's choice values as whole numbers.
func ints(fs []float64) []int {
	out := make([]int, len(fs))
	for i, f := range fs {
		out[i] = int(f)
	}
	return out
}

// cycleSleepTimer advances the sleep-timer selection and gives it to the engine.
func (m *Model) cycleSleepTimer() {
	if !m.ev.sleepOn { // a timer that fired or was cancelled elsewhere: start from "off" again
		m.sleepStep = 0
	}
	m.sleepStep = (m.sleepStep + 1) % len(sleepMinutes)
	switch mins := sleepMinutes[m.sleepStep]; {
	case mins == 0:
		engine.CancelSleepTimer()
	case mins < 0:
		engine.SetSleepTimer(0, true) // end-of-track
	default:
		engine.SetSleepTimer(mins, false)
	}
	m.ev.read = false
	m.refresh()
}

// sleepStatus renders a human-readable sleep-timer status line.
func (m *Model) sleepStatus() string {
	v := &m.ev
	if !v.sleepOn {
		return i18n.T("Sleep timer off")
	}
	if v.sleepEOT {
		return i18n.T("Sleep: at end of track")
	}
	rem := v.sleepLeftMS / 1000
	if rem >= 60 {
		return i18n.Tf("Sleep: pausing in %d min", int((rem+59)/60))
	}
	return i18n.Tf("Sleep: pausing in %ds", int(rem))
}

// newBrowseList builds the shared browse list: one line per row and nothing else, its
// title, position and filter input being drawn in the header. Filtering is enabled but
// moved off the default "/" (which is Deezer search everywhere in the app) onto
// ctrl+f; handleKey forwards ctrl+f to the list only on list screens.
func newBrowseList(m *Model) list.Model {
	l := list.New(nil, rowDelegate{m}, 0, 0)
	l.SetShowTitle(false)
	l.SetShowFilter(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(true)
	l.KeyMap.Filter = key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f", "filter"))
	l.DisableQuitKeybindings() // handleKey quits, so main can save state
	return l
}

// searchCharLimit bounds the shared text input, except while it edits a token.
const searchCharLimit = 120

// New builds the root model; arl signs in on Init. The engine gives the app its client,
// player and services (engine.Init).
func New(arl string) *Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = searchCharLimit

	sp := spinner.New()
	sp.Spinner = spinner.Line

	m := &Model{
		arl:     arl,
		screen:  screenLoading,
		search:  ti,
		spinner: sp,
		status:  i18n.T("Logging in…"), // the language is applied before New
		loading: true,
	}
	m.list = newBrowseList(m)
	m.applyThemeByName(LoadTheme())
	engine.SetClientInfo("tui", "Purple Disc TUI")
	return m
}

// ---- messages ----

// loginDoneMsg is engine.Init's result: kind is engine.LoginErrorKind (0 signed in).
type loginDoneMsg struct{ kind int }
type tracksMsg struct {
	title     string
	tracks    []deezer.Track
	ctx       listens.Context // the list, for the listen log
	favorites bool            // the Liked Songs list
	list      string          // the list as the engine keeps it for its filter (engine.FilterRows)
	status    string          // what an edit of the list did (an own playlist's row removed or moved)
	picture   string          // an album's or playlist's own picture, for its header
}
type playlistsMsg struct {
	title     string
	playlists []deezer.Playlist
}

// artistPageMsg carries a full artist profile (top tracks + albums + related) and the artist's
// biography and concerts.
type artistPageMsg struct {
	page  *deezer.ArtistPage
	about deezer.ArtistAbout
}

// favSetMsg reports adding or removing a favorite or a like.
type favSetMsg struct {
	name string
	on   bool
	like bool // a track's like
	err  error
}

// playNowMsg makes tracks the queue and plays from the first (Flow, a mix, the control API's
// starts are the engine's own).
type playNowMsg struct {
	tracks []deezer.Track
	ctx    listens.Context
}

// playlistPickMsg opens the add-to-playlist picker with the user's playlists.
type playlistPickMsg struct {
	playlists []deezer.Playlist
	track     deezer.Track
}

// playlistOpMsg reports a playlist write op (add/create/rename/delete).
type playlistOpMsg struct {
	status  string
	refresh bool // reload the playlists list when it is on screen
	err     error
}
type searchMsg struct {
	title   string // "" for search results
	results *deezer.SearchResults
	best    *deezer.SearchHistoryItem // Deezer's top result; nil when none
	// stations are the radio stations found, listed last.
	stations []deezer.Station
	ctx      listens.Context
}
type flowMoodsMsg struct{ moods []deezer.FlowMood }
type genresMsg struct{ genres []deezer.Genre }
type podcastsMsg struct {
	title    string
	podcasts []deezer.Podcast
}
type episodesMsg struct {
	title    string
	episodes []deezer.Episode
	ctx      listens.Context
}
type lyricsMsg struct {
	trackID string
	lyrics  *deezer.Lyrics
	err     error
}
type errMsg struct{ err error }
type statusMsg struct{ text string }

// statusExpiredMsg clears the status set at change n, if no newer one replaced it.
type statusExpiredMsg int

// statusTTL is how long a status shows before it clears.
var statusTTL = 4 * time.Second

type devicesMsg struct{ devices []audio.Device }

// profilesMsg is the Family plan's members (nil without one), read after each sign-in.
type profilesMsg []deezer.Profile

// pickProfileMsg opens the "Who's listening?" picker (after Settings has redrawn its rows).
type pickProfileMsg struct{}

// profileDoneMsg is a profile switch's result: ok, and the sign-in's LoginErrorKind.
type profileDoneMsg struct {
	ok   bool
	kind int
}

func profilesCmd() tea.Cmd {
	return func() tea.Msg { return profilesMsg(engine.Profiles()) }
}

func switchProfileCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ok := engine.SwitchProfile(id)
		return profileDoneMsg{ok, engine.LoginErrorKind()}
	}
}

type tickMsg time.Time
type artMsg struct {
	trackID string
	img     image.Image
}

// Init signs in. The update check runs alongside it in the background (see updatecheck.go)
// and never delays startup. The UI tick starts with playback (Update).
func (m *Model) Init() tea.Cmd {
	m.spinning = true
	return tea.Batch(m.loginCmd(), m.spinner.Tick, m.updateCheckCmd(), tea.RequestBackgroundColor)
}

// changeMsg ends a wait for the engine's change (WaitChange), with the generation to wait on next.
type changeMsg int64

// waitChangeCmd waits until the engine reports a change (its state, the favorites, offline music,
// downloads, a Connect device) or a minute passes: the tick while nothing moves on screen.
func waitChangeCmd(gen int64) tea.Cmd {
	return func() tea.Msg { return changeMsg(engine.WaitChange(gen, time.Minute)) }
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// ---- commands ----

// loginCmd signs in through the engine, which starts its services once.
func (m *Model) loginCmd() tea.Cmd {
	arl := m.arl
	return func() tea.Msg {
		engine.Init(arl)
		return loginDoneMsg{kind: engine.LoginErrorKind()}
	}
}

func (m *Model) favoritesCmd() tea.Cmd {
	return func() tea.Msg {
		ts, err := engine.LikedTracks()
		if err != nil {
			return errMsg{err}
		}
		return tracksMsg{title: i18n.T("Liked Songs"), tracks: ts, favorites: true, list: engine.ListLiked,
			ctx: listens.Context{Type: "profile_loved", ID: engine.UserID()}}
	}
}

func (m *Model) playlistsCmd() tea.Cmd {
	return func() tea.Msg {
		ps, err := engine.Playlists()
		if err != nil {
			return errMsg{err}
		}
		return playlistsMsg{title: i18n.T("My playlists"), playlists: ps}
	}
}

// playlistTracksCmd and albumTracksCmd read a list as the engine has it: pinned ones offline.
func (m *Model) playlistTracksCmd(p deezer.Playlist) tea.Cmd {
	return func() tea.Msg {
		// The tracks with the playlist's own title and picture, read beside them.
		ts, h, err := engine.PlaylistPage(p.ID)
		if err != nil {
			return errMsg{err}
		}
		if p.Name == "" { // opened by its id alone (a link, a channel card)
			p.Name = h.Title
		}
		return tracksMsg{title: p.Name, tracks: ts, picture: h.Picture, ctx: listens.Context{Type: "playlist_page", ID: p.ID}, list: "playlist:" + p.ID}
	}
}

func (m *Model) albumTracksCmd(a deezer.Album) tea.Cmd {
	return func() tea.Msg {
		ts, h, err := engine.AlbumPage(a.ID)
		if err != nil {
			return errMsg{err}
		}
		if a.Name == "" { // opened by its id alone (a notification)
			a.Name = h.Title
		}
		return tracksMsg{title: a.Name, tracks: ts, picture: h.Picture, ctx: listens.Context{Type: "album_page", ID: a.ID}, list: "album:" + a.ID}
	}
}

func (m *Model) searchCmd(q string) tea.Cmd {
	return func() tea.Msg {
		// The three reads at once: the page waits for the slowest, not their sum.
		var best *deezer.SearchHistoryItem
		var stations []deezer.Station
		var wg sync.WaitGroup
		wg.Go(func() { best, _ = engine.BestResult(q) }) // no top result is no reason to fail the search
		wg.Go(func() { stations, _ = engine.SearchStations(q, 20) })
		r, err := engine.Search(q)
		wg.Wait()
		if err != nil {
			return errMsg{err}
		}
		return searchMsg{results: r, best: best, stations: stations, ctx: listens.Context{Type: "search_track", ID: q}}
	}
}

// chartsCmd loads the charts of genre g (ID "0" for all genres).
func (m *Model) chartsCmd(g deezer.Genre) tea.Cmd {
	return func() tea.Msg {
		ch, err := engine.Charts(g.ID)
		if err != nil {
			return errMsg{err}
		}
		title := i18n.T("Charts")
		if g.ID != "0" {
			title += " · " + g.Name
		}
		return searchMsg{title: title, results: &deezer.SearchResults{
			Tracks: ch.Tracks, Albums: ch.Albums, Artists: ch.Artists, Playlists: ch.Playlists,
		}, ctx: listens.Context{Type: "tops_track", ID: g.ID}}
	}
}

func (m *Model) genresCmd() tea.Cmd {
	return func() tea.Msg {
		gs, err := engine.Genres()
		if err != nil {
			return errMsg{err}
		}
		return genresMsg{genres: gs}
	}
}

// artistPageCmd fetches the full artist profile (top tracks + albums + related
// artists) and, at once, the biography and concerts, rendered as a sectioned list.
// Sub-list failures are tolerated by the client, so a partial page still opens.
func (m *Model) artistPageCmd(a deezer.ArtistInfo) tea.Cmd {
	return func() tea.Msg {
		var about deezer.ArtistAbout
		var wg sync.WaitGroup
		wg.Go(func() { about, _ = engine.ArtistAbout(a.ID) }) // a page without them still opens
		p, err := engine.ArtistProfile(a.ID)
		wg.Wait()
		if err != nil {
			return errMsg{err}
		}
		return artistPageMsg{page: p, about: about}
	}
}

// lyricsCmd reads a track's lyrics through the engine, which refuses a station's.
func (m *Model) lyricsCmd(t deezer.Track) tea.Cmd {
	return func() tea.Msg {
		l, err := engine.Lyrics(t.ID)
		return lyricsMsg{trackID: t.ID, lyrics: l, err: err}
	}
}

// flowCmd starts a fresh stream of Flow, or of one of its moods ("" for Flow
// itself), playing from its first track; the engine tops it up as it runs low.
func (m *Model) flowCmd(mood string) tea.Cmd {
	return func() tea.Msg {
		ts, err := engine.Flow(mood)
		if err != nil {
			return errMsg{err}
		}
		if len(ts) == 0 {
			return statusMsg{text: i18n.T("No mix available")}
		}
		ctx := listens.Context{Type: "dynamic_page_flow_config", ID: mood}
		if mood == "" {
			ctx = listens.Context{Type: "dynamic_page_user_radio", ID: engine.UserID()}
		}
		return playNowMsg{tracks: ts, ctx: ctx}
	}
}

func (m *Model) flowMoodsCmd() tea.Cmd {
	return func() tea.Msg {
		ms, err := engine.FlowMoods()
		if err != nil {
			return errMsg{err}
		}
		return flowMoodsMsg{moods: ms}
	}
}

// trackMixCmd starts a "song radio" seeded from a track (the engine refuses a station): the
// mix replaces the queue and starts playing, exactly like Flow feeding playNowMsg.
func (m *Model) trackMixCmd(id string) tea.Cmd {
	return mixCmd(func() ([]deezer.Track, error) { return engine.TrackMix(id) }, listens.Context{Type: "track_mix_contextual", ID: id})
}

// artistMixCmd starts an "artist radio" (smart radio) seeded from an artist.
func (m *Model) artistMixCmd(id string) tea.Cmd {
	return mixCmd(func() ([]deezer.Track, error) { return engine.ArtistMix(id) }, listens.Context{Type: "artist_smartradio", ID: id})
}

func mixCmd(read func() ([]deezer.Track, error), ctx listens.Context) tea.Cmd {
	return func() tea.Msg {
		ts, err := read()
		if err != nil {
			return errMsg{err}
		}
		if len(ts) == 0 {
			return statusMsg{text: i18n.T("No mix available")}
		}
		return playNowMsg{tracks: ts, ctx: ctx}
	}
}

func (m *Model) podcastSearchCmd(q string) tea.Cmd {
	return func() tea.Msg {
		ps, err := engine.SearchPodcasts(q)
		if err != nil {
			return errMsg{err}
		}
		return podcastsMsg{title: i18n.T("Podcasts"), podcasts: ps}
	}
}

func (m *Model) episodesCmd(p deezer.Podcast) tea.Cmd {
	return func() tea.Msg {
		es, err := engine.PodcastEpisodes(p.ID)
		if err != nil {
			return errMsg{err}
		}
		return episodesMsg{title: p.Name, episodes: es, ctx: listens.Context{Type: "show_page", ID: p.ID}}
	}
}

// item is a row's item as the engine names it: its kind and id; "" for a row that is none.
func (m *Model) item(r row) (kind, id string) {
	switch r.kind {
	case rowTrack:
		return engine.KindOf(r.track), r.track.ID
	case rowAlbum:
		return "album", r.album.ID
	case rowArtist:
		return "artist", r.artist.ID
	case rowPodcast:
		return "podcast", r.podcast.ID
	case rowStation:
		return "live", r.station.ID
	case rowPlaylist:
		return "playlist", r.playlist.ID
	case rowEpisode:
		return "episode", r.episode.ID
	}
	return "", ""
}

// favoriteKey is a row's key in the favorites ("album:<id>", "livestream:<id>", ...), "" for
// a row without a heart of that kind (a listed track has its Like, an episode none, the
// account's own playlists none).
func (m *Model) favoriteKey(r row) string {
	kind, id := m.item(r)
	switch {
	case kind == "" || kind == "track" || kind == "episode" || kind == "playlist" && m.own(id):
		return ""
	}
	return engine.ItemKey(kind, id)
}

// favSetCmd hearts the item of kind (a track's like, anything else's favorite) or undoes it;
// the engine's set moves when it is accepted.
func (m *Model) favSetCmd(kind, id, name string, on bool) tea.Cmd {
	return func() tea.Msg {
		return favSetMsg{name: name, on: on, like: kind == "track", err: engine.SetItemFavorite(kind, id, on)}
	}
}

// playlistPickCmd fetches the user's playlists for the add-to-playlist picker.
func (m *Model) playlistPickCmd(t deezer.Track) tea.Cmd {
	return func() tea.Msg {
		ps, err := engine.Playlists()
		if err != nil {
			return errMsg{err}
		}
		return playlistPickMsg{playlists: ps, track: t}
	}
}

// playlistOpCmd runs a playlist change through the engine and says what it did.
func playlistOpCmd(do func() error, status string, refresh bool) tea.Cmd {
	return func() tea.Msg {
		if err := do(); err != nil {
			return playlistOpMsg{err: err}
		}
		return playlistOpMsg{status: status, refresh: refresh}
	}
}

// addToPlaylistCmd appends a track to one of the user's playlists (the engine refuses a
// station).
func (m *Model) addToPlaylistCmd(p deezer.Playlist, t deezer.Track) tea.Cmd {
	return playlistOpCmd(func() error { return engine.AddToPlaylist(p.ID, t.ID) }, i18n.Tf("Added to %s", p.Name), false)
}

// createPlaylistCmd creates a playlist, optionally seeded with tracks.
func (m *Model) createPlaylistCmd(title string, seed []string) tea.Cmd {
	return playlistOpCmd(func() error {
		_, err := engine.CreatePlaylist(title, seed)
		return err
	}, i18n.Tf("Created playlist %s", title), true)
}

// renamePlaylistCmd retitles a playlist the user owns.
func (m *Model) renamePlaylistCmd(p deezer.Playlist, title string) tea.Cmd {
	return playlistOpCmd(func() error { return engine.RenamePlaylist(p.ID, title) }, i18n.Tf("Renamed to %s", title), true)
}

// deletePlaylistCmd deletes a playlist the user owns (after the y/n confirm).
func (m *Model) deletePlaylistCmd(p deezer.Playlist) tea.Cmd {
	return playlistOpCmd(func() error { return engine.DeletePlaylist(p.ID) }, i18n.T("Playlist deleted"), true)
}

// devicesCmd lists the audio outputs.
func (m *Model) devicesCmd() tea.Cmd {
	return func() tea.Msg {
		ds, err := engine.AudioDevices()
		if err != nil {
			return errMsg{err}
		}
		return devicesMsg{devices: ds}
	}
}

// coverCmd fetches + decodes a track's artwork (no-op message on failure).
func (m *Model) coverCmd(trackID, url string) tea.Cmd {
	return func() tea.Msg {
		img, err := fetchCover(url)
		if err != nil {
			return artMsg{trackID: trackID, img: nil}
		}
		return artMsg{trackID: trackID, img: img}
	}
}

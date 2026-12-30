package ui

import (
	"strings"

	"charm.land/bubbles/v2/list"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/discovery"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// rowKind identifies what a list row represents.
type rowKind int

const (
	rowMenu rowKind = iota
	rowTrack
	rowPlaylist
	rowAlbum
	rowArtist
	rowPodcast
	rowEpisode
	rowDevice
	rowPeer    // a discovered PurpleDisc Connect device
	rowSection // non-activatable section header (artist page)
	rowHistory // a history entry on the stats screen (playable by track id)
	rowInfo    // non-activatable info line (stats totals, top artists)
	rowSetting // a Settings row (settings()[row.setting])
	rowStation // a radio station (row.station)
	rowProfile // a Family plan member (row.deviceID is its user id)
)

// kindGlyphs mark the rows that open something other than a track.
var kindGlyphs = map[rowKind]string{rowAlbum: "●", rowArtist: "♪", rowPlaylist: "≡", rowPodcast: "○", rowStation: "•"}

// menuAction is the action a rowMenu triggers.
type menuAction int

const (
	actLiked menuAction = iota
	actPlaylists
	actSearch
	actCharts
	actResume
	actFlow
	actPodcasts
	actRemote
	actRemoteManual // enter a device address by hand
	actWebRemote    // phone web remote (QR + pairing code)
	actSettings     // the Settings screen
	actUpdate       // open the available update's release page
	actNewPlaylist  // "New playlist…" entry in the add-to-playlist picker
	actStats        // the local history: recent plays, and the stats by period
	actFlowMoods    // list Flow's moods
	actFlowMood     // play the mood in row.id
	actChartGenres  // list the chart genres
	actChartGenre   // open the charts of the genre in row.id
	actRadio        // the Live radio page
	actDisconnect   // Connect: play on this device again
	actStatsPeriod  // the listening stats of the period in row.id (an index in statsPeriods)
	actRecap        // My Deezer Year's deck
	actChannel      // the Deezer channel whose page is row.id ("channels/mydeezeryear")

	// The actions of discover.go (discoverAction).
	actInbox         // the notification center
	actReleases      // the account's new releases
	actMonths        // My Deezer Month's months
	actMonth         // the month in row.id ("<year>-<month>")
	actWeb           // the web page of kind row.id (on the item row.text), in the browser
	actVersions      // the other versions of the album in row.id
	actFlowTunes     // the Flows, to pick one to tune
	actFlowTune      // the genres of the Flow in row.id
	actLink          // the address in row.text, in the browser
	actFlowCluster   // turn the genre in row.id of the Flow tuned on or off
	actFlowReset     // give the Flow tuned Deezer's own genres back
	actReport        // report the picked track with the problem in row.id
	actGroups        // Music Together's groups
	actGroupCreate   // make a group
	actGroupJoin     // join a group by its link
	actGroup         // row.group's actions
	actGroupMix      // play row.group's mix
	actGroupPlaylist // open row.group's playlist
	actGroupInvite   // copy row.group's invite link
	actGroupRefresh  // ask a new mix for row.group
	actGroupLeave    // leave row.group (y/n)
)

// row is a single list entry. It implements bubbles/list.Item.
type row struct {
	kind     rowKind
	title    string
	desc     string
	right    string            // right column: a track's duration, a setting's value
	glyph    string            // a Home row's mark, drawn in the accent
	action   menuAction        // for rowMenu
	track    deezer.Track      // for rowTrack
	playlist deezer.Playlist   // for rowPlaylist
	album    deezer.Album      // for rowAlbum
	artist   deezer.ArtistInfo // for rowArtist
	podcast  deezer.Podcast    // for rowPodcast
	episode  deezer.Episode    // for rowEpisode
	station  deezer.Station    // for rowStation
	deviceID string            // for rowDevice ("" = system default)
	peerAddr string            // for rowPeer (host:port)
	histID   string            // for rowHistory (Deezer track id; may be "")
	id       string            // for actFlowMood (mood id), actChartGenre (genre id) and discover.go's actions
	setting  int               // for rowSetting
	text     string            // for actLink and actWeb; a setting's engine line key
	on       bool              // for actFlowCluster
	group    *deezer.Group     // for the Music Together rows (a pointer: rows are copied often)
}

func (r row) Title() string       { return r.title }
func (r row) Description() string { return r.desc }

// FilterValue matches the list filter (ctrl+f) against title and description, so
// tracks are found by artist or album too. Section headers never match.
func (r row) FilterValue() string {
	if r.kind == rowSection {
		return ""
	}
	if r.desc == "" {
		return r.title
	}
	return r.title + " " + r.desc
}

// sectionRow is a non-activatable header separating artist-page sections; an empty
// title is a blank row.
func sectionRow(title string) row {
	return row{kind: rowSection, title: title}
}

// withSection appends a section header to items, after a blank row unless it opens
// the list.
func withSection(items []list.Item, title string) []list.Item {
	if len(items) > 0 {
		items = append(items, sectionRow(""))
	}
	return append(items, sectionRow(title))
}

func trackRow(t deezer.Track) row {
	desc := t.ArtistLine()
	if t.AlbumName != "" { // a track from a card or a link may come without its album
		desc = strings.TrimPrefix(desc+" · "+t.AlbumName, " · ")
	}
	r := row{kind: rowTrack, title: t.Name, desc: desc, track: t}
	if t.DurationMS > 0 {
		r.right = fmtMS(t.DurationMS)
	}
	return r
}

func playlistRow(p deezer.Playlist) row {
	d := p.Owner
	if d == "" {
		d = i18n.T("playlist")
	}
	return row{kind: rowPlaylist, title: p.Name, desc: d, playlist: p}
}

func albumRow(a deezer.Album) row {
	name := ""
	if len(a.Artists) > 0 {
		name = a.Artists[0].Name
	}
	return row{kind: rowAlbum, title: a.Name, desc: name, album: a}
}

func artistRow(a deezer.ArtistInfo) row {
	return row{kind: rowArtist, title: a.Name, desc: i18n.T("artist"), artist: a}
}

func podcastRow(p deezer.Podcast) row {
	return row{kind: rowPodcast, title: p.Name, desc: i18n.T("podcast"), podcast: p}
}

// bestRow is Deezer's top result as the row of its kind (the results' own copy when they hold
// it, so it carries the same details and actions); false for none or an unknown kind.
func bestRow(b *deezer.SearchHistoryItem, r *deezer.SearchResults) (row, bool) {
	if b == nil || b.ID == "" {
		return row{}, false
	}
	switch b.Type {
	case "Track":
		for _, t := range r.Tracks {
			if t.ID == b.ID {
				return trackRow(t), true
			}
		}
		return trackRow(deezer.Track{ID: b.ID, Name: b.Title, Artists: []deezer.Artist{{Name: b.Subtitle}}, ArtworkURL: b.Picture}), true
	case "Album":
		for _, a := range r.Albums {
			if a.ID == b.ID {
				return albumRow(a), true
			}
		}
		return albumRow(deezer.Album{ID: b.ID, Name: b.Title, Artists: []deezer.Artist{{Name: b.Subtitle}}, ArtworkURL: b.Picture}), true
	case "Artist":
		for _, a := range r.Artists {
			if a.ID == b.ID {
				return artistRow(a), true
			}
		}
		return artistRow(deezer.ArtistInfo{ID: b.ID, Name: b.Title, ArtworkURL: b.Picture}), true
	case "Playlist":
		for _, p := range r.Playlists {
			if p.ID == b.ID {
				return playlistRow(p), true
			}
		}
		return playlistRow(deezer.Playlist{ID: b.ID, Name: b.Title, Owner: b.Subtitle, ArtworkURL: b.Picture}), true
	case "Podcast":
		return podcastRow(deezer.Podcast{ID: b.ID, Name: b.Title, ArtworkURL: b.Picture}), true
	}
	return row{}, false
}

func episodeRow(e deezer.Episode) row {
	d := e.ReleaseDate
	if d == "" {
		d = i18n.T("episode")
	}
	return row{kind: rowEpisode, title: e.Title, desc: d, episode: e}
}

func deviceRow(id, name string, current bool) row {
	title := name
	desc := i18n.T("output device")
	if current {
		title = "● " + name
		desc = i18n.T("current")
	}
	return row{kind: rowDevice, title: title, desc: desc, deviceID: id}
}

// profileRow is a Family plan member in the "Who's listening?" picker.
func profileRow(p deezer.Profile) row {
	title, desc := p.Name, ""
	if p.Current {
		title, desc = "● "+p.Name, i18n.T("Listening now")
	}
	return row{kind: rowProfile, title: title, desc: desc, deviceID: p.UserID}
}

// peerRow renders a discovered Connect device with its client, version and address.
func peerRow(p discovery.Device) row {
	desc := deviceTypeLabel(p.Client)
	if p.Version != "" {
		desc += " · v" + p.Version
	}
	desc += " · " + p.Addr
	return row{kind: rowPeer, title: p.Name, desc: desc, peerAddr: p.Addr}
}

// deviceTypeLabel maps a client id to a friendly device type.
func deviceTypeLabel(client string) string {
	switch client {
	case "tui":
		return i18n.T("Terminal")
	case "darwin", "macos":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux", "gnome", "kde":
		return "Linux"
	case "":
		return "Purple Disc"
	default:
		return client
	}
}

package engine

// The account's library and Deezer's catalog as every host reads and changes them, as typed
// values: the Go hosts use them as they are, corelib and mobile marshal them through bridge.
// Each needs the signed-in client and fails in offline mode (refused, not queued).

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// online runs fn with the signed-in client.
func online[T any](fn func(c *deezer.Client) (T, error)) (T, error) {
	c, err := Online()
	if err != nil {
		var zero T
		return zero, err
	}
	return fn(c)
}

// doOnline runs a change with the signed-in client.
func doOnline(fn func(c *deezer.Client) error) error {
	c, err := Online()
	if err != nil {
		return err
	}
	return fn(c)
}

// UserID is the signed-in account's id, "" before a sign-in.
func UserID() string {
	if c := Client(); c != nil {
		return c.UserID()
	}
	return ""
}

// LoggedIn reports whether a sign-in succeeded.
func LoggedIn() bool {
	c := Client()
	return c != nil && c.LoggedIn()
}

// Account is the signed-in account (name, plan, entitlements).
func Account() (deezer.Account, error) {
	return online(func(c *deezer.Client) (deezer.Account, error) { return c.Account(), nil })
}

// LikedTracks is the account's liked tracks, newest first.
func LikedTracks() ([]deezer.Track, error) {
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.Favorites() })
}

// LibraryItems is one kind of the account's favorites: albums, artists or podcasts.
type LibraryItems struct {
	Albums   []deezer.Album
	Artists  []deezer.ArtistInfo
	Podcasts []deezer.Podcast
}

// Library is the favorite albums, artists or podcasts by kind ("album", "artist",
// "podcast"), newest first.
func Library(kind string) (LibraryItems, error) {
	return online(func(c *deezer.Client) (LibraryItems, error) {
		var l LibraryItems
		var err error
		switch kind {
		case "album":
			l.Albums, err = c.FavoriteAlbums()
		case "artist":
			l.Artists, err = c.FavoriteArtists()
		case "podcast":
			l.Podcasts, err = c.FavoritePodcasts()
		default:
			err = fmt.Errorf("library: unknown kind %q", kind)
		}
		return l, err
	})
}

// Playlists is the account's and the followed playlists.
func Playlists() ([]deezer.Playlist, error) {
	return online(func(c *deezer.Client) ([]deezer.Playlist, error) { return c.Playlists() })
}

// SetRecommendationBan stops (on) or allows again a track or an artist in the account's
// recommendations.
func SetRecommendationBan(kind, id string, on bool) error {
	return doOnline(func(c *deezer.Client) error { return c.SetRecommendationBan(kind, id, on) })
}

// SearchHistory is the account's search history at Deezer, newest first, at most n.
func SearchHistory(n int) ([]deezer.SearchHistoryItem, error) {
	return online(func(c *deezer.Client) ([]deezer.SearchHistoryItem, error) { return c.SearchHistory(n) })
}

// AddSearchHistory records an item picked from a search (type "Track", "Album", ...).
func AddSearchHistory(typ, id string) error {
	return doOnline(func(c *deezer.Client) error {
		return c.AddSearchHistory(deezer.SearchHistoryItem{Type: typ, ID: id})
	})
}

// ClearSearchHistory empties the account's search history at Deezer and the queries this
// device kept for it.
func ClearSearchHistory() error {
	local := ClearSearchQueries()
	return errors.Join(doOnline(func(c *deezer.Client) error { return c.ClearSearchHistory() }), local)
}

// Search is a search's tracks, albums, artists and playlists.
func Search(q string) (*deezer.SearchResults, error) {
	return online(func(c *deezer.Client) (*deezer.SearchResults, error) { return c.Search(q) })
}

// BestResult is a search's top result, nil when it has none.
func BestResult(q string) (*deezer.SearchHistoryItem, error) {
	return online(func(c *deezer.Client) (*deezer.SearchHistoryItem, error) { return c.BestResult(q) })
}

// Charts is a genre's top tracks, albums, artists and playlists; "0" is all genres.
func Charts(genreID string) (*deezer.Chart, error) {
	return online(func(c *deezer.Client) (*deezer.Chart, error) { return c.Charts(genreID) })
}

// Genres is the charts' genres, "All" (id "0") first.
func Genres() ([]deezer.Genre, error) {
	return online(func(c *deezer.Client) ([]deezer.Genre, error) { return c.Genres() })
}

// PlaylistDetails is a playlist's title, description, visibility and owner.
func PlaylistDetails(id string) (deezer.PlaylistDetails, error) {
	return online(func(c *deezer.Client) (deezer.PlaylistDetails, error) { return c.PlaylistDetails(id) })
}

var errBadJSON = errors.New("a malformed request")

// UpdatePlaylist changes any of changeJSON's "title", "description", "isPrivate",
// "isCollaborative" on a playlist the account owns.
func UpdatePlaylist(id, changeJSON string) error {
	var u deezer.PlaylistUpdate
	if json.Unmarshal([]byte(changeJSON), &u) != nil {
		return errBadJSON
	}
	return doOnline(func(c *deezer.Client) error { return c.UpdatePlaylist(id, u) })
}

// ReorderPlaylist puts a playlist's tracks in the order of idsJSON (an array of track ids).
func ReorderPlaylist(id, idsJSON string) error {
	var ids []string
	if json.Unmarshal([]byte(idsJSON), &ids) != nil {
		return errBadJSON
	}
	return doOnline(func(c *deezer.Client) error { return c.ReorderPlaylist(id, ids) })
}

// Pinned is what the account pinned to Home, in its order.
func Pinned() ([]deezer.SearchHistoryItem, error) {
	return online(func(c *deezer.Client) ([]deezer.SearchHistoryItem, error) {
		items, err := c.Pinned()
		if items == nil {
			items = []deezer.SearchHistoryItem{}
		}
		return items, err
	})
}

// Pin results.
const (
	PinFailed = 0
	PinDone   = 1
	PinFull   = 2 // Home holds no more
)

// SetPinned pins (on) or unpins an item on Home (type "Album", "Artist", "Playlist",
// "Podcast", "Track").
func SetPinned(typ, id string, on bool) int {
	err := doOnline(func(c *deezer.Client) error { return c.SetPinned(typ, id, on) })
	switch {
	case err == nil:
		return PinDone
	case errors.Is(err, deezer.ErrPinLimit):
		return PinFull
	}
	return PinFailed
}

// Explicit is the explicit-content setting: its level, the levels offered and whether the
// account may change it.
func Explicit() (deezer.ExplicitContent, error) {
	return online(func(c *deezer.Client) (deezer.ExplicitContent, error) { return c.Explicit(), nil })
}

// SetExplicitLevel changes the account's explicit-content level.
func SetExplicitLevel(level string) error {
	return doOnline(func(c *deezer.Client) error { return c.SetExplicitLevel(level) })
}

// Flow is a batch of the account's Flow, or of a mood ("" Flow itself).
func Flow(mood string) ([]deezer.Track, error) {
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.Flow(mood) })
}

// FlowMoods is Flow's moods.
func FlowMoods() ([]deezer.FlowMood, error) {
	return online(func(c *deezer.Client) ([]deezer.FlowMood, error) { return c.FlowMoods() })
}

// TrackMix is a song radio seeded from a track, the seed first.
func TrackMix(id string) ([]deezer.Track, error) {
	if refusedStation(id) {
		return nil, errLive
	}
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.TrackMix(id) })
}

// ArtistMix is an artist radio.
func ArtistMix(id string) ([]deezer.Track, error) {
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.ArtistMix(id) })
}

// ArtistTop is an artist's top tracks.
func ArtistTop(id string) ([]deezer.Track, error) {
	return online(func(c *deezer.Client) ([]deezer.Track, error) { return c.ArtistTop(id) })
}

// ArtistProfile is an artist's page: top tracks, albums, related artists.
func ArtistProfile(id string) (*deezer.ArtistPage, error) {
	return online(func(c *deezer.Client) (*deezer.ArtistPage, error) { return c.ArtistProfile(id) })
}

// ArtistAlbums is an artist's albums from REST position index, and the index of the next
// page (0 when this is the last).
func ArtistAlbums(id string, index int) ([]deezer.Album, int, error) {
	c, err := Online()
	if err != nil {
		return nil, 0, err
	}
	as, more, err := c.ArtistAlbums(id, index)
	next := 0
	if more {
		next = index + len(as)
	}
	return as, next, err
}

// TrackInfo is everything known about a track: artists with roles, album, numbers, BPM,
// gain, ISRC and credits.
func TrackInfo(id string) (deezer.TrackInfo, error) {
	return online(func(c *deezer.Client) (deezer.TrackInfo, error) { return c.TrackInfo(id) })
}

// Lyrics is a track's lyrics, synced where Deezer has them.
func Lyrics(id string) (*deezer.Lyrics, error) {
	if refusedStation(id) {
		return nil, errLive
	}
	return online(func(c *deezer.Client) (*deezer.Lyrics, error) { return c.Lyrics(id) })
}

// SearchPodcasts is the shows matching q.
func SearchPodcasts(q string) ([]deezer.Podcast, error) {
	return online(func(c *deezer.Client) ([]deezer.Podcast, error) { return c.SearchPodcasts(q) })
}

// PodcastEpisodes is a show's episodes.
func PodcastEpisodes(id string) ([]deezer.Episode, error) {
	return online(func(c *deezer.Client) ([]deezer.Episode, error) { return c.PodcastEpisodes(id) })
}

// AddToPlaylist adds a track to one of the account's playlists.
func AddToPlaylist(playlistID, trackID string) error {
	if refusedStation(trackID) {
		return errLive
	}
	return doOnline(func(c *deezer.Client) error { return c.AddToPlaylist(playlistID, trackID) })
}

// RemoveFromPlaylist takes a track out of one of the account's playlists.
func RemoveFromPlaylist(playlistID, trackID string) error {
	return doOnline(func(c *deezer.Client) error { return c.RemoveFromPlaylist(playlistID, trackID) })
}

// CreatePlaylist creates a playlist with the tracks ids and returns its id.
func CreatePlaylist(title string, ids []string) (string, error) {
	return online(func(c *deezer.Client) (string, error) { return c.CreatePlaylist(title, ids) })
}

// RenamePlaylist retitles a playlist the account owns.
func RenamePlaylist(id, title string) error {
	return doOnline(func(c *deezer.Client) error { return c.RenamePlaylist(id, title) })
}

// DeletePlaylist deletes a playlist the account owns.
func DeletePlaylist(id string) error {
	return doOnline(func(c *deezer.Client) error { return c.DeletePlaylist(id) })
}

package deezer

import (
	"sort"
	"strings"
)

// Artist is a track/album credit.
type Artist struct {
	ID   string
	Name string
}

// Track mirrors the C++ core::Track.
type Track struct {
	ID         string
	Name       string
	DurationMS int64
	Artists    []Artist
	AlbumName  string
	AlbumID    string // "" when the source names no album id
	ArtworkURL string
	Explicit   bool // explicit lyrics/content (show an "E" badge)
	// Unavailable is a listed track Deezer streams nowhere and offers no other version
	// of (gw RIGHTS empty, no FALLBACK): clients show it greyed out and skip it.
	Unavailable bool
	// Live marks a radio station as a queue row: ID is the station's, Name its name,
	// ArtworkURL its logo.
	Live bool
	// Episode marks a podcast episode (Episode.AsTrack): it plays from its own stream.
	Episode bool
	// CtxType and CtxID are the list a queue row was played from (its listen context:
	// "playlist_page" and the playlist's id, ...); "" keeps the last one set.
	CtxType, CtxID string
	// AddedAt is when the track was liked or added to the playlist (unix s, gw DATE_FAVORITE
	// or DATE_ADD), 0 when the list does not say.
	AddedAt int64

	// TrackNumber is the 1-based position in the album (track_position), 0 when unknown;
	// the tagger then skips TRCK / TRACKNUMBER.
	TrackNumber int
	// Year is the release year as a 4-digit string ("2021"), parsed from the
	// track/album release_date when present. Empty means unknown and the
	// tagger skips the ID3 TYER / FLAC DATE field.
	Year string
}

// ArtistLine joins artist names: "Artist A, Artist B".
func (t Track) ArtistLine() string { return ArtistNames(t.Artists) }

// ArtistNames joins the artists' names as every list shows them: "Artist A, Artist B".
func ArtistNames(as []Artist) string {
	if len(as) == 1 {
		return as[0].Name
	}
	names := make([]string, len(as))
	for i, a := range as {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// Album is a search/browse result.
type Album struct {
	ID         string
	Name       string
	Artists    []Artist
	ArtworkURL string
}

// ArtistInfo is an artist profile (search result / browse target).
type ArtistInfo struct {
	ID         string
	Name       string
	ArtworkURL string
	NbFans     int
}

// ArtistPage bundles an artist's profile with their top tracks, albums and
// related artists for a one-shot profile view.
type ArtistPage struct {
	Artist  ArtistInfo
	Top     []Track
	Albums  []Album
	Related []ArtistInfo
	// AlbumsNext is the REST position of the albums after Albums (ArtistAlbums), 0 when
	// Albums holds them all.
	AlbumsNext int
}

// LyricLine is one synced lyric line (TimeMS is the line's start offset).
type LyricLine struct {
	TimeMS     int64
	Text       string
	Translated string // the line in the account's language, "" when Deezer has none
	Latin      string // the line spelled in Latin letters, "" when it is in them already
}

// Lyrics holds a track's plain text plus, when available, time-synced lines.
type Lyrics struct {
	Plain  string
	Synced []LyricLine
	Source string // where they come from: "" Deezer, "lrclib"
	// PlainLatin is each line of Plain (split at "\n") spelled in Latin letters, "" for a
	// line in them already; nil when no line needs it.
	PlainLatin []string
}

// IsSynced reports whether time-synced lyrics are present.
func (l Lyrics) IsSynced() bool { return len(l.Synced) > 0 }

// Active is the index of the synced line sung at posMS: the last one started, -1 before the
// first (and for plain lyrics).
func (l Lyrics) Active(posMS int64) int {
	return sort.Search(len(l.Synced), func(i int) bool { return l.Synced[i].TimeMS > posMS }) - 1
}

// Chart is the global/genre top lists from the public REST /chart endpoint.
type Chart struct {
	Tracks    []Track
	Albums    []Album
	Artists   []ArtistInfo
	Playlists []Playlist
}

// Podcast is a show (search/browse result).
type Podcast struct {
	ID           string
	Name         string
	Description  string
	ArtworkURL   string
	EpisodeCount int
}

// Episode is one podcast episode. Episodes stream as plain (unencrypted) MP3.
type Episode struct {
	ID          string
	Title       string
	Description string
	ArtworkURL  string
	DurationMS  int64
	ReleaseDate string
	PodcastName string
}

// AsTrack adapts an episode to a Track for the queue, player and now-playing paths
// (episodes play via a plain StreamPlan).
func (e Episode) AsTrack() Track {
	return Track{
		ID:         e.ID,
		Name:       e.Title,
		DurationMS: e.DurationMS,
		Artists:    []Artist{{Name: e.PodcastName}},
		AlbumName:  e.PodcastName,
		ArtworkURL: e.ArtworkURL,
		Episode:    true,
	}
}

// Playlist is a search/browse result.
type Playlist struct {
	ID         string
	Name       string
	Owner      string
	OwnerID    string
	TrackCount int
	ArtworkURL string
}

// SearchResults groups the searched entity kinds.
type SearchResults struct {
	Tracks    []Track
	Albums    []Album
	Artists   []ArtistInfo
	Playlists []Playlist
}

// FormatLabel turns a raw Deezer media format into a human label for the UI.
func FormatLabel(raw string) string {
	switch strings.ToUpper(raw) {
	case "":
		return ""
	case "FLAC":
		return "FLAC · lossless"
	case "MP3_320":
		return "MP3 · 320 kbps"
	case "MP3_256":
		return "MP3 · 256 kbps"
	case "MP3_128":
		return "MP3 · 128 kbps"
	case "MP3_64":
		return "MP3 · 64 kbps"
	}
	// A station's stream: its codec at any bitrate ("AAC_64" is "AAC · 64 kbps").
	if codec, kbps, ok := strings.Cut(strings.ToUpper(raw), "_"); ok && kbps != "" && strings.Trim(kbps, "0123456789") == "" &&
		(codec == "MP3" || codec == "AAC" || codec == "HLS") {
		return codec + " · " + kbps + " kbps"
	}
	return raw
}

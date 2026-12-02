package bridge

import (
	"encoding/json"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// LyricLine is one timed lyrics line on the native JSON wire.
type LyricLine struct {
	TimeMS     int64  `json:"timeMs"`
	Text       string `json:"text"`
	Translated string `json:"translated,omitempty"`
}

// The wire shapes both native shells answer with, from the engine's typed values. Each takes
// the engine's error along, so a shell writes `jsonStr(bridge.X(engine.Y()))`.

// Tracks is {"tracks":[...]}.
func Tracks(ts []deezer.Track, err error) (any, error) {
	return map[string]any{"tracks": FromTracks(ts)}, err
}

// QueueReply is the engine queue on the wire.
type QueueReply struct {
	Version uint64  `json:"version"`
	Index   int     `json:"index"`
	Tracks  []Track `json:"tracks"`
}

// Queue is the engine queue (engine.QueueSnapshot) as {"version":N,"index":I,"tracks":[...]}.
func Queue(ts []deezer.Track, index int, version uint64) (any, error) {
	return QueueReply{Version: version, Index: index, Tracks: FromTracks(ts)}, nil
}

// Playlists is {"playlists":[...]}.
func Playlists(ps []deezer.Playlist, err error) (any, error) {
	return map[string]any{"playlists": FromPlaylists(ps)}, err
}

// Podcasts is {"podcasts":[...]}.
func Podcasts(ps []deezer.Podcast, err error) (any, error) {
	return map[string]any{"podcasts": FromPodcasts(ps)}, err
}

// Episodes is {"episodes":[...]}.
func Episodes(es []deezer.Episode, err error) (any, error) {
	return map[string]any{"episodes": FromEpisodes(es)}, err
}

// Items is {"items":[{"type","id","title","subtitle","picture"},...]}.
func Items(items []deezer.SearchHistoryItem, err error) (any, error) {
	return map[string]any{"items": items}, err
}

// Library is the favorites of one kind ("album", "artist", "podcast") as {"albums":[...]},
// {"artists":[...]} or {"podcasts":[...]}.
func Library(kind string, albums []deezer.Album, artists []deezer.ArtistInfo, podcasts []deezer.Podcast, err error) (any, error) {
	switch kind {
	case "album":
		return map[string]any{"albums": FromAlbums(albums)}, err
	case "artist":
		return map[string]any{"artists": FromArtistInfos(artists)}, err
	}
	return map[string]any{"podcasts": FromPodcasts(podcasts)}, err
}

// Lyrics is {plain, synced:[{timeMs,text,translated}], isSynced}.
func Lyrics(l *deezer.Lyrics, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	synced := make([]LyricLine, len(l.Synced))
	for i, s := range l.Synced {
		synced[i] = LyricLine{TimeMS: s.TimeMS, Text: s.Text, Translated: s.Translated}
	}
	return map[string]any{"plain": l.Plain, "synced": synced, "isSynced": l.IsSynced()}, nil
}

// ArtistPage is {artist,top,albums,related,albumsNext} (albumsNext: the next page's index, 0
// for none).
func ArtistPage(pg *deezer.ArtistPage, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"artist":     FromArtistInfo(pg.Artist),
		"top":        FromTracks(pg.Top),
		"albums":     FromAlbums(pg.Albums),
		"related":    FromArtistInfos(pg.Related),
		"albumsNext": pg.AlbumsNext,
	}, nil
}

// ArtistAlbums is one page of an artist's albums: {albums, next} (next 0 on the last).
func ArtistAlbums(as []deezer.Album, next int, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{"albums": FromAlbums(as), "next": next}, nil
}

// CreatedPlaylist is {"id":"..."}.
func CreatedPlaylist(id string, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]string{"id": id}, nil
}

// TrackInfoOf is a track's details on the wire.
func TrackInfoOf(ti deezer.TrackInfo, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return FromTrackInfo(ti), nil
}

// IDs reads a JSON array of ids ("" or "[]" for none).
func IDs(js string) []string {
	var ids []string
	_ = json.Unmarshal([]byte(js), &ids)
	return ids
}
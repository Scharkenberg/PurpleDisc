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
	Latin      string `json:"latin,omitempty"` // the line in Latin letters
}

// The wire shapes both native shells answer with, from the engine's typed values. Each takes
// the engine's error along, so a shell writes `jsonStr(bridge.X(engine.Y()))`.

// TracksWith is Tracks with the collection's own title, picture and owner, so a page opened by
// its id alone can draw its header.
func TracksWith(ts []deezer.Track, err error, title, picture, owner, ownerID string) (any, error) {
	return struct {
		Tracks  trackList `json:"tracks"`
		Title   string    `json:"title,omitempty"`
		Picture string    `json:"picture,omitempty"`
		Owner   string    `json:"owner,omitempty"`
		OwnerID string    `json:"ownerId,omitempty"`
	}{ts, title, picture, owner, ownerID}, err
}

// Tracks is {"tracks":[...]}.
func Tracks(ts []deezer.Track, err error) (any, error) {
	return struct {
		Tracks trackList `json:"tracks"`
	}{ts}, err
}

// QueueReply is the engine queue on the wire.
type QueueReply struct {
	Version uint64    `json:"version"`
	Index   int       `json:"index"`
	Tracks  trackList `json:"tracks"`
	Order   []int     `json:"order,omitempty"` // the shuffled play order from the current row on
}

// Queue is the engine queue (engine.QueueSnapshot) as {"version":N,"index":I,"tracks":[...]},
// with "order" (engine.QueueOrder) while shuffle is on.
func Queue(ts []deezer.Track, index int, version uint64, order []int) (any, error) {
	return QueueReply{Version: version, Index: index, Tracks: ts, Order: order}, nil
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

// Lyrics is {plain, synced:[{timeMs,text,translated,latin}], isSynced, source, plainLatin}:
// plainLatin, when there, is each line of plain in Latin letters ("" for one in them already).
func Lyrics(l *deezer.Lyrics, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	synced := make([]LyricLine, len(l.Synced))
	for i, s := range l.Synced {
		synced[i] = LyricLine{TimeMS: s.TimeMS, Text: s.Text, Translated: s.Translated, Latin: s.Latin}
	}
	source := l.Source
	if source == "" {
		source = "deezer"
	}
	out := map[string]any{"plain": l.Plain, "synced": synced, "isSynced": l.IsSynced(), "source": source}
	if l.PlainLatin != nil {
		out["plainLatin"] = l.PlainLatin
	}
	return out, nil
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

// IDs reads a JSON array of ids ("" or "[]" for none).
func IDs(js string) []string {
	var ids []string
	_ = json.Unmarshal([]byte(js), &ids)
	return ids
}

package engine

import (
	"errors"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// Header is an album's or playlist's own title, picture, owner (a playlist's creator, an
// album's artist) and the owner's user id: what a page opened by the id alone draws its header
// from, and how it tells the account's own playlist.
type Header struct{ Title, Picture, Owner, OwnerID string }

// errNoFavorite refuses a heart Deezer keeps none of (a smart tracklist), in the language of
// the moment.
func errNoFavorite() error { return errors.New(Text("noFavorite", "")) }

// CanFavorite reports whether an item has a heart: not a smart tracklist, which Deezer makes
// for the account and keeps no favorite of. The hosts' hearts and menus read it.
func CanFavorite(kind, id string) bool {
	return kind != "playlist" || !deezer.IsSmart(id)
}

// PlaylistHeader reads a playlist's header (gw deezer.pagePlaylist; Pipe for a smart
// tracklist); offline, or when Deezer does not answer, the pinned copy's.
func PlaylistHeader(id string) Header {
	if c, err := Online(); err == nil {
		if p, err := c.PlaylistInfo(id); err == nil && p.Name != "" {
			return Header{Title: p.Name, Picture: p.ArtworkURL, Owner: p.Owner, OwnerID: p.OwnerID}
		}
	}
	return pinnedHeader("playlist", id)
}

// pinnedHeader is the header kept with a pinned collection, empty for one not pinned.
func pinnedHeader(kind, id string) Header {
	user := offlineUser()
	offMu.Lock()
	defer offMu.Unlock()
	if i := findCollLocked(user, kind, id); i >= 0 {
		c := offlineLocked().Collections[i]
		return Header{Title: c.Title, Picture: c.Cover}
	}
	return Header{}
}

// PlaylistPage is a playlist's tracks with its header, read beside them; a smart tracklist
// gives both in one call. A playlist without a picture of its own shows its first track's
// cover, as Deezer's player does.
func PlaylistPage(id string) ([]deezer.Track, Header, error) {
	if deezer.IsSmart(id) {
		c, err := Online()
		if err != nil {
			return nil, pinnedHeader("playlist", id), err
		}
		p, ts, err := c.SmartTracklist(id)
		if err == nil {
			rememberList("playlist:"+id, ts)
		}
		return ts, Header{Title: p.Name, Picture: p.ArtworkURL, Owner: p.Owner}, err
	}
	hc := make(chan Header, 1)
	go func() { hc <- PlaylistHeader(id) }()
	ts, err := PlaylistTracks(id)
	h := <-hc
	if h.Picture == "" && len(ts) > 0 {
		h.Picture = ts[0].ArtworkURL
	}
	return ts, h, err
}

// PlaylistTracksReply is {"tracks", "title", "picture", "owner", "ownerId"}: PlaylistPage on
// the wire.
func PlaylistTracksReply(id string) (any, error) {
	ts, h, err := PlaylistPage(id)
	return bridge.TracksWith(ts, err, h.Title, h.Picture, h.Owner, h.OwnerID)
}

// AlbumPage is an album's tracks with its title, cover and artist, from its tracks, else from
// the pinned copy.
func AlbumPage(id string) ([]deezer.Track, Header, error) {
	ts, err := AlbumTracks(id)
	var h Header
	if len(ts) > 0 {
		h = Header{Title: ts[0].AlbumName, Picture: ts[0].ArtworkURL}
		if len(ts[0].Artists) > 0 {
			h.Owner = ts[0].Artists[0].Name
		}
	}
	if h.Title == "" {
		h = pinnedHeader("album", id)
	}
	return ts, h, err
}

// AlbumTracksReply is AlbumPage on the wire.
func AlbumTracksReply(id string) (any, error) {
	ts, h, err := AlbumPage(id)
	return bridge.TracksWith(ts, err, h.Title, h.Picture, h.Owner, "")
}

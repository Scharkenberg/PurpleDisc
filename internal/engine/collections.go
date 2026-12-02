package engine

// A whole album or playlist added to a playlist or to the queue, for every host's menus.

import (
	"fmt"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// CollectionTracks lists the tracks of an album or a playlist (kind "album" or "playlist").
func CollectionTracks(kind, id string) ([]deezer.Track, error) {
	switch kind {
	case "album":
		return AlbumTracks(id)
	case "playlist":
		return PlaylistTracks(id)
	}
	return nil, fmt.Errorf("no tracks for a %q", kind)
}

// playable keeps the tracks that can play.
func playable(ts []deezer.Track) []deezer.Track {
	var out []deezer.Track
	for _, t := range ts {
		if !t.Unavailable {
			out = append(out, t)
		}
	}
	return out
}

// AddCollectionToPlaylist adds every playable track of an album or a playlist to playlist in
// one request and returns how many it added.
func AddCollectionToPlaylist(kind, id, playlist string) (int, error) {
	ts, err := CollectionTracks(kind, id)
	if err != nil {
		return 0, err
	}
	ts = playable(ts)
	if len(ts) == 0 {
		return 0, nil
	}
	c, err := Online()
	if err != nil {
		return 0, err
	}
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.ID
	}
	if err := c.AddTracksToPlaylist(playlist, ids); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// QueueCollection queues every playable track of an album or a playlist after the playing
// one (next) or at the end, and returns how many. With nothing queued it plays them from
// the first. Hosts follow the engine queue by its version.
func QueueCollection(kind, id string, next bool) (int, error) {
	ts, err := CollectionTracks(kind, id)
	if err != nil {
		return 0, err
	}
	ts = playable(ts)
	if len(ts) == 0 {
		return 0, nil
	}
	queueMu.Lock()
	empty := engineQ.Len() == 0
	queueMu.Unlock()
	switch {
	case empty:
		SetListenContext(kind+"_page", id)
		engineQueueSet(ts)
		return len(ts), engineQueueJump(0)
	case next:
		queueMu.Lock()
		engineQ.InsertAfterCurrent(ts...)
		queueMu.Unlock()
		preloads.Clear()
		notifyControlState()
	default:
		engineQueueAppend(ts)
	}
	return len(ts), nil
}

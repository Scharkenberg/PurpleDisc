package engine

// A whole album or playlist added to a playlist or to the queue, for every host's menus.

import (
	"fmt"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// CollectionTracks lists the tracks of an album or a playlist (kind "album" or "playlist").
// Without a network, a pinned one lists its stored tracks.
func CollectionTracks(kind, id string) ([]deezer.Track, error) {
	var ts []deezer.Track
	var err error
	switch kind {
	case "album":
		ts, err = AlbumTracks(id)
	case "playlist":
		ts, err = PlaylistTracks(id)
	default:
		return nil, fmt.Errorf("no tracks for a %q", kind)
	}
	if err != nil {
		if kept := storedPinTracks(kind, id); len(kept) > 0 {
			return kept, nil
		}
	}
	return ts, err
}

// storedPinTracks are the stored tracks of the account's pin of kind:id, in its order;
// none when it is not pinned.
func storedPinTracks(kind, id string) []deezer.Track {
	user, mc := offlineUser(), caches.Current()
	offMu.Lock()
	defer offMu.Unlock()
	i := findCollLocked(user, kind, id)
	if i < 0 {
		return nil
	}
	d := offlineLocked()
	var out []deezer.Track
	for _, tid := range d.Collections[i].Tracks {
		if storedLocked(mc, tid) {
			out = append(out, trackFromWire(d.Tracks[tid].Track))
		}
	}
	return out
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
// one (next) or as Add to queue does, and returns how many. With nothing queued it plays them
// from the first. Hosts follow the engine queue by its version.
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
	if empty {
		SetListenContext(kind+"_page", id)
		engineQueueSet(ts)
		return len(ts), engineQueueJump(0)
	}
	queueTracks(ts, next)
	return len(ts), nil
}

// queueTracks adds ts after the playing track (next) or at the end of the engine queue.
func queueTracks(ts []deezer.Track, next bool) {
	if len(ts) == 0 {
		return
	}
	switch {
	case next:
		queueMu.Lock()
		engineQ.InsertAfterCurrent(ts...)
		queueMu.Unlock()
		preloads.Clear()
		go autoPreload()
		notifyControlState()
	default:
		engineAddToQueue(ts)
	}
}

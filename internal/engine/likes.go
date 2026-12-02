package engine

import (
	"errors"
	"sort"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
)

// The account's favorites, one set for every host: liked tracks ("track:<id>"), favorite
// albums, artists, other people's playlists and podcasts ("album:<id>", ...), and the account's
// own playlists ("own:<id>"), which have no heart. Read once per account after sign-in, off the
// caller's thread; never in offline mode; after a failed read not again until the next sign-in,
// coming online or a toggle. Every accepted change moves the version.
var favs struct {
	sync.Mutex
	uid     string
	keys    map[string]bool // nil until read for uid
	reading bool
	failed  bool
	version uint64
}

// favoritesReader reads the set (the client's two reads); tests replace it.
var favoritesReader = func(c *deezer.Client) (map[string]bool, error) {
	keys, err := c.FavoriteSet()
	if err != nil {
		return nil, err
	}
	for _, k := range stationFavKeys(c.UserID()) {
		keys[k] = true
	}
	return keys, nil
}

// readFavorites starts the read when the set is not known for the signed-in account, no read
// runs, the last one did not fail and offline mode is off.
func readFavorites() {
	c := netClient()
	if c == nil {
		return
	}
	uid := c.UserID()
	favs.Lock()
	if favs.uid != uid {
		favs.uid, favs.keys, favs.failed = uid, nil, false
	}
	if favs.keys != nil || favs.reading || favs.failed {
		favs.Unlock()
		return
	}
	favs.reading = true
	favs.Unlock()
	go func() {
		keys, err := favoritesReader(c)
		favs.Lock()
		favs.reading = false
		if favs.uid == uid {
			if err != nil {
				favs.failed = true
			} else {
				favs.keys = keys
				favs.version++
			}
		}
		favs.Unlock()
		if err == nil {
			notifyControlState()
		}
	}()
}

// forgetFavorites drops the set (sign-out, another account).
func forgetFavorites() {
	favs.Lock()
	favs.uid, favs.keys, favs.failed = "", nil, false
	favs.version++
	favs.Unlock()
}

// retryFavorites lets a failed read run again (coming online, a toggle) and starts it.
func retryFavorites() {
	favs.Lock()
	favs.failed = false
	favs.Unlock()
	readFavorites()
}

// FavoritesVersion moves on every change to the set (a read, a toggle, a sign-out).
func FavoritesVersion() uint64 {
	favs.Lock()
	defer favs.Unlock()
	return favs.version
}

// FavoriteKeys is the set, sorted; nil while it is not read.
func FavoriteKeys() []string {
	favs.Lock()
	defer favs.Unlock()
	if favs.keys == nil {
		return nil
	}
	out := make([]string, 0, len(favs.keys))
	for k := range favs.keys {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// favorite answers from the set: 1 yes, 0 no, -1 not read.
func favorite(key string) int {
	favs.Lock()
	defer favs.Unlock()
	switch {
	case favs.keys == nil:
		return -1
	case favs.keys[key]:
		return 1
	}
	return 0
}

// IsFavorite is whether an album, artist, playlist or podcast is a favorite: from the set once
// it is read, else asked of Deezer (1 yes, 0 no, -1 unknown).
func IsFavorite(kind, id string) int {
	if v := favorite(kind + ":" + id); v >= 0 {
		return v
	}
	if kind == "livestream" { // kept on this device: known without the set
		if stationFavorite(id) {
			return 1
		}
		return 0
	}
	c, err := Online()
	if err != nil {
		return -1
	}
	on, err := c.IsFavorite(kind, id)
	switch {
	case err != nil:
		return -1
	case on:
		return 1
	}
	return 0
}

// keep records an accepted change in the set.
func keep(key string, on bool) {
	favs.Lock()
	if favs.keys != nil {
		if on {
			favs.keys[key] = true
		} else {
			delete(favs.keys, key)
		}
	}
	favs.version++
	favs.Unlock()
	notifyControlState()
}

// SetTrackLiked likes (on) or unlikes a track for the signed-in account.
func SetTrackLiked(id string, on bool) error {
	if refusedStation(id) {
		return errLive // a station's heart is its favorite (SetFavorite "livestream")
	}
	c, err := Online()
	if err != nil {
		return err
	}
	if on {
		err = c.AddFavoriteTrack(id)
	} else {
		err = c.RemoveFavoriteTrack(id)
	}
	if err != nil {
		return err
	}
	keep("track:"+id, on)
	retryFavorites()
	return nil
}

// SetFavorite adds (on) or removes an album, artist, playlist or podcast, or a station (kept
// on this device: Deezer has no favorite stations).
func SetFavorite(kind, id string, on bool) error {
	if kind == "livestream" {
		return setStationFavorite(id, on)
	}
	c, err := Online()
	if err != nil {
		return err
	}
	if err := c.SetFavorite(kind, id, on); err != nil {
		return err
	}
	keep(kind+":"+id, on)
	retryFavorites()
	return nil
}

// likedNow is whether the account likes track id; nil until the set is read.
func likedNow(id string) *bool { return favoriteNow("track:" + id) }

// favoriteNow answers from the set once it is read (nil before), starting the read: one
// lookup per status, no request and no file read.
func favoriteNow(key string) *bool {
	readFavorites()
	switch favorite(key) {
	case 1:
		on := true
		return &on
	case 0:
		on := false
		return &on
	}
	return nil
}

// likeCurrent is the remote's like: it likes or unlikes the track playing, or makes the
// station playing a favorite.
func likeCurrent(on bool) error {
	cur, kind := currentTrackSnapshot()
	if cur.ID != "" && kind == history.KindLive {
		return SetFavorite("livestream", cur.ID, on)
	}
	if cur.ID == "" || kind != "" {
		return errors.New("nothing playing")
	}
	return SetTrackLiked(cur.ID, on)
}

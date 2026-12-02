package engine

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// favEngine logs a client in against a fake gateway whose favorite_song.add and .remove
// succeed, or fail while *refuse is set; the set's reader is counted and returns keys or err.
func favEngine(t *testing.T, refuse *atomic.Bool, keys map[string]bool, readErr *atomic.Pointer[error]) *atomic.Int32 {
	t.Helper()
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("method") {
		case "deezer.getUserData":
			_, _ = w.Write([]byte(`{"error":{},"results":{"checkForm":"tok","USER":{"USER_ID":"1","BLOG_NAME":"t","OPTIONS":{"license_token":"lic"}},"OFFERS":[{"title":"P"}]}}`))
		case "favorite_song.add", "favorite_song.remove":
			if refuse.Load() {
				_, _ = w.Write([]byte(`{"error":{"DATA_ERROR":"refused"},"results":{}}`))
				return
			}
			_, _ = w.Write([]byte(`{"error":[],"results":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gw.Close)
	target, _ := url.Parse(gw.URL)
	orig := deezer.Transport()
	deezer.SetTransport(rtFunc(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		return orig.RoundTrip(r)
	}))
	t.Cleanup(func() { deezer.SetTransport(orig) })
	c := deezer.New("arl")
	if err := c.Login(); err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int32
	prevReader := favoritesReader
	favoritesReader = func(*deezer.Client) (map[string]bool, error) {
		reads.Add(1)
		if p := readErr.Load(); p != nil {
			return nil, *p
		}
		return maps.Clone(keys), nil
	}
	mu.Lock()
	prevClient, prevPlayer := client, player
	client, player = c, &audio.Player{}
	mu.Unlock()
	forgetFavorites()
	t.Cleanup(func() {
		favoritesReader = prevReader
		forgetFavorites()
		offlineOn.Store(false)
		mu.Lock()
		client, player = prevClient, prevPlayer
		mu.Unlock()
	})
	return &reads
}

// waitKeys waits until the set is read (or 2 s pass).
func waitKeys(t *testing.T) []string {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		favs.Lock()
		reading := favs.reading
		favs.Unlock()
		if !reading {
			return FavoriteKeys()
		}
	}
	t.Fatal("the set was not read")
	return nil
}

// The set is read once per account, then answers likes and favorites without the network;
// accepted toggles change it and move the version, a refused one leaves both; sign-out clears it.
func TestFavoritesReadOnceAndToggle(t *testing.T) {
	var refuse atomic.Bool
	var readErr atomic.Pointer[error]
	reads := favEngine(t, &refuse, map[string]bool{"track:1": true, "album:2": true, "own:3": true}, &readErr)
	readFavorites()
	readFavorites()
	keys := waitKeys(t)
	readFavorites()
	if reads.Load() != 1 || !slices.Equal(keys, []string{"album:2", "own:3", "track:1"}) {
		t.Fatalf("reads %d, keys %v", reads.Load(), keys)
	}
	if IsFavorite("album", "2") != 1 || IsFavorite("album", "9") != 0 || *likedNow("1") != true {
		t.Fatal("answers from the set are wrong")
	}
	v := FavoritesVersion()
	if err := SetTrackLiked("7", true); err != nil {
		t.Fatal(err)
	}
	if favorite("track:7") != 1 || FavoritesVersion() == v {
		t.Fatal("a like did not reach the set")
	}
	if err := SetTrackLiked("7", false); err != nil {
		t.Fatal(err)
	}
	if favorite("track:7") != 0 {
		t.Fatal("an unlike did not reach the set")
	}
	refuse.Store(true)
	v = FavoritesVersion()
	if err := SetTrackLiked("1", false); err == nil {
		t.Fatal("a refused unlike reported success")
	}
	if favorite("track:1") != 1 || FavoritesVersion() != v {
		t.Fatal("a refused unlike changed the set")
	}
	if reads.Load() != 1 {
		t.Fatalf("toggles read the set again: %d reads", reads.Load())
	}
	forgetFavorites()
	if FavoriteKeys() != nil {
		t.Fatal("sign-out kept the set")
	}
}

// A failed read is not repeated by snapshots; coming online or a toggle tries again. Offline
// mode reads nothing.
func TestFavoritesFailureAndOffline(t *testing.T) {
	var refuse atomic.Bool
	var readErr atomic.Pointer[error]
	boom := errors.New("network")
	readErr.Store(&boom)
	reads := favEngine(t, &refuse, map[string]bool{"track:1": true}, &readErr)
	readFavorites()
	waitKeys(t)
	for range 5 {
		likedNow("1")
	}
	if reads.Load() != 1 {
		t.Fatalf("a failed read was repeated: %d reads", reads.Load())
	}
	readErr.Store(nil)
	retryFavorites()
	if keys := waitKeys(t); reads.Load() != 2 || len(keys) != 1 {
		t.Fatalf("retry: %d reads, keys %v", reads.Load(), keys)
	}
	forgetFavorites()
	offlineOn.Store(true)
	readFavorites()
	likedNow("1")
	time.Sleep(50 * time.Millisecond)
	if reads.Load() != 2 {
		t.Fatalf("offline mode read the set: %d reads", reads.Load())
	}
}

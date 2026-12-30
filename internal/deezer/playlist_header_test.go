package deezer

import (
	"net/http"
	"strings"
	"testing"
)

// A playlist's header comes from gw deezer.pagePlaylist (playlist.getData no longer answers):
// title, count, an editorial picture ("playlist" type) and the creator (a recorded reply,
// trimmed).
func TestPlaylistInfoHeader(t *testing.T) {
	c := New("arl")
	loggedInPremium(c)
	c.http.Transport = rtFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.RawQuery, "method=deezer.pagePlaylist") {
			t.Fatalf("asked %s", r.URL.RawQuery)
		}
		return jsonResponse([]byte(`{"error":[],"results":{"DATA":{"PLAYLIST_ID":"1479458365","TITLE":"Best of Rock 2026","NB_SONG":"50",` +
			`"PLAYLIST_PICTURE":"4f8a0c7e1d2b3a4c5d6e7f8091a2b3c4","PICTURE_TYPE":"playlist","PARENT_USERNAME":"Deezer Rock Editor","PARENT_USER_ID":"753546365"}}}`)), nil
	})
	p, err := c.PlaylistInfo("1479458365")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Best of Rock 2026" || p.TrackCount != 50 || p.Owner != "Deezer Rock Editor" || p.OwnerID != "753546365" ||
		!strings.Contains(p.ArtworkURL, "/images/playlist/4f8a0c7e1d2b3a4c5d6e7f8091a2b3c4/500x500") {
		t.Fatalf("header = %+v", p)
	}
}

// A smart tracklist's link opens as a playlist whose id carries SmartPrefix.
func TestParseLinkSmartTracklist(t *testing.T) {
	if k, id := ParseLink("https://www.deezer.com/smarttracklist/annual-top-2026"); k != "playlist" || id != "smart:annual-top-2026" || !IsSmart(id) {
		t.Fatalf("got %q %q", k, id)
	}
	// And back: its share link is its own address.
	if u := ShareURL("playlist", "smart:annual-top-2026"); u != "https://www.deezer.com/smarttracklist/annual-top-2026" {
		t.Fatalf("share link %q", u)
	}
}

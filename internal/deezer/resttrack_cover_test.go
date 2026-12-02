package deezer

import (
	"encoding/json"
	"strings"
	"testing"
)

// An album's track listing carries no album object, only the cover's hash.
func TestRestTrackCoverFromMD5(t *testing.T) {
	var r restTrackDTO
	if err := json.Unmarshal([]byte(`{"id":1,"title":"x","md5_image":"abc"}`), &r); err != nil {
		t.Fatal(err)
	}
	if got := r.toTrack().ArtworkURL; !strings.Contains(got, "/images/cover/abc/") {
		t.Fatalf("artwork %q", got)
	}
	if err := json.Unmarshal([]byte(`{"id":1,"md5_image":"abc","album":{"cover_medium":"https://x/c.jpg"}}`), &r); err != nil {
		t.Fatal(err)
	}
	if got := r.toTrack().ArtworkURL; got != "https://x/c.jpg" {
		t.Fatalf("the album's cover lost to the hash: %q", got)
	}
}

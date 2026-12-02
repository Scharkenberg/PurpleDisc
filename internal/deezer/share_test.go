package deezer

import "testing"

func TestShareURL(t *testing.T) {
	for _, c := range []struct{ kind, id, want string }{
		{"track", "3135556", "https://www.deezer.com/track/3135556"},
		{"album", "302127", "https://www.deezer.com/album/302127"},
		{"artist", "27", "https://www.deezer.com/artist/27"},
		{"playlist", "908622995", "https://www.deezer.com/playlist/908622995"},
		{"podcast", "1234", "https://www.deezer.com/show/1234"},
		{"show", "1234", "https://www.deezer.com/show/1234"},
		{"episode", "5", "https://www.deezer.com/episode/5"},
		{"livestream", "7", "https://www.deezer.com/livestream/7"},
		{"user", "1", ""},
		{"track", "", ""},
		{"track", "a/b", "https://www.deezer.com/track/a%2Fb"},
	} {
		if got := ShareURL(c.kind, c.id); got != c.want {
			t.Errorf("ShareURL(%q, %q) = %q, want %q", c.kind, c.id, got, c.want)
		}
	}
}
